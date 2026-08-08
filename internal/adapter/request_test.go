package adapter

import (
	"encoding/json"
	"testing"
	"time"
)

func TestNormalizeRequestPreservesPolicyAndFixesDeepSeekToolFields(t *testing.T) {
	store := NewReasoningStore(time.Minute, 8, 1024)
	if !store.Put([]string{"call-1"}, "saved reasoning") {
		t.Fatal("failed to seed state")
	}
	payload := map[string]any{
		"model":            "deepseek-v4-flash",
		"stream":           true,
		"max_tokens":       "384000",
		"thinking":         map[string]any{"type": "enabled"},
		"reasoning_effort": "max",
		"tool_choice":      "required",
		"tools":            []any{map[string]any{"type": "function"}},
		"messages": []any{
			map[string]any{"role": "developer", "content": "instructions"},
			map[string]any{
				"role":    "assistant",
				"content": nil,
				"tool_calls": []any{
					map[string]any{"id": "call-1", "type": "function"},
				},
			},
			map[string]any{"role": "tool", "tool_call_id": "call-1", "content": "result"},
		},
	}

	summary, apiErr := normalizeRequest(payload, store)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if payload["max_tokens"] != json.Number("384000") || payload["reasoning_effort"] != "max" {
		t.Fatalf("policy changed: %#v", payload)
	}
	if _, exists := payload["tool_choice"]; exists {
		t.Fatal("tool_choice must be removed in thinking mode")
	}
	messages := payload["messages"].([]any)
	if messages[0].(map[string]any)["role"] != "system" {
		t.Fatalf("developer role was not normalized: %#v", messages[0])
	}
	toolMessage := messages[1].(map[string]any)
	if toolMessage["content"] != "" || toolMessage["reasoning_content"] != "saved reasoning" {
		t.Fatalf("tool message was not normalized: %#v", toolMessage)
	}
	if summary.ReplayedToolMessages != 1 || !summary.Stream || summary.Tools != 1 {
		t.Fatalf("unexpected summary: %#v", summary)
	}
}

func TestNormalizeRequestUsesRaycastReasoningBeforeState(t *testing.T) {
	payload := map[string]any{
		"model": "deepseek-v4-flash",
		"messages": []any{map[string]any{
			"role":      "assistant",
			"content":   nil,
			"reasoning": "client replay",
			"tool_calls": []any{
				map[string]any{"id": "unknown"},
			},
		}},
	}
	if _, apiErr := normalizeRequest(payload, nil); apiErr != nil {
		t.Fatal(apiErr)
	}
	message := payload["messages"].([]any)[0].(map[string]any)
	if message["reasoning_content"] != "client replay" {
		t.Fatalf("unexpected message: %#v", message)
	}
	if _, exists := message["reasoning"]; exists {
		t.Fatal("provider-incompatible reasoning field was not removed")
	}
}

func TestNormalizeRequestRejectsMissingStateAndInvalidLimits(t *testing.T) {
	payload := map[string]any{
		"model": "deepseek-v4-flash",
		"messages": []any{map[string]any{
			"role":       "assistant",
			"tool_calls": []any{map[string]any{"id": "missing"}},
		}},
	}
	if _, apiErr := normalizeRequest(payload, NewReasoningStore(time.Minute, 4, 1024)); apiErr == nil || apiErr.Code != "reasoning_state_missing" {
		t.Fatalf("expected missing state error, got %#v", apiErr)
	}

	payload = map[string]any{
		"model":      "deepseek-v4-flash",
		"max_tokens": "384001",
		"messages":   []any{},
	}
	if _, apiErr := normalizeRequest(payload, nil); apiErr == nil || apiErr.Code != "invalid_max_tokens" {
		t.Fatalf("expected max_tokens error, got %#v", apiErr)
	}
}

func TestNormalizeRequestDoesNotRequireReplayWhenThinkingIsDisabled(t *testing.T) {
	payload := map[string]any{
		"model":       "deepseek-v4-flash",
		"thinking":    map[string]any{"type": "disabled"},
		"tool_choice": "required",
		"tools":       []any{map[string]any{"type": "function"}},
		"messages": []any{map[string]any{
			"role":       "assistant",
			"content":    nil,
			"tool_calls": []any{map[string]any{"id": "not-stored"}},
		}},
	}
	if _, apiErr := normalizeRequest(payload, nil); apiErr != nil {
		t.Fatal(apiErr)
	}
	if payload["tool_choice"] != "required" {
		t.Fatalf("tool_choice should be preserved: %#v", payload)
	}
	message := payload["messages"].([]any)[0].(map[string]any)
	if message["content"] != "" {
		t.Fatalf("content=%#v", message["content"])
	}
}
