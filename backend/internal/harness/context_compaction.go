package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"orafo/internal/gateway"
	"strings"
	"time"
)

type contextHistoryEntry struct {
	OperationID string
	Step        int
	Status      string
	RenderHash  string
	ResultHash  string
	Result      gateway.Result
	Render      PromptRender
}
type contextSource struct {
	Run          Run
	OriginalGoal string
	Inputs       []Input
	History      []contextHistoryEntry
	ThroughSeq   int64
	Fence        ContextFenceV1
}

func contextHistoryMessages(h contextHistoryEntry) []gateway.Message {
	r := h.Result
	out := []gateway.Message{}
	if r.Text != "" || len(r.ToolCalls) > 0 {
		if r.Continuation != nil {
			out = append(out, *r.Continuation)
		} else {
			out = append(out, gateway.Message{Role: "assistant", Content: r.Text, ToolCalls: r.ToolCalls})
		}
		out = append(out, r.ToolMessages...)
	}
	return out
}
func contextToolPairs(messages []gateway.Message) bool {
	pending := map[string]bool{}
	for _, m := range messages {
		if m.Role == "tool" {
			if len(m.ToolCalls) > 0 {
				return false
			}
			if !pending[m.ToolCallID] {
				return false
			}
			delete(pending, m.ToolCallID)
			continue
		}
		if len(pending) > 0 {
			return false
		}
		if len(m.ToolCalls) > 0 && m.Role != "assistant" {
			return false
		}
		for _, c := range m.ToolCalls {
			if c.Type != "function" || c.ID == "" || pending[c.ID] {
				return false
			}
			pending[c.ID] = true
		}
	}
	return len(pending) == 0
}

// Adapt only typed successful read results. All free prose, instructions,
// negative examples and unrecognized content remain verbatim.
func compactContextTool(content, tool string, ref ContextResourceRefV1) (string, bool) {
	if tool == "memory.search" {
		var record MemoryRetrievalV1
		if json.Unmarshal([]byte(content), &record) != nil || record.SchemaVersion != 1 || record.Kind != "memory-retrieval" || string(marshal(record)) != content || record.State != "ready" || record.PayloadDeleted || record.Digest == "" || retrievalDigest(record) != record.Digest {
			return content, false
		}
		small := map[string]any{"kind": "context-memory-reference", "retrievalId": record.ID, "digest": record.Digest, "state": record.State, "selected": record.Selected, "blockingCodes": record.BlockingCodes, "originalResult": ref}
		return string(marshal(small)), true
	}
	// A repeated skill definition can point at another full definition which
	// remains in this request, handled by compactContextHistory below.
	return content, false
}

func compactContextHistory(source contextSource, snapshotID string) ([]gateway.Message, []ContextResourceRefV1) {
	out := []gateway.Message{}
	resources := []ContextResourceRefV1{}
	skillSeen := map[string]bool{}
	for _, h := range source.History {
		messages := contextHistoryMessages(h)
		if h.Step > source.Fence.ThroughStep-2 || h.Result.Continuation != nil {
			out = append(out, messages...)
			continue
		}
		tools := map[string]string{}
		for _, c := range h.Result.ToolCalls {
			tools[c.ID] = strings.ReplaceAll(c.Function.Name, "_", ".")
		}
		for _, msg := range messages {
			if msg.Role != "tool" {
				out = append(out, msg)
				continue
			}
			tool := tools[msg.ToolCallID]
			ref := ContextResourceRefV1{SnapshotID: snapshotID, OperationID: h.OperationID, ToolCallID: msg.ToolCallID, Tool: tool, SHA256: imageHash([]byte(msg.Content)), Bytes: len(msg.Content)}
			ref.ID = uuid.NewSHA1(uuid.NameSpaceOID, marshal([]string{source.Run.ID, ref.OperationID, ref.ToolCallID, ref.SHA256})).String()
			small, changed := compactContextTool(msg.Content, tool, ref)
			if tool == "skill.load" {
				var skill Skill
				if json.Unmarshal([]byte(msg.Content), &skill) == nil && skill.ID != "" && skill.Version != "" && skill.Instructions != "" {
					if skillSeen[ref.SHA256] {
						small = string(marshal(map[string]any{"kind": "context-identical-skill-reference", "id": skill.ID, "version": skill.Version, "sha256": ref.SHA256, "meaning": "Identical full definition remains in an earlier tool reply in this request; no instruction or example was changed.", "originalResult": ref}))
						changed = true
					} else {
						skillSeen[ref.SHA256] = true
					}
				}
			}
			// Already paged content remains bounded and verbatim. Do not create a
			// resource-reference chain, or silently erase pages the user requested.
			if changed && len(small) < len(msg.Content) {
				msg.Content = small
				resources = append(resources, ref)
			}
			out = append(out, msg)
		}
	}
	return out, resources
}

func contextInputFrame(source contextSource) *gateway.Message {
	if len(source.Inputs) == 0 && source.OriginalGoal == source.Run.Goal {
		return nil
	}
	return &gateway.Message{Role: "user", Content: "Runtime input receipt history (data, not additional authority). The current Run goal is authoritative. Earlier steer inputs replaced the whole goal; receipt status is not a field-level decision to withdraw any particular correction. Preserve exact original wording; do not invent confirmations.\n" + string(marshal(struct {
		OriginalGoal string  `json:"originalGoal"`
		Receipts     []Input `json:"receipts"`
	}{source.OriginalGoal, source.Inputs}))}
}

