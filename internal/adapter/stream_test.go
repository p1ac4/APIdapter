package adapter

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestStreamTranslatorMapsReasoningAndStoresToolState(t *testing.T) {
	store := NewReasoningStore(time.Minute, 8, 1024)
	translator := newStreamTranslator(store)
	lines := []string{
		"data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\"first \"}}]}\n",
		"data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\"second\",\"tool_calls\":[{\"index\":0,\"id\":\"call-1\"}]}}]}\n",
		"data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n",
		"data: [DONE]\n",
	}
	var output strings.Builder
	for _, line := range lines {
		output.Write(translator.translateLine([]byte(line)))
	}
	if strings.Count(output.String(), `"reasoning":`) != 2 || !translator.sawDone {
		t.Fatalf("unexpected output: %s", output.String())
	}
	if got, ok := store.Get("call-1"); !ok || got != "first second" {
		t.Fatalf("stored reasoning=%q ok=%t", got, ok)
	}
}

func TestStreamTranslatorPreservesMalformedAndDoneLines(t *testing.T) {
	translator := newStreamTranslator(nil)
	for _, input := range []string{"data: not-json\n", ": keepalive\n", "data: [DONE]\r\n"} {
		if output := string(translator.translateLine([]byte(input))); output != input {
			t.Fatalf("input=%q output=%q", input, output)
		}
	}
	if !translator.sawDone {
		t.Fatal("expected DONE marker")
	}
}

func TestChoiceIndexHandlesJSONNumbers(t *testing.T) {
	if got := choiceIndex(json.Number("2"), 0); got != 2 {
		t.Fatalf("got %d", got)
	}
}
