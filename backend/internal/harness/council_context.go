package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"unicode/utf8"
)

const councilInitialTokensV2 = 8000
const councilContextTokens = 24000

func councilExcerpt(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + " [explicit excerpt; complete original retained in observation receipt]"
}
func councilHistoryView(history []gateway.Message, limit int) []gateway.Message {
	out := make([]gateway.Message, len(history))
	copy(out, history)
	for i, m := range out {
		if m.Role == "assistant" {
			out[i].Content = councilExcerpt(m.Content, 600)
			continue
		}
		if m.Role != "tool" {
			continue
		}
		var receipt data.CouncilObservationReceipt
		if json.Unmarshal([]byte(m.Content), &receipt) != nil || receipt.ToolVersion != 2 {
			out[i].Content = councilExcerpt(m.Content, 600)
			continue
		}
		gaps := []string{}
		for _, g := range receipt.Gaps {
			if len(gaps) == 2 {
				break
			}
			gaps = append(gaps, councilExcerpt(g, 100))
		}
		dataExcerpt := ""
		if limit > 0 {
			dataExcerpt = councilExcerpt(string(receipt.Data), limit)
		}
		out[i].Content = string(marshal(map[string]any{"id": receipt.ID, "toolName": receipt.ToolName, "status": receipt.Status, "sourceType": receipt.SourceType, "sourceUrl": councilExcerpt(receipt.SourceURL, 300), "observedAt": receipt.ObservedAt, "coverage": councilExcerpt(receipt.Coverage, 200), "gaps": gaps, "originalContentHash": receipt.ContentHash, "dataExcerpt": dataExcerpt, "dataExcerptLimit": limit, "excerptOnly": true, "fullReceiptRetained": true}))
	}
	return out
}
func compileCouncilBase(run Run) (PromptRender, error) {
	max := councilContextTokens
	if run.CouncilTools != nil {
		max = councilInitialTokensV2
	}
	return Compile(run.Prompt, run.Goal, nil, max)
}
func appendCouncilHistory(render *PromptRender, run Run, history []gateway.Message) error {
	for _, limit := range []int{1000, 600, 200, 0} {
		candidate := *render
		view := councilHistoryView(history, limit)
		candidate.Messages = append(append([]gateway.Message{}, render.Messages...), view...)
		candidate.Sources = append([]SourceMap{}, render.Sources...)
		for i := len(candidate.Messages) - len(view); i < len(candidate.Messages); i++ {
			candidate.Sources = append(candidate.Sources, SourceMap{MessageIndex: i, Source: "council.original-observation-excerpt", Revision: run.Revision})
		}
		raw := marshal(candidate.Messages)
		candidate.EstimatedTokens = (utf8.RuneCount(raw) + 2) / 3
		RefreshRenderHash(&candidate)
		if candidate.EstimatedTokens <= councilContextTokens && len(raw) <= 180000 {
			*render = candidate
			return nil
		}
	}
	return &RuntimeError{"COUNCIL_CONTEXT_TOO_LARGE", "原观测回执保留；安全节选仍超上下文上限，未新增模型调用"}
}
func (r *Repository) compileCouncil(ctx context.Context, run Run) (PromptRender, error) {
	render, e := compileCouncilBase(run)
	if e != nil || run.CouncilTools == nil {
		return render, e
	}
	history, e := r.HistoryMessages(ctx, run.ID)
	if e != nil {
		return render, e
	}
	e = appendCouncilHistory(&render, run, history)
	return render, e
}

func sameCouncilTools(a, b []any) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return councilReceiptHash(a) == councilReceiptHash(b)
}
func councilToolReplyValid(run Run, attempt Attempt) bool {
	if validateCouncilRun(run) != nil || len(attempt.Result.Artifacts) > 0 || len(attempt.Result.ArtifactRefs) > 0 {
		return false
	}
	if len(attempt.Result.ToolCalls) == 0 {
		return true
	}
	if run.CouncilTools == nil || attempt.Step != 1 || len(attempt.Result.ToolCalls) > 4 {
		return false
	}
	seen := map[string]bool{}
	for _, call := range attempt.Result.ToolCalls {
		if call.Type != "function" || !councilCallID.MatchString(call.ID) || seen[call.ID] || len(call.Function.Arguments) > 4096 {
			return false
		}
		seen[call.ID] = true
	}
	return true
}