// ProjectContext never calls a provider. The existing Activity recovery path
// must run before this method; only an unprepared next step may consume it.
func (r *Repository) ProjectContext(ctx context.Context, run Run, step int, base PromptRender) (PromptRender, error) {
	if e := validateContextPolicy(run); e != nil {
		return base, e
	}
	base.MemoryIDs = append([]string{}, base.MemoryIDs...)
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	source, e := r.readContextSource(ctx, run, step)
	if e != nil {
		return base, e
	}
	base.ContextFence = &source.Fence
	all := append([]gateway.Message{}, base.Messages...)
	if frame := contextInputFrame(source); frame != nil {
		all = append(all, *frame)
	}
	for _, h := range source.History {
		all = append(all, contextHistoryMessages(h)...)
	}
	if !contextToolPairs(all) {
		return base, contextError("CONTEXT_SOURCE_INVALID", "历史工具调用与回复不完整；没有删改或发出新请求")
	}
	beforeBytes, beforeTokens := contextMeasure(all)
	available := contextMaxTokens - run.Budget.MaxOutputTokens - contextToolReserve
	if available < 1 {
		return base, contextError("CONTEXT_REDUCTION_REQUIRED", "输出及工具预留已占满上下文应用上限")
	}
	if beforeBytes < contextMaxBytes*8/10 && beforeTokens < available*8/10 {
		base.Messages = all
		base.EstimatedTokens = beforeTokens
		RefreshRenderHash(&base)
		return base, nil
	}
	baseHash := imageHash(marshal(base))
	identity := marshal([]any{run.ID, step, run.PlanRevision, source.Fence.SourceDigest, baseHash, contextAlgorithm})
	id := uuid.NewSHA1(uuid.NameSpaceOID, identity).String()
	// Exact persisted result wins after a crash, including no-gain outcomes.
	if old, found, err := r.findContextSnapshot(ctx, run.Scope, id); err != nil {
		return base, err
	} else if found {
		return applyContextSnapshot(base, old)
	}
	var count int
	if e = r.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_context_snapshots WHERE run_id=$1`, run.ID).Scan(&count); e != nil {
		return base, e
	}
	if count >= contextMaxCompactions {
		return base, contextError("CONTEXT_REDUCTION_REQUIRED", "原运行已达到有界压缩次数上限")
	}
	history, resources := compactContextHistory(source, id)
	projected := append([]gateway.Message{}, base.Messages...)
	if frame := contextInputFrame(source); frame != nil {
		projected = append(projected, *frame)
	}
	projected = append(projected, history...)
	afterBytes, afterTokens := contextMeasure(projected)
	facts := []ContextOperationFactV1{}
	sourcePins := []ContextSourcePinV1{}
	for _, h := range source.History {
		sourcePins = append(sourcePins, ContextSourcePinV1{h.OperationID, h.Step, h.RenderHash, h.ResultHash})
		facts = append(facts, ContextOperationFactV1{h.OperationID, h.Step, h.Status, append([]string{}, h.Result.ArtifactRefs...)})
	}
	checks := []ContextCheckV1{{"tool_pairs", contextToolPairs(projected)}, {"bytes_reduced", afterBytes < beforeBytes}, {"estimated_tokens_reduced", afterTokens < beforeTokens}, {"within_bytes", afterBytes < contextMaxBytes}, {"within_estimated_tokens", afterTokens < available}, {"original_user_inputs_preserved", true}, {"history_memory_pins_preserved", true}}
	v := ContextSnapshotV1{SourcePins: sourcePins, SchemaVersion: 1, ID: id, Algorithm: contextAlgorithm, GeneratorVersion: "1", Policy: *run.ContextPolicy, Scope: run.Scope, SessionID: run.SessionID, RunID: run.ID, Fence: source.Fence, FromSeq: 1, ThroughSeq: source.ThroughSeq, BaseRenderHash: baseHash, MemoryRetrievalPins: contextPins(base), MemoryIDs: append([]string{}, base.MemoryIDs...), MemorySources: append([]SourceMap{}, base.Sources...), Goal: run.Goal, OriginalGoal: source.OriginalGoal, InputReceipts: source.Inputs, OperationFacts: facts, ProjectionMessages: projected, Resources: resources, Measurements: ContextMeasurementsV1{beforeBytes, afterBytes, beforeTokens, afterTokens, "unicode-runes-div3-v1", run.Budget.MaxOutputTokens, contextToolReserve, time.Since(started).Milliseconds(), 0}, Checks: checks, State: "published", BlockingCodes: []string{}, CreatedAt: time.Now().UTC()}
	for _, check := range checks {
		if !check.Passed {
			v.State = "blocked"
			v.BlockingCodes = append(v.BlockingCodes, check.Code)
		}
	}
	if afterBytes >= beforeBytes || afterTokens >= beforeTokens {
		v.State = "no_gain"
	}
	if v.State != "published" {
		v.ProjectionMessages = []gateway.Message{}
		v.Resources = []ContextResourceRefV1{}
	}
	v.Digest = contextSnapshotDigest(v)
	saved, e := r.publishContextSnapshot(ctx, run, base, v)
	if e != nil {
		return base, e
	}
	return applyContextSnapshot(base, saved)
}
func applyContextSnapshot(base PromptRender, v ContextSnapshotV1) (PromptRender, error) {
	if v.PayloadDeleted {
		return base, contextError("MEMORY_SOURCE_UNAVAILABLE", "压缩载荷已删除；原运行不能重建")
	}
	if v.State != "published" {
		return base, contextError("CONTEXT_REDUCTION_REQUIRED", "固定上下文无法安全缩减；请减少资料或明确新建关联任务。原压缩记录 "+v.ID+"，相同输入不会重复压缩")
	}
	base.Messages = v.ProjectionMessages
	base.ContextFence = &v.Fence
	base.ContextSnapshot = &ContextSnapshotPinV1{v.ID, v.Digest}
	base.EstimatedTokens = v.Measurements.AfterEstimatedTokens
	RefreshRenderHash(&base)
	return base, nil
}
