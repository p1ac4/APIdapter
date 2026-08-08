package adapter

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type streamChoiceState struct {
	reasoning strings.Builder
	toolIDs   []string
	committed bool
}

type streamTranslator struct {
	store   *ReasoningStore
	choices map[int]*streamChoiceState
	sawDone bool
}

func newStreamTranslator(store *ReasoningStore) *streamTranslator {
	return &streamTranslator{
		store:   store,
		choices: make(map[int]*streamChoiceState),
	}
}

func (t *streamTranslator) translateLine(line []byte) []byte {
	content, newline := splitNewline(line)
	if !bytes.HasPrefix(content, []byte("data:")) {
		return line
	}
	data := bytes.TrimSpace(bytes.TrimPrefix(content, []byte("data:")))
	if bytes.Equal(data, []byte("[DONE]")) {
		t.sawDone = true
		t.commitAll()
		return line
	}
	if len(data) == 0 {
		return line
	}

	var event map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&event); err != nil {
		return line
	}
	t.apply(event)
	encoded, err := json.Marshal(event)
	if err != nil {
		return line
	}
	result := make([]byte, 0, len(encoded)+len(newline)+6)
	result = append(result, "data: "...)
	result = append(result, encoded...)
	result = append(result, newline...)
	return result
}

func (t *streamTranslator) apply(event map[string]any) {
	for position, choiceValue := range asSlice(event["choices"]) {
		choice, ok := choiceValue.(map[string]any)
		if !ok {
			continue
		}
		index := choiceIndex(choice["index"], position)
		state := t.choices[index]
		if state == nil {
			state = &streamChoiceState{}
			t.choices[index] = state
		}
		if delta, ok := choice["delta"].(map[string]any); ok {
			if reasoning, ok := delta["reasoning_content"].(string); ok {
				state.reasoning.WriteString(reasoning)
				if _, exists := delta["reasoning"]; !exists {
					delta["reasoning"] = reasoning
				}
			}
			state.toolIDs = append(state.toolIDs, collectToolCallIDs(delta["tool_calls"])...)
		}
		if finishReason, _ := choice["finish_reason"].(string); finishReason == "tool_calls" {
			t.commit(state)
		}
	}
}

func (t *streamTranslator) commitAll() {
	for _, state := range t.choices {
		t.commit(state)
	}
}

func (t *streamTranslator) commit(state *streamChoiceState) {
	if state == nil || state.committed || t.store == nil {
		return
	}
	state.committed = t.store.Put(state.toolIDs, state.reasoning.String())
}

func splitNewline(line []byte) ([]byte, []byte) {
	if bytes.HasSuffix(line, []byte("\r\n")) {
		return line[:len(line)-2], []byte("\r\n")
	}
	if bytes.HasSuffix(line, []byte("\n")) {
		return line[:len(line)-1], []byte("\n")
	}
	return line, nil
}

func choiceIndex(value any, fallback int) int {
	switch typed := value.(type) {
	case json.Number:
		parsed, err := strconv.Atoi(typed.String())
		if err == nil {
			return parsed
		}
	case float64:
		return int(typed)
	}
	return fallback
}

func forwardEventStream(w http.ResponseWriter, response *http.Response, store *ReasoningStore) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(response.StatusCode)
	flusher, _ := w.(http.Flusher)
	translator := newStreamTranslator(store)
	reader := bufio.NewReader(response.Body)

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			if _, writeErr := w.Write(translator.translateLine(line)); writeErr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err == nil {
			continue
		}
		if response.Request != nil && response.Request.Context().Err() != nil {
			return
		}
		if errors.Is(err, io.EOF) && translator.sawDone {
			return
		}
		writeStreamError(w, flusher)
		return
	}
}

func writeStreamError(w http.ResponseWriter, flusher http.Flusher) {
	_, _ = io.WriteString(w, "data: {\"error\":{\"message\":\"upstream stream ended before [DONE]\",\"type\":\"upstream_stream_error\",\"code\":\"upstream_stream_interrupted\"}}\n\n")
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}
