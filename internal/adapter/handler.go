package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
)

const (
	maxRequestBytes          = 8 << 20
	maxBufferedResponseBytes = 64 << 20
	maxUpstreamErrorBytes    = 1 << 20
)

type Adapter struct {
	client      *http.Client
	upstreamURL string
	store       *ReasoningStore
	logger      *log.Logger
}

func New(client *http.Client, upstreamURL string, store *ReasoningStore, logger *log.Logger) *Adapter {
	if client == nil {
		client = http.DefaultClient
	}
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return &Adapter{
		client:      client,
		upstreamURL: upstreamURL,
		store:       store,
		logger:      logger,
	}
}

func (a *Adapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		a.serveHealth(w, r)
	case r.URL.Path == "/chat/completions":
		a.serveChatCompletions(w, r)
	default:
		writeAPIError(w, &APIError{Status: http.StatusNotFound, Message: "route not found", Type: "invalid_request_error", Code: "route_not_found"})
	}
}

func (a *Adapter) serveHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, &APIError{Status: http.StatusMethodNotAllowed, Message: "method not allowed", Type: "invalid_request_error", Code: "method_not_allowed"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, "{\"status\":\"ok\"}\n")
}

func (a *Adapter) serveChatCompletions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, &APIError{Status: http.StatusMethodNotAllowed, Message: "method not allowed", Type: "invalid_request_error", Code: "method_not_allowed"})
		return
	}
	authorization := r.Header.Get("Authorization")
	if !validBearerToken(authorization) {
		writeAPIError(w, &APIError{Status: http.StatusUnauthorized, Message: "Authorization: Bearer API key is required", Type: "authentication_error", Code: "missing_authorization"})
		return
	}

	body, apiErr := readRequestBody(w, r)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	payload, apiErr := decodeRequest(body)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	summary, apiErr := normalizeRequest(payload, a.store)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	upstreamBody, err := json.Marshal(payload)
	if err != nil {
		writeAPIError(w, &APIError{Status: http.StatusInternalServerError, Message: "adapter could not encode the request", Type: "adapter_error", Code: "request_encoding_failed"})
		return
	}

	upstreamRequest, err := http.NewRequestWithContext(r.Context(), http.MethodPost, a.upstreamURL, bytes.NewReader(upstreamBody))
	if err != nil {
		writeAPIError(w, &APIError{Status: http.StatusInternalServerError, Message: "adapter could not create the upstream request", Type: "adapter_error", Code: "request_creation_failed"})
		return
	}
	upstreamRequest.Header.Set("Authorization", authorization)
	upstreamRequest.Header.Set("Content-Type", "application/json")
	upstreamRequest.Header.Set("Accept", responseAccept(summary.Stream))

	a.logger.Printf("request stream=%t messages=%d tools=%d replayed_tool_messages=%d", summary.Stream, summary.Messages, summary.Tools, summary.ReplayedToolMessages)
	response, err := a.client.Do(upstreamRequest)
	if err != nil {
		if errors.Is(err, context.Canceled) || r.Context().Err() != nil {
			return
		}
		a.logger.Printf("upstream_error type=%T", err)
		writeAPIError(w, &APIError{Status: http.StatusBadGateway, Message: "could not connect to the DeepSeek upstream", Type: "upstream_error", Code: "upstream_unavailable"})
		return
	}
	defer response.Body.Close()

	if response.StatusCode >= http.StatusBadRequest {
		errorBody, _, _ := readBounded(response.Body, maxUpstreamErrorBytes)
		a.logger.Printf("response status=%d", response.StatusCode)
		writeAPIError(w, normalizeUpstreamError(response.StatusCode, errorBody))
		return
	}

	if isEventStream(response.Header.Get("Content-Type")) {
		a.logger.Printf("response status=%d streaming=true", response.StatusCode)
		forwardEventStream(w, response, a.store)
		return
	}

	responseBody, tooLarge, err := readBounded(response.Body, maxBufferedResponseBytes)
	if err != nil {
		writeAPIError(w, &APIError{Status: http.StatusBadGateway, Message: "could not read the upstream response", Type: "upstream_error", Code: "upstream_read_failed"})
		return
	}
	if tooLarge {
		writeAPIError(w, &APIError{Status: http.StatusBadGateway, Message: "upstream response exceeded the buffered response limit", Type: "upstream_error", Code: "upstream_response_too_large"})
		return
	}
	transformed, apiErr := transformBufferedResponse(responseBody, a.store)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", fmt.Sprint(len(transformed)))
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(transformed)
	a.logger.Printf("response status=%d streaming=false", response.StatusCode)
}

func readRequestBody(w http.ResponseWriter, r *http.Request) ([]byte, *APIError) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return nil, invalidRequest("request_too_large", "request body exceeds 8 MiB")
		}
		return nil, invalidRequest("request_read_failed", "could not read request body")
	}
	return body, nil
}

func decodeRequest(body []byte) (map[string]any, *APIError) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var payload map[string]any
	if err := decoder.Decode(&payload); err != nil {
		return nil, invalidRequest("invalid_json", "request body must be a JSON object")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, invalidRequest("invalid_json", "request body must contain one JSON object")
	}
	if payload == nil {
		return nil, invalidRequest("invalid_json", "request body must be a JSON object")
	}
	return payload, nil
}

func readBounded(reader io.Reader, limit int64) ([]byte, bool, error) {
	body, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(body)) > limit {
		return body[:limit], true, nil
	}
	return body, false, nil
}

func validBearerToken(value string) bool {
	const prefix = "Bearer "
	return strings.HasPrefix(value, prefix) && strings.TrimSpace(strings.TrimPrefix(value, prefix)) != ""
}

func responseAccept(stream bool) string {
	if stream {
		return "text/event-stream"
	}
	return "application/json"
}

func isEventStream(contentType string) bool {
	return strings.Contains(strings.ToLower(contentType), "text/event-stream")
}
