package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHealthAndStableAuthenticationError(t *testing.T) {
	proxy := httptest.NewServer(New(nil, "http://unused", NewReasoningStore(time.Minute, 8, 1024), nil))
	defer proxy.Close()

	response, err := proxy.Client().Get(proxy.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "{\"status\":\"ok\"}\n" {
		t.Fatalf("status=%d body=%s", response.StatusCode, body)
	}

	response, err = proxy.Client().Post(proxy.URL+"/chat/completions", "application/json", strings.NewReader(`{"model":"deepseek-v4-flash","messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized || !strings.Contains(string(body), `"code":"missing_authorization"`) {
		t.Fatalf("status=%d body=%s", response.StatusCode, body)
	}
}

func TestAdapterCompletesTwoSequentialRaycastToolCallsWithReasoningReplay(t *testing.T) {
	var requestNumber atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization=%q", r.Header.Get("Authorization"))
		}
		var payload map[string]any
		decoder := json.NewDecoder(r.Body)
		decoder.UseNumber()
		if err := decoder.Decode(&payload); err != nil {
			t.Error(err)
			return
		}
		if _, exists := payload["tool_choice"]; exists {
			t.Error("tool_choice reached thinking-mode upstream")
		}

		switch requestNumber.Add(1) {
		case 1:
			writeSSE(w,
				`{"choices":[{"index":0,"delta":{"reasoning_content":"first reasoning"}}]}`,
				`{"choices":[{"index":0,"delta":{"content":"","tool_calls":[{"index":0,"id":"call-1","type":"function","function":{"name":"calculate","arguments":"{\\\"expression\\\":\\\"137*29\\\"}"}}]}}]}`,
				`{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
			)
		case 2:
			assertMessageReasoning(t, payload, "call-1", "first reasoning")
			writeSSE(w,
				`{"choices":[{"index":0,"delta":{"reasoning_content":"second reasoning"}}]}`,
				`{"choices":[{"index":0,"delta":{"content":"","tool_calls":[{"index":0,"id":"call-2","type":"function","function":{"name":"calculate","arguments":"{\\\"expression\\\":\\\"3973*3\\\"}"}}]}}]}`,
				`{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
			)
		case 3:
			assertMessageReasoning(t, payload, "call-1", "first reasoning")
			assertMessageReasoning(t, payload, "call-2", "second reasoning")
			writeSSE(w,
				`{"choices":[{"index":0,"delta":{"reasoning_content":"final reasoning"}}]}`,
				`{"choices":[{"index":0,"delta":{"content":"11919"}}]}`,
				`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			)
		default:
			t.Errorf("unexpected upstream request")
		}
	}))
	defer upstream.Close()

	store := NewReasoningStore(time.Minute, 16, 1<<20)
	proxy := httptest.NewServer(New(upstream.Client(), upstream.URL, store, log.New(io.Discard, "", 0)))
	defer proxy.Close()

	baseMessages := []any{
		map[string]any{"role": "system", "content": "Use the calculator."},
		map[string]any{"role": "user", "content": "Calculate in two calls."},
	}
	requestCompletion(t, proxy, baseMessages)

	secondMessages := appendCopy(baseMessages,
		map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{"id": "call-1", "type": "function"}}},
		map[string]any{"role": "tool", "tool_call_id": "call-1", "content": "3973"},
	)
	requestCompletion(t, proxy, secondMessages)

	thirdMessages := appendCopy(secondMessages,
		map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{"id": "call-2", "type": "function"}}},
		map[string]any{"role": "tool", "tool_call_id": "call-2", "content": "11919"},
	)
	body := requestCompletion(t, proxy, thirdMessages)
	if !strings.Contains(body, `"reasoning":"final reasoning"`) || !strings.Contains(body, `"content":"11919"`) {
		t.Fatalf("unexpected final response: %s", body)
	}
	if requestNumber.Load() != 3 {
		t.Fatalf("upstream requests=%d", requestNumber.Load())
	}
}

