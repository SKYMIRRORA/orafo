package harness

import (
	"context"
	"orafo/internal/gateway"
	"strings"
)

// Library-only adapters: these do not grant runtime billing or execution authority.
// Ordinary canvas, Production recovery and Council do not invoke this channel.
// Decide calls the gateway System One channel. ok=false means fall back to the
// existing chat/tool path unchanged (missing channel, disabled, or any error).
func Decide(ctx context.Context, g *gateway.Gateway, in gateway.DecisionRequest) (gateway.DecisionResult, bool) {
	var empty gateway.DecisionResult
	if g == nil || !g.DecisionAvailable() {
		return empty, false
	}
	result, err := g.SystemOne(ctx, in)
	if err != nil {
		return empty, false
	}
	return result, true
}

// DecideChoice asks one choice question. ok=false => caller keeps prior path.
func DecideChoice(ctx context.Context, g *gateway.Gateway, state any, id, instructions string, options map[string]string) (gateway.DecisionAnswer, bool) {
	if len(options) == 0 {
		return gateway.DecisionAnswer{}, false
	}
	ans, err := func() (gateway.DecisionAnswer, error) {
		if g == nil || !g.DecisionAvailable() {
			return gateway.DecisionAnswer{}, errDecisionUnavailable
		}
		return g.Choose(ctx, state, id, instructions, options)
	}()
	if err != nil {
		return gateway.DecisionAnswer{}, false
	}
	return ans, strings.TrimSpace(ans.Choice) != ""
}

// DecideNoul asks one yes/no. ok=false => caller keeps prior path.
func DecideNoul(ctx context.Context, g *gateway.Gateway, state any, id, instructions string) (float64, bool) {
	if g == nil || !g.DecisionAvailable() {
		return 0, false
	}
	ans, err := g.Noul(ctx, state, id, instructions)
	if err != nil {
		return 0, false
	}
	return ans.Noul, true
}

var errDecisionUnavailable = errString("decision unavailable")

type errString string

func (e errString) Error() string { return string(e) }

// PrioritizeToolCalls reorders multi tool-calls via Choose when safe.
// On any miss/error it returns the original order unchanged.
func PrioritizeToolCalls(ctx context.Context, g *gateway.Gateway, state any, calls []gateway.ToolCall) []gateway.ToolCall {
	if len(calls) < 2 || g == nil || !g.DecisionAvailable() {
		return calls
	}
	options := map[string]string{}
	index := map[string]int{}
	for i, call := range calls {
		name := call.Function.Name
		if name == "" {
			name = call.ID
		}
		key := name
		if _, exists := options[key]; exists {
			key = name + "#" + call.ID
		}
		options[key] = "tool " + name
		index[key] = i
	}
	ans, ok := DecideChoice(ctx, g, state, "next_tool", "Which tool should run first among the proposed calls?", options)
	if !ok {
		return calls
	}
	first, exists := index[ans.Choice]
	if !exists || first == 0 {
		return calls
	}
	out := make([]gateway.ToolCall, 0, len(calls))
	out = append(out, calls[first])
	for i, call := range calls {
		if i != first {
			out = append(out, call)
		}
	}
	return out
}
