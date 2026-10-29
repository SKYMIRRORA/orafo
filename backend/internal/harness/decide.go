package harness

import (
	"context"
	"orafo/internal/gateway"
)

// Decision orchestration is unavailable until it can preserve the original Run,
// approved quote, Meter/call limits, operation ID and unknown-outcome recovery.
// Configuring the standalone protocol SDK never enables production dispatch.
func Decide(_ context.Context, _ *gateway.Gateway, _ gateway.DecisionRequest) (gateway.DecisionResult, bool) {
	return gateway.DecisionResult{}, false
}

func DecideChoice(_ context.Context, _ *gateway.Gateway, _ any, _, _ string, _ map[string]string) (gateway.DecisionAnswer, bool) {
	return gateway.DecisionAnswer{}, false
}

func DecideNoul(_ context.Context, _ *gateway.Gateway, _ any, _, _ string) (float64, bool) {
	return 0, false
}

// PrioritizeToolCalls preserves the original order without a provider request.
func PrioritizeToolCalls(_ context.Context, _ *gateway.Gateway, _ any, calls []gateway.ToolCall) []gateway.ToolCall {
	return calls
}