func TestAdapterMapsNonStreamingReasoningAndNormalizesUpstreamErrors(t *testing.T) {
	var fail atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"message":"slow down","type":"rate_limit_error","code":"rate_limit"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"answer","reasoning_content":"think"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	proxy := httptest.NewServer(New(upstream.Client(), upstream.URL, NewReasoningStore(time.Minute, 8, 1024), nil))
	defer proxy.Close()

	body := requestCompletionWithStream(t, proxy, []any{map[string]any{"role": "user", "content": "test"}}, false)
	if !strings.Contains(body, `"reasoning":"think"`) {
		t.Fatalf("response=%s", body)
	}

	fail.Store(true)
	response := doCompletionRequest(t, proxy, []any{map[string]any{"role": "user", "content": "test"}}, false)
	bodyBytes, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusTooManyRequests || !strings.Contains(string(bodyBytes), `"code":"rate_limit"`) {
		t.Fatalf("status=%d body=%s", response.StatusCode, bodyBytes)
	}
}

func TestAdapterMarksInterruptedStream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
	}))
	defer upstream.Close()
	proxy := httptest.NewServer(New(upstream.Client(), upstream.URL, NewReasoningStore(time.Minute, 8, 1024), nil))
	defer proxy.Close()

	body := requestCompletion(t, proxy, []any{map[string]any{"role": "user", "content": "test"}})
	if !strings.Contains(body, `"code":"upstream_stream_interrupted"`) || !strings.HasSuffix(body, "data: [DONE]\n\n") {
		t.Fatalf("response=%s", body)
	}
}

func TestCancellationStopsUpstreamRequest(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	client := &http.Client{Transport: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
		close(started)
		<-request.Context().Done()
		close(canceled)
		return nil, request.Context().Err()
	})}
	handler := New(client, "https://api.deepseek.com/chat/completions", NewReasoningStore(time.Minute, 8, 1024), nil)
	ctx, cancel := context.WithCancel(context.Background())
	payload := []byte(`{"model":"deepseek-v4-flash","stream":true,"messages":[{"role":"user","content":"cancel"}]}`)
	request := httptest.NewRequest(http.MethodPost, "/chat/completions", bytes.NewReader(payload)).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer test-key")
	recorder := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(recorder, request)
		close(done)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream request did not start")
	}
	cancel()
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream request was not canceled")
	}
	<-done
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func requestCompletion(t *testing.T, proxy *httptest.Server, messages []any) string {
	t.Helper()
	return requestCompletionWithStream(t, proxy, messages, true)
}

func requestCompletionWithStream(t *testing.T, proxy *httptest.Server, messages []any, stream bool) string {
	t.Helper()
	response := doCompletionRequest(t, proxy, messages, stream)
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.StatusCode, body)
	}
	return string(body)
}

func doCompletionRequest(t *testing.T, proxy *httptest.Server, messages []any, stream bool) *http.Response {
	t.Helper()
	payload := map[string]any{
		"model":            "deepseek-v4-flash",
		"messages":         messages,
		"stream":           stream,
		"thinking":         map[string]any{"type": "enabled"},
		"reasoning_effort": "max",
		"tool_choice":      "required",
		"tools": []any{map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":       "calculate",
				"parameters": map[string]any{"type": "object"},
			},
		}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, proxy.URL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer test-key")
	request.Header.Set("Content-Type", "application/json")
	response, err := proxy.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func writeSSE(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, event := range events {
		_, _ = io.WriteString(w, "data: "+event+"\n\n")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

func assertMessageReasoning(t *testing.T, payload map[string]any, toolCallID, want string) {
	t.Helper()
	for _, value := range asSlice(payload["messages"]) {
		message, _ := value.(map[string]any)
		for _, callValue := range asSlice(message["tool_calls"]) {
			call, _ := callValue.(map[string]any)
			if call["id"] == toolCallID {
				if message["reasoning_content"] != want || message["content"] != "" {
					t.Errorf("tool_call_id=%s message=%#v", toolCallID, message)
				}
				return
			}
		}
	}
	t.Errorf("tool_call_id=%s not found", toolCallID)
}

func appendCopy(base []any, values ...any) []any {
	result := append([]any(nil), base...)
	return append(result, values...)
}
