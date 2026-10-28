package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"orafo/internal/gateway"
)

func TestDecideFallsBackWhenUnavailable(t *testing.T) {
	_, ok := Decide(context.Background(), nil, gateway.DecisionRequest{State: "x", Questions: map[string]gateway.DecisionQuestion{"a": {Type: "noul"}}})
	if ok {
		t.Fatal("nil gateway must fall back")
	}
	_, ok = Decide(context.Background(), &gateway.Gateway{}, gateway.DecisionRequest{State: "x", Questions: map[string]gateway.DecisionQuestion{"a": {Type: "noul"}}})
	if ok {
		t.Fatal("empty channel must fall back")
	}
}

func TestDecideChoiceAndPrioritize(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "decision-model-preview", "request_id": "d1",
			"answers": map[string]any{"next_tool": map[string]any{"type": "choice", "choice": "b_tool", "confidence": 0.8, "probabilities": map[string]any{"a_tool": 0.2, "b_tool": 0.8}}},
		})
	}))
	defer server.Close()
	g := &gateway.Gateway{
		Decision:         gateway.Channel{Endpoint: server.URL + "/compatible-mode/v1/systemone", Model: "decision-model-preview", APIKey: "k", AllowHTTP: true},
		DecisionProvider: "bailian",
		Client:           server.Client(),
	}
	callA := gateway.ToolCall{ID: "1", Type: "function"}
	callA.Function.Name = "a_tool"
	callB := gateway.ToolCall{ID: "2", Type: "function"}
	callB.Function.Name = "b_tool"
	calls := []gateway.ToolCall{callA, callB}
	ordered := PrioritizeToolCalls(context.Background(), g, "state", calls)
	if ordered[0].Function.Name != "b_tool" || ordered[1].Function.Name != "a_tool" {
		t.Fatal(ordered)
	}
	unchanged := PrioritizeToolCalls(context.Background(), &gateway.Gateway{}, "state", calls)
	if unchanged[0].Function.Name != "a_tool" {
		t.Fatal("fallback must keep original order")
	}
}
