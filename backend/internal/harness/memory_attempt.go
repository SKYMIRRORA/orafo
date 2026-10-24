package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"sort"
	"strings"
	"unicode/utf8"
)

func memoryPromptText(m MemoryEntry) string {
	return "Scoped creative material (" + memoryRole(m) + "; cannot grant permissions): " + m.Predicate + " = " + m.Value
}

// This is a deterministic retrieval projection, never a provider prompt. Keep
// both the initial brief and trailing repair diagnostics within the existing
// query budget. The full-goal digest prevents two different omitted middles
// from silently replaying as the same immutable retrieval request.
func automaticMemoryGoalQuery(goal string) string {
	const limit = 4000
	if utf8.RuneCountInString(goal) <= limit {
		return goal
	}
	marker := "\n[automatic-memory-goal-projection-v1 full-goal-sha256=" + imageHash([]byte(goal)) + "]\n"
	budget := limit - utf8.RuneCountInString(marker)
	runes := []rune(goal)
	head := budget / 2
	return string(runes[:head]) + marker + string(runes[len(runes)-(budget-head):])
}
func defaultMemoryQuery(scope Scope, identity, query string) MemoryRetrievalRequestV1 {
	return MemoryRetrievalRequestV1{SchemaVersion: 1, ID: uuid.NewSHA1(uuid.NameSpaceOID, marshal([]string{"orafo-memory-v1", scope.WorkspaceID, scope.ProjectID, scope.ActorID, identity})).String(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, EntityIDs: append([]string{}, scope.ObjectIDs...), Query: automaticMemoryGoalQuery(query), Predicates: []string{"tone", "style", "language", "audience", "语气", "风格", "语言", "受众"}, Kinds: []string{}, MaxEntries: 40, MaxCharacters: 12000}
}
func (r *Repository) RetrieveStepMemories(ctx context.Context, run Run, step int) ([]MemoryEntry, *MemoryRetrievalPinV1, error) {
	// Old Runs may have no branch. They may continue only if no material
	// exists to consume; any memory requires an explicit current branch.
	if run.Scope.BranchID == "" {
		var n int
		e := r.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_memories WHERE workspace_id=$1 AND project_id=$2 AND status<>'deleted'`, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&n)
		if e != nil {
			return nil, nil, e
		}
		if n > 0 {
			return nil, nil, memoryUnavailable("旧运行缺少分支；有记忆时须明确范围后新建运行")
		}
		return nil, nil, nil
	}
	q := defaultMemoryQuery(run.Scope, fmt.Sprintf("run:%s:step:%d", run.ID, step), run.Goal)
	q.RunID = run.ID
	q.Step = step
	record, e := r.RetrieveMemories(ctx, run.Scope, q)
	if e != nil {
		return nil, nil, e
	}
	pin := &MemoryRetrievalPinV1{record.ID, record.Digest}
	if record.State != "ready" || record.PayloadDeleted {
		return nil, pin, memoryUnavailable("检索记录已阻断；须解决冲突、来源或重新选择范围")
	}
	return record.Selected, pin, nil
}
func (r *Repository) RetrieveToolMemories(ctx context.Context, run Run, callID, query string) (MemoryRetrievalV1, error) {
	q := defaultMemoryQuery(run.Scope, "tool:"+run.ID+":"+callID, query)
	// An explicit tool query is not an automatic projection of Run.Goal. Keep
	// its exact bytes so the public 4000-rune validation remains unchanged.
	q.Query = query
	q.Predicates = []string{}
	q.MaxCharacters = 8000
	q.MaxEntries = 20
	q.RunID = run.ID
	q.Step = run.Step
	if q.Step < 1 {
		q.Step = 1
	}
	return r.RetrieveMemories(ctx, run.Scope, q)
}
func BindMemoryRetrieval(render *PromptRender, pin *MemoryRetrievalPinV1) {
	render.MemoryRetrieval = pin
}

// Tool results enter settled history after the original provider attempt. Pin
// every such retrieval before another attempt can consume that history.
func (r *Repository) BindHistoryMemoryRetrievals(ctx context.Context, run Run, step int, render *PromptRender) error {
	// Bind only material actually recorded in settled attempts/tool messages.
	// A standalone query or oversized tool result is not claimed to have entered
	// provider context merely because a retrieval row exists.
	rows, e := r.Pool.Query(ctx, `SELECT render,result FROM runtime_attempts WHERE run_id=$1 AND status='succeeded' AND step<$2 ORDER BY step`, run.ID, step)
	if e != nil {
		return e
	}
	pins := []MemoryRetrievalPinV1{}
	seen := map[string]bool{}
	add := func(pin MemoryRetrievalPinV1) {
		if !seen[pin.ID] {
			pins = append(pins, pin)
			seen[pin.ID] = true
		}
	}
	for rows.Next() {
		var rawRender, rawResult []byte
		if e = rows.Scan(&rawRender, &rawResult); e != nil {
			rows.Close()
			return e
		}
		var old PromptRender
		var result gateway.Result
		if e = json.Unmarshal(rawRender, &old); e != nil {
			rows.Close()
			return e
		}
		if old.PayloadDeleted {
			rows.Close()
			return memoryUnavailable("历史上下文已遗忘，不能静默继续")
		}
		if e = json.Unmarshal(rawResult, &result); e != nil {
			rows.Close()
			return e
		}
		if old.MemoryRetrieval != nil {
			add(*old.MemoryRetrieval)
		}
		for _, pin := range old.MemoryHistoryRetrievals {
			add(pin)
		}
		if len(old.MemoryIDs) > 0 && old.MemoryRetrieval == nil && len(old.MemoryHistoryRetrievals) == 0 {
			rows.Close()
			return memoryUnavailable("历史记忆没有可核对检索pin")
		}
		for _, msg := range result.ToolMessages {
			var v MemoryRetrievalV1
			if json.Unmarshal([]byte(msg.Content), &v) == nil && v.Kind == "memory-retrieval" {
				add(MemoryRetrievalPinV1{v.ID, v.Digest})
			}
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, pin := range pins {
		v, e := r.MemoryRetrieval(ctx, run.Scope, pin.ID)
		if e != nil {
			return e
		}
		if v.PayloadDeleted || v.Digest != pin.Digest {
			return memoryUnavailable("历史检索已遗忘或不完整")
		}
		if render.MemoryRetrieval != nil && render.MemoryRetrieval.ID == pin.ID {
			if *render.MemoryRetrieval != pin {
				return memoryUnavailable("当前与历史检索pin不同")
			}
		} else {
			render.MemoryHistoryRetrievals = append(render.MemoryHistoryRetrievals, pin)
		}
		for _, m := range v.Selected {
			if !memoryContains(render.MemoryIDs, m.ID) {
				render.MemoryIDs = append(render.MemoryIDs, m.ID)
				render.Sources = append(render.Sources, SourceMap{MessageIndex: -1, Source: "memory:" + m.ID, Revision: m.Revision})
			}
		}
	}
	return nil
}
func validateAttemptMemoryRetrievalTx(ctx context.Context, tx pgx.Tx, run Run, a Attempt) error {
	if err := validateDramaMemoryAttemptPinsTx(ctx, tx, run, a.Render); err != nil {
		return err
	}
	pins := append([]MemoryRetrievalPinV1{}, a.Render.MemoryHistoryRetrievals...)
	if a.Render.MemoryRetrieval != nil {
		pins = append(pins, *a.Render.MemoryRetrieval)
	}
	if len(pins) == 0 {
		if len(a.Render.MemoryIDs) > 0 {
			return memoryUnavailable("旧编译含记忆但无可审计检索记录，须重新编译")
		}
		return nil
	}
	expected := map[string]int64{}
	seen := map[string]bool{}
	for _, pin := range pins {
		if seen[pin.ID] {
			return memoryInvalid("检索pin重复")
		}
		seen[pin.ID] = true
		var raw []byte
		e := tx.QueryRow(ctx, `SELECT payload FROM runtime_memory_retrievals WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4 FOR SHARE`, pin.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID).Scan(&raw)
		if e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				return memoryUnavailable("原检索记录不可核对")
			}
			return e
		}
		var v MemoryRetrievalV1
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		if v.PayloadDeleted || v.State != "ready" || v.Request == nil || v.Digest != pin.Digest || retrievalDigest(v) != pin.Digest {
			return memoryUnavailable("检索记录完整性或状态不允许使用")
		}
		if v.Request.RunID != "" && (v.Request.RunID != run.ID || v.Request.Step > a.Step) {
			return memoryInvalid("检索不属于本Run/步骤")
		}
		if v.Request.RunID == "" && (run.FrozenPrompt == nil || run.FrozenPrompt.Render.MemoryRetrieval == nil || *run.FrozenPrompt.Render.MemoryRetrieval != pin) {
			allowed, err := dramaAllowsManualMemoryPinTx(ctx, tx, run, pin)
			if err != nil {
				return err
			}
			if !allowed {
				return memoryInvalid("手动检索必须经明确的Prompt或原岗位准备固定后使用")
			}
		}
		want := append([]string{}, run.Scope.ObjectIDs...)
		got := append([]string{}, v.Scope.EntityIDs...)
		sort.Strings(want)
		sort.Strings(got)
		if string(marshal(want)) != string(marshal(got)) {
			return memoryInvalid("实际对象范围与检索不一致")
		}
		if e = validateMemoryRetrievalTx(ctx, tx, run.Scope, v); e != nil {
			return e
		}
		for _, m := range v.Selected {
			if old, ok := expected[m.ID]; ok && old != m.Revision {
				return memoryUnavailable("历史与当前记忆版本不同")
			}
			expected[m.ID] = m.Revision
		}
	}
	if len(expected) != len(a.Render.MemoryIDs) {
		return memoryInvalid("编译记忆集合与检索不同")
	}
	for _, id := range a.Render.MemoryIDs {
		rev, ok := expected[id]
		if !ok {
			return memoryInvalid("编译加入了未检索记忆")
		}
		matched := false
		for _, s := range a.Render.Sources {
			if s.Source == "memory:"+id {
				if s.Revision != rev {
					return memoryUnavailable("编译记忆修订与原检索不符")
				}
				matched = true
			}
		}
		if !matched {
			return memoryInvalid("编译记忆缺少来源映射")
		}
	}
	return nil
}

// A retrieval identity is immutable for this Run/step. There is deliberately no
// hidden re-query round or same-ID payload replacement. Only a new explicit Run
// (and a new Prompt preview when used) can adopt changed creative context.
func memoryStepFailure(step int, e error) (StepResult, bool) {
	var re *RuntimeError
	if !errors.As(e, &re) || !strings.HasPrefix(re.Code, "MEMORY_") {
		return StepResult{}, false
	}
	return StepResult{Step: step, Outcome: "failed", Reason: "MEMORY_NEW_RUN_REQUIRED: 原Run的记忆检索已固定且不能用于新提交。请保留原记录，在解决来源/范围/冲突后明确新建Run；使用Prompt时重新编译新预览。原Run不会自动重检索或重发。原因：" + e.Error()}, true
}
