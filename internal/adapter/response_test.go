package adapter

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTransformBufferedResponseMapsReasoningAndStoresToolState(t *testing.T) {
	store := NewReasoningStore(time.Minute, 8, 1024)
	body := []byte(`{
  "choices": [{
    "message": {
      "role": "assistant",
      "content": null,
      "reasoning_content": "think",
      "tool_calls": [{"id": "call-1", "type": "function"}]
    },
    "finish_reason": "tool_calls"
  }]
}`)
	output, apiErr := transformBufferedResponse(body, store)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	var payload map[string]any
	if err := json.Unmarshal(output, &payload); err != nil {
		t.Fatal(err)
	}
	message := payload["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)
	if message["reasoning"] != "think" || message["reasoning_content"] != "think" || message["content"] != "" {
		t.Fatalf("unexpected message: %#v", message)
	}
	if got, ok := store.Get("call-1"); !ok || got != "think" {
		t.Fatalf("stored reasoning=%q ok=%t", got, ok)
	}
}

func TestNormalizeUpstreamErrorUsesStableShape(t *testing.T) {
	apiErr := normalizeUpstreamError(429, []byte(`{"error":{"message":"rate limited","type":"rate_limit_error","code":"rate_limit"}}`))
	if apiErr.Status != 429 || apiErr.Message != "rate limited" || apiErr.Type != "rate_limit_error" || apiErr.Code != "rate_limit" {
		t.Fatalf("unexpected error: %#v", apiErr)
	}

	apiErr = normalizeUpstreamError(502, []byte("not json"))
	if apiErr.Code != "upstream_request_failed" {
		t.Fatalf("unexpected fallback: %#v", apiErr)
	}
}
