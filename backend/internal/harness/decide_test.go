package harness

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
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

func TestDecisionOrchestrationUnavailableKeepsOriginalOrderAndZeroWire(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	var wires atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wires.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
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
	if !g.DecisionAvailable() {
		t.Fatal("fixture must configure an explicitly enabled SDK")
	}
	if _, ok := Decide(context.Background(), g, gateway.DecisionRequest{Questions: map[string]gateway.DecisionQuestion{"q": {Type: "noul"}}}); ok {
		t.Fatal("unaccounted orchestration enabled")
	}
	if _, ok := DecideChoice(context.Background(), g, "state", "q", "choose", map[string]string{"a": "first"}); ok {
		t.Fatal("unaccounted choice enabled")
	}
	if _, ok := DecideNoul(context.Background(), g, "state", "q", "yes?"); ok {
		t.Fatal("unaccounted noul enabled")
	}
	ordered := PreserveToolCallOrder(context.Background(), g, "state", calls)
	if !reflect.DeepEqual(ordered, calls) || &ordered[0] != &calls[0] || wires.Load() != 0 {
		t.Fatal("original calls changed or decision dispatched", ordered, wires.Load())
	}
	unchanged := PreserveToolCallOrder(context.Background(), &gateway.Gateway{}, "state", calls)
	if unchanged[0].Function.Name != "a_tool" {
		t.Fatal("fallback must keep original order")
	}
}
