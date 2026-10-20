package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiniMaxFinalDraftPreservesProviderContinuation(t *testing.T) {
	content := "<think>EXPLICIT MOCK PRIVATE PLANNING</think>\n\nThree final lines."
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"id": "mock-receipt", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": content}, "finish_reason": "stop"}}})
	}))
	defer server.Close()
	g := &Gateway{Text: Channel{server.URL, "MiniMax-M3", "test-only", true}, Client: server.Client()}
	r, err := g.Generate(context.Background(), Request{Modality: "text", Count: 1, MaxOutputTokens: 100})
	if err != nil || r.Text != "Three final lines." || r.Continuation == nil || r.Continuation.Content != content {
		t.Fatal("final text and provider continuation were conflated", err)
	}
	content = "<think>unfinished"
	if _, err = g.Generate(context.Background(), Request{Modality: "text", Count: 1, MaxOutputTokens: 100}); err == nil {
		t.Fatal("unfinished reasoning became a draft")
	}
	literal := "Explain the literal <think> tag."
	if actual, _ := miniMaxFinalText(literal); actual != literal {
		t.Fatal("literal user answer was rewritten")
	}
}
