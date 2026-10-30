package harness

import (
	"context"
	"orafo/internal/gateway"
)

// Legacy decision orchestration stubs, intentionally unavailable.
//
// Production decision dispatch runs on the newer decision modality
// (gateway/decision.go SystemOne with quote freeze, Meter and unknown_outcome
// recovery, guarded by guardDecisionDispatch in activities.go); none of the
// functions below are on that path. They stay pinned unavailable by
// decide_test.go and decision_production_boundary_test.go so no future caller
// can wire them into production dispatch. Configuring the standalone protocol
// SDK never enables these or any production decision dispatch.
func Decide(_ context.Context, _ *gateway.Gateway, _ gateway.DecisionRequest) (gateway.DecisionResult, bool) {
	return gateway.DecisionResult{}, false
}

func DecideChoice(_ context.Context, _ *gateway.Gateway, _ any, _, _ string, _ map[string]string) (gateway.DecisionAnswer, bool) {
	return gateway.DecisionAnswer{}, false
}

func DecideNoul(_ context.Context, _ *gateway.Gateway, _ any, _, _ string) (float64, bool) {
	return 0, false
}

// PreserveToolCallOrder returns the original call order without a provider
// request. The name states the actual behavior; there is no autonomous
// re-prioritization step on the production path.
func PreserveToolCallOrder(_ context.Context, _ *gateway.Gateway, _ any, calls []gateway.ToolCall) []gateway.ToolCall {
	return calls
}
