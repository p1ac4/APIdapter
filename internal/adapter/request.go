package adapter

import (
	"encoding/json"
	"fmt"
	"strconv"
)

const maxSupportedTokens = 384000

type RequestSummary struct {
	Stream               bool
	Tools                int
	Messages             int
	ReplayedToolMessages int
}

func normalizeRequest(payload map[string]any, store *ReasoningStore) (RequestSummary, *APIError) {
	model, _ := payload["model"].(string)
	if model != "deepseek-v4-flash" {
		return RequestSummary{}, invalidRequest("unsupported_model", "v0.1.0 only supports model deepseek-v4-flash")
	}

	if err := normalizeMaxTokens(payload); err != nil {
		return RequestSummary{}, err
	}
	if err := normalizeThinking(payload); err != nil {
		return RequestSummary{}, err
	}

	stream := false
	if value, ok := payload["stream"]; ok {
		var valid bool
		stream, valid = value.(bool)
		if !valid {
			return RequestSummary{}, invalidRequest("invalid_stream", "stream must be a boolean")
		}
	}

	tools := asSlice(payload["tools"])
	requiresReasoningReplay := thinkingEnabled(payload)
	if len(tools) > 0 && requiresReasoningReplay {
		delete(payload, "tool_choice")
	}

	messages := asSlice(payload["messages"])
	if messages == nil {
		return RequestSummary{}, invalidRequest("invalid_messages", "messages must be an array")
	}
	summary := RequestSummary{Stream: stream, Tools: len(tools), Messages: len(messages)}
	for index, value := range messages {
		message, ok := value.(map[string]any)
		if !ok {
			return RequestSummary{}, invalidRequest("invalid_message", fmt.Sprintf("messages[%d] must be an object", index))
		}
		role, _ := message["role"].(string)
		if role == "developer" {
			message["role"] = "system"
			role = "system"
		}
		if role != "assistant" || len(asSlice(message["tool_calls"])) == 0 {
			continue
		}
		if content, exists := message["content"]; !exists || content == nil {
			message["content"] = ""
		}
		if !requiresReasoningReplay {
			delete(message, "reasoning")
			continue
		}
		if reasoning, ok := message["reasoning_content"].(string); ok && reasoning != "" {
			delete(message, "reasoning")
			continue
		}
		if reasoning, ok := message["reasoning"].(string); ok && reasoning != "" {
			message["reasoning_content"] = reasoning
			delete(message, "reasoning")
			continue
		}
		if store == nil {
			return RequestSummary{}, missingReasoningState()
		}
		reasoning, apiErr := replayReasoning(message, store)
		if apiErr != nil {
			return RequestSummary{}, apiErr
		}
		message["reasoning_content"] = reasoning
		delete(message, "reasoning")
		summary.ReplayedToolMessages++
	}
	return summary, nil
}

func normalizeMaxTokens(payload map[string]any) *APIError {
	value, exists := payload["max_tokens"]
	if !exists {
		return nil
	}
	var tokenCount int64
	switch typed := value.(type) {
	case string:
		parsed, err := strconv.ParseInt(typed, 10, 64)
		if err != nil {
			return invalidRequest("invalid_max_tokens", "max_tokens must be a positive integer")
		}
		tokenCount = parsed
		payload["max_tokens"] = json.Number(typed)
	case json.Number:
		parsed, err := typed.Int64()
		if err != nil {
			return invalidRequest("invalid_max_tokens", "max_tokens must be a positive integer")
		}
		tokenCount = parsed
	default:
		return invalidRequest("invalid_max_tokens", "max_tokens must be a positive integer")
	}
	if tokenCount <= 0 || tokenCount > maxSupportedTokens {
		return invalidRequest("invalid_max_tokens", "max_tokens must be between 1 and 384000")
	}
	return nil
}

func normalizeThinking(payload map[string]any) *APIError {
	if reasoning, ok := payload["reasoning"].(map[string]any); ok {
		if _, exists := payload["reasoning_effort"]; !exists {
			if effort, ok := reasoning["effort"].(string); ok {
				payload["reasoning_effort"] = effort
			}
		}
	}
	delete(payload, "reasoning")

	if value, exists := payload["thinking"]; exists {
		thinking, ok := value.(map[string]any)
		if !ok {
			return invalidRequest("invalid_thinking", "thinking must be an object")
		}
		typeValue, ok := thinking["type"].(string)
		if !ok || (typeValue != "enabled" && typeValue != "disabled") {
			return invalidRequest("invalid_thinking", "thinking.type must be enabled or disabled")
		}
	}
	if value, exists := payload["reasoning_effort"]; exists {
		effort, ok := value.(string)
		if !ok || (effort != "low" && effort != "high" && effort != "max") {
			return invalidRequest("invalid_reasoning_effort", "reasoning_effort must be low, high, or max")
		}
	}
	return nil
}

func thinkingEnabled(payload map[string]any) bool {
	thinking, _ := payload["thinking"].(map[string]any)
	typeValue, _ := thinking["type"].(string)
	return typeValue != "disabled"
}

func replayReasoning(message map[string]any, store *ReasoningStore) (string, *APIError) {
	var selected string
	for _, value := range asSlice(message["tool_calls"]) {
		toolCall, ok := value.(map[string]any)
		if !ok {
			return "", invalidRequest("invalid_tool_call", "assistant tool_calls entries must be objects")
		}
		id, _ := toolCall["id"].(string)
		if id == "" {
			return "", invalidRequest("invalid_tool_call", "assistant tool_calls entries must include id")
		}
		reasoning, ok := store.Get(id)
		if !ok {
			return "", missingReasoningState()
		}
		if selected != "" && selected != reasoning {
			return "", invalidRequest("ambiguous_reasoning_state", "tool calls in one assistant message resolved to different reasoning state")
		}
		selected = reasoning
	}
	if selected == "" {
		return "", missingReasoningState()
	}
	return selected, nil
}

func missingReasoningState() *APIError {
	return &APIError{
		Status:  409,
		Message: "reasoning state for a previous tool call is unavailable; start a new Raycast chat or retry before the state TTL expires",
		Type:    "compatibility_state_error",
		Code:    "reasoning_state_missing",
	}
}

func asSlice(value any) []any {
	items, _ := value.([]any)
	return items
}
