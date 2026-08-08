package adapter

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func transformBufferedResponse(body []byte, store *ReasoningStore) ([]byte, *APIError) {
	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return nil, &APIError{
			Status:  502,
			Message: "upstream returned an invalid JSON response",
			Type:    "upstream_error",
			Code:    "invalid_upstream_response",
		}
	}

	for _, choiceValue := range asSlice(payload["choices"]) {
		choice, ok := choiceValue.(map[string]any)
		if !ok {
			continue
		}
		message, ok := choice["message"].(map[string]any)
		if !ok {
			continue
		}
		reasoning, _ := message["reasoning_content"].(string)
		if reasoning != "" {
			if _, exists := message["reasoning"]; !exists {
				message["reasoning"] = reasoning
			}
		}
		toolCallIDs := collectToolCallIDs(message["tool_calls"])
		if len(toolCallIDs) > 0 {
			if content, exists := message["content"]; !exists || content == nil {
				message["content"] = ""
			}
			if reasoning != "" && store != nil {
				store.Put(toolCallIDs, reasoning)
			}
		}
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, &APIError{
			Status:  502,
			Message: "adapter could not encode the upstream response",
			Type:    "adapter_error",
			Code:    "response_encoding_failed",
		}
	}
	return encoded, nil
}

func normalizeUpstreamError(status int, body []byte) *APIError {
	apiErr := &APIError{
		Status:  status,
		Message: fmt.Sprintf("upstream request failed with status %d", status),
		Type:    "upstream_error",
		Code:    "upstream_request_failed",
	}
	var payload struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return apiErr
	}
	if payload.Error.Message != "" {
		apiErr.Message = payload.Error.Message
	}
	if payload.Error.Type != "" {
		apiErr.Type = payload.Error.Type
	}
	if payload.Error.Code != nil {
		apiErr.Code = fmt.Sprint(payload.Error.Code)
	}
	return apiErr
}

func collectToolCallIDs(value any) []string {
	var ids []string
	for _, toolCallValue := range asSlice(value) {
		toolCall, ok := toolCallValue.(map[string]any)
		if !ok {
			continue
		}
		id, _ := toolCall["id"].(string)
		if id != "" {
			ids = append(ids, id)
		}
	}
	return uniqueNonEmpty(ids)
}
