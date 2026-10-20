package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"reflect"
	"time"
)

func contextLockRun(ctx context.Context, tx pgx.Tx, run Run) (Run, error) {
	if e := projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return Run{}, e
	}
	// Forget holds this lock before it touches Runs and snapshots.
	if e := lockMemoryProjectTx(ctx, tx, run.Scope.WorkspaceID, run.Scope.ProjectID); e != nil {
		return Run{}, e
	}
	current, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if e != nil {
		return current, e
	}
	if !reflect.DeepEqual(current.Scope, run.Scope) || current.SessionID != run.SessionID || !reflect.DeepEqual(current.ContextPolicy, run.ContextPolicy) {
		return current, contextError("CONTEXT_SCOPE_CONFLICT", "原运行范围或策略不一致")
	}
	if time.Now().After(current.CreatedAt.Add(time.Duration(current.Budget.MaxDurationSeconds) * time.Second)) {
		return current, contextError("DEADLINE_REACHED", "原运行期限已结束，不能开始新的压缩或生成")
	}
	if current.Control != "" || current.State != Running {
		return current, contextError("CONTROL_PENDING", "新步骤已被当前运行控制停止")
	}
	if current.PlanRevision != run.PlanRevision || current.Goal != run.Goal {
		return current, contextError("PLAN_SUPERSEDED", "当前目标已变化；旧投影不可发布")
	}
	return current, validateContextPolicy(current)
}

func contextSourceTx(ctx context.Context, tx pgx.Tx, run Run, step int) (contextSource, error) {
	out := contextSource{Run: run, Inputs: []Input{}, History: []contextHistoryEntry{}}
	if step < 1 || step > run.Budget.MaxSteps || run.Step != step-1 {
		return out, contextError("CONTEXT_STEP_CONFLICT", "只能固定尚未准备的下一个步骤")
	}
	if e := tx.QueryRow(ctx, `SELECT COALESCE(payload->>'goal','') FROM runtime_events WHERE run_id=$1 AND event_type='run.accepted' ORDER BY seq LIMIT 1`, run.ID).Scan(&out.OriginalGoal); e != nil {
		if !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		return out, contextError("CONTEXT_SOURCE_INVALID", "原始用户目标事件缺失；不能只保留后来改写的目标")
	}
	if out.OriginalGoal == "" {
		return out, contextError("CONTEXT_SOURCE_INVALID", "原始用户目标已清理，不能从投影补造")
	}
	rows, e := tx.Query(ctx, `SELECT message_id,run_id,kind,text,expected_plan_revision,receipt,reason,received_at,applied_at FROM runtime_inputs WHERE run_id=$1 AND receipt<>'received' ORDER BY received_at,message_id`, run.ID)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var in Input
		if e = rows.Scan(&in.MessageID, &in.RunID, &in.Kind, &in.Text, &in.ExpectedPlanRevision, &in.Receipt, &in.Reason, &in.ReceivedAt, &in.AppliedAt); e != nil {
			rows.Close()
			return out, e
		}
		out.Inputs = append(out.Inputs, in)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	rows, e = tx.Query(ctx, `SELECT operation_id,step,status,render,result FROM runtime_attempts WHERE run_id=$1 AND step<$2 ORDER BY step`, run.ID, step)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var h contextHistoryEntry
		var render, result []byte
		if e = rows.Scan(&h.OperationID, &h.Step, &h.Status, &render, &result); e != nil {
			rows.Close()
			return out, e
		}
		var r PromptRender
		if json.Unmarshal(render, &r) != nil || json.Unmarshal(result, &h.Result) != nil {
			rows.Close()
			return out, contextError("CONTEXT_SOURCE_INVALID", "历史载荷格式无法核对")
		}
		if r.PayloadDeleted {
			rows.Close()
			return out, memoryUnavailable("历史上下文已遗忘；不能从压缩投影重建")
		}
		if h.Status != "succeeded" {
			rows.Close()
			return out, contextError("CONTEXT_OPERATION_UNRESOLVED", "已有操作尚未成功完成；先核对原操作，不启动新步骤")
		}
		h.Render = r
		h.RenderHash = imageHash(render)
		h.ResultHash = imageHash(result)
		out.History = append(out.History, h)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.History) != step-1 {
		return out, contextError("CONTEXT_SOURCE_INVALID", "历史步骤不完整，不根据投影补造")
	}
	if e = tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq),0) FROM runtime_events WHERE run_id=$1 AND event_type NOT LIKE 'context.%'`, run.ID).Scan(&out.ThroughSeq); e != nil {
		return out, e
	}
	// The event cursor is inspect metadata, not a source identity: our own
	// published event must not invalidate the snapshot. Original data hashes and
	// applied inputs fence actual content, including material without plan bump.
	historyPins := []any{}
	for _, h := range out.History {
		historyPins = append(historyPins, []any{h.OperationID, h.Step, h.Status, h.RenderHash, h.ResultHash})
	}
	inputDigest := imageHash(marshal(out.Inputs))
	sourceDigest := imageHash(marshal([]any{run.ID, run.SessionID, run.Scope, run.ContextPolicy, run.Goal, run.PlanRevision, run.Prompt, run.Brief, run.Budget, out.OriginalGoal, inputDigest, historyPins}))
	out.Fence = ContextFenceV1{sourceDigest, inputDigest, run.PlanRevision, step, step - 1}
	return out, nil
}
func (r *Repository) readContextSource(ctx context.Context, run Run, step int) (contextSource, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return contextSource{}, e
	}
	defer tx.Rollback(ctx)
	current, e := contextLockRun(ctx, tx, run)
	if e != nil {
		return contextSource{}, e
	}
	source, e := contextSourceTx(ctx, tx, current, step)
	if e != nil {
		return source, e
	}
	return source, tx.Commit(ctx)
}

func scanContextSnapshot(row rowScanner, scope Scope) (ContextSnapshotV1, error) {
	var out ContextSnapshotV1
	var raw []byte
	var ws, project, branch, actor, run, id string
	var deleted bool
	e := row.Scan(&id, &ws, &project, &branch, &actor, &run, &deleted, &raw)
	if e != nil {
		return out, e
	}
	if ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID || actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	if json.Unmarshal(raw, &out) != nil || out.ID != id || out.RunID != run || out.Scope.WorkspaceID != ws || out.Scope.ProjectID != project || out.Scope.BranchID != branch || out.Scope.ActorID != actor || out.PayloadDeleted != deleted {
		return out, contextError("CONTEXT_SNAPSHOT_INVALID", "原投影身份或结构不可核对")
	}
	if !deleted && contextSnapshotDigest(out) != out.Digest {
		return out, contextError("CONTEXT_SNAPSHOT_INVALID", "原投影摘要不一致")
	}
	return out, nil
}

const contextSnapshotColumns = `id::text,workspace_id,project_id,branch_id,actor_id,run_id,payload_deleted,payload`

func (r *Repository) findContextSnapshot(ctx context.Context, scope Scope, id string) (ContextSnapshotV1, bool, error) {
	v, e := scanContextSnapshot(r.Pool.QueryRow(ctx, `SELECT `+contextSnapshotColumns+` FROM runtime_context_snapshots WHERE id::text=$1`, id), scope)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, false, nil
	}
	return v, e == nil, e
}
func (r *Repository) publishContextSnapshot(ctx context.Context, run Run, base PromptRender, v ContextSnapshotV1) (ContextSnapshotV1, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return v, e
	}
	defer tx.Rollback(ctx)
	current, e := contextLockRun(ctx, tx, run)
	if e != nil {
		return v, e
	}
	source, e := contextSourceTx(ctx, tx, current, v.Fence.TargetStep)
	if e != nil {
		return v, e
	}
	if source.Fence != v.Fence {
		return v, contextError("CONTEXT_SOURCE_CHANGED", "压缩期间原材料已变化，旧投影未发布")
	}
	if e = validateAttemptMemoryRetrievalTx(ctx, tx, current, Attempt{Step: v.Fence.TargetStep, Render: base}); e != nil {
		return v, e
	}
	if e = validateContextHistoryMemoryPins(source, base); e != nil {
		return v, e
	}
	trusted, e := trustedContextBaseTx(ctx, tx, current, v.Fence.TargetStep, base.MemoryRetrieval)
	if e != nil {
		return v, e
	}
	if !reflect.DeepEqual(trusted.Messages, base.Messages) {
		return v, contextError("CONTEXT_SOURCE_INVALID", "编译基础消息不等于原目标、原Prompt与固定记忆；没有发布投影")
	}
	old, e := scanContextSnapshot(tx.QueryRow(ctx, `SELECT `+contextSnapshotColumns+` FROM runtime_context_snapshots WHERE id::text=$1`, v.ID), run.Scope)
	if e == nil {
		return old, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return v, e
	}
	var count int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM runtime_context_snapshots WHERE run_id=$1`, run.ID).Scan(&count); e != nil {
		return v, e
	}
	if count >= contextMaxCompactions {
		return v, contextError("CONTEXT_REDUCTION_REQUIRED", "本次运行已达到八次有界压缩上限；需要明确减少资料或新建任务")
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_context_snapshots(id,run_id,workspace_id,project_id,branch_id,actor_id,target_step,plan_revision,source_digest,algorithm,memory_ids,payload) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, v.ID, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID, v.Fence.TargetStep, v.Fence.PlanRevision, v.Fence.SourceDigest, v.Algorithm, marshal(v.MemoryIDs), marshal(v))
	if e != nil {
		return v, e
	}
	if e = appendEvent(ctx, tx, run.ID, "context."+v.State, map[string]any{"snapshotId": v.ID, "digest": v.Digest, "targetStep": v.Fence.TargetStep, "measurements": v.Measurements, "blockingCodes": v.BlockingCodes}); e != nil {
		return v, e
	}
	return v, tx.Commit(ctx)
}

func validateAttemptContextTx(ctx context.Context, tx pgx.Tx, run Run, a Attempt) error {
	if run.ContextPolicy == nil {
		if a.Render.ContextFence != nil || a.Render.ContextSnapshot != nil {
			return contextError("CONTEXT_POLICY_INVALID", "原运行未授权此上下文策略")
		}
		return nil
	}
	if time.Now().After(run.CreatedAt.Add(time.Duration(run.Budget.MaxDurationSeconds) * time.Second)) {
		return contextError("DEADLINE_REACHED", "原运行期限已结束")
	}
	if e := validateContextPolicy(run); e != nil {
		return e
	}
	if a.Request.OperationID != a.OperationID || a.RunID != run.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", run.ID, a.Step) || a.Request.Modality != "text" || a.Request.MaxOutputTokens != run.Budget.MaxOutputTokens || a.Request.Count != 1 || !reflect.DeepEqual(a.Request.Tools, ToolSchemas(run.Scope)) {
		return contextError("CONTEXT_REQUEST_INVALID", "实际步骤身份、工具或预算偏离原授权请求")
	}
	if a.Render.ContextFence == nil {
		return contextError("CONTEXT_FENCE_REQUIRED", "此运行必须固定实际上下文来源")
	}
	source, e := contextSourceTx(ctx, tx, run, a.Step)
	if e != nil {
		return e
	}
	if source.Fence != *a.Render.ContextFence {
		return contextError("CONTEXT_SOURCE_CHANGED", "实际来源或已应用输入变化；没有派发新请求")
	}
	if !reflect.DeepEqual(a.Request.Messages, a.Render.Messages) || !contextToolPairs(a.Render.Messages) {
		return contextError("CONTEXT_SNAPSHOT_INVALID", "实际请求与固定投影或工具配对不同")
	}
	n, t := contextMeasure(a.Render.Messages)
	if n >= contextMaxBytes || t+run.Budget.MaxOutputTokens+contextToolReserve >= contextMaxTokens {
		return contextError("CONTEXT_REDUCTION_REQUIRED", "最终请求超过固定应用上限或输出预留")
	}
	if e = validateContextHistoryMemoryPins(source, a.Render); e != nil {
		return e
	}
	trusted, e := trustedContextBaseTx(ctx, tx, run, a.Step, a.Render.MemoryRetrieval)
	if e != nil {
		return e
	}
	expectedMessages := append([]gateway.Message{}, trusted.Messages...)
	if frame := contextInputFrame(source); frame != nil {
		expectedMessages = append(expectedMessages, *frame)
	}
	if a.Render.ContextSnapshot == nil {
		for _, h := range source.History {
			expectedMessages = append(expectedMessages, contextHistoryMessages(h)...)
		}
	} else {
		history, _ := compactContextHistory(source, a.Render.ContextSnapshot.ID)
		expectedMessages = append(expectedMessages, history...)
	}
	if !reflect.DeepEqual(expectedMessages, a.Render.Messages) {
		return contextError("CONTEXT_SOURCE_INVALID", "实际消息不等于原材料的可信编译；未派发请求")
	}
	if p := a.Render.ContextSnapshot; p != nil {
		v, e := scanContextSnapshot(tx.QueryRow(ctx, `SELECT `+contextSnapshotColumns+` FROM runtime_context_snapshots WHERE id::text=$1 FOR SHARE`, p.ID), run.Scope)
		if e != nil {
			return e
		}
		if v.PayloadDeleted {
			return memoryUnavailable("派生上下文已删除")
		}
		if v.RunID != run.ID || v.Digest != p.Digest || v.State != "published" || v.Fence != source.Fence || !reflect.DeepEqual(v.ProjectionMessages, a.Render.Messages) || !reflect.DeepEqual(v.MemoryRetrievalPins, contextPins(a.Render)) || !reflect.DeepEqual(v.MemoryIDs, a.Render.MemoryIDs) {
			return contextError("CONTEXT_SNAPSHOT_INVALID", "派生记录与实际来源/请求/记忆集合不一致")
		}
	}
	return nil
}

func (r *Repository) ContextSnapshot(ctx context.Context, scope Scope, runID, id string) (ContextSnapshotV1, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return ContextSnapshotV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = memoryReadAuthority(ctx, tx, scope.WorkspaceID, scope.ProjectID, scope.ActorID); e != nil {
		return ContextSnapshotV1{}, e
	}
	if e = lockMemoryProjectTx(ctx, tx, scope.WorkspaceID, scope.ProjectID); e != nil {
		return ContextSnapshotV1{}, e
	}
	v, e := scanContextSnapshot(tx.QueryRow(ctx, `SELECT `+contextSnapshotColumns+` FROM runtime_context_snapshots WHERE id::text=$1 AND run_id=$2`, id, runID), scope)
	if e != nil {
		return v, e
	}
	if e = validateBranch(ctx, tx, v.Scope, false); e != nil {
		return ContextSnapshotV1{}, e
	}
	if !v.PayloadDeleted {
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, runID))
		if e != nil {
			return ContextSnapshotV1{}, e
		}
		if !reflect.DeepEqual(run.Scope, v.Scope) || run.ContextPolicy == nil {
			return ContextSnapshotV1{}, contextError("CONTEXT_SCOPE_CONFLICT", "原运行的固定范围不同")
		}
		render := PromptRender{MemoryIDs: v.MemoryIDs, MemoryHistoryRetrievals: v.MemoryRetrievalPins, Sources: v.MemorySources}
		if e = validateAttemptMemoryRetrievalTx(ctx, tx, run, Attempt{Step: v.Fence.TargetStep, Render: render}); e != nil {
			return ContextSnapshotV1{}, e
		}
	}
	return v, tx.Commit(ctx)
}

func (r *Repository) ContextResource(ctx context.Context, scope Scope, runID, snapshotID, resourceID string, cursor int) (ContextResourcePageV1, error) {
	var page ContextResourcePageV1
	if cursor < 0 {
		return page, contextError("CONTEXT_CURSOR_INVALID", "分页位置必须是非负Unicode码点")
	}
	v, e := r.ContextSnapshot(ctx, scope, runID, snapshotID)
	if e != nil {
		return page, e
	}
	if v.PayloadDeleted || v.State != "published" {
		return page, contextError("CONTEXT_SOURCE_UNAVAILABLE", "该原结果不能再从压缩记录读取")
	}
	var ref *ContextResourceRefV1
	for i := range v.Resources {
		if v.Resources[i].ID == resourceID {
			ref = &v.Resources[i]
			break
		}
	}
	if ref == nil {
		return page, pgx.ErrNoRows
	}
	var raw []byte
	var deleted bool
	e = r.Pool.QueryRow(ctx, `SELECT result,COALESCE((render->>'payloadDeleted')::boolean,false) FROM runtime_attempts WHERE run_id=$1 AND operation_id=$2 AND status='succeeded'`, runID, ref.OperationID).Scan(&raw, &deleted)
	if e != nil {
		return page, e
	}
	if deleted {
		return page, contextError("CONTEXT_SOURCE_UNAVAILABLE", "原结果已遗忘")
	}
	var result gatewayResultAlias
	if json.Unmarshal(raw, &result) != nil {
		return page, contextError("CONTEXT_SOURCE_INVALID", "原工具结果格式不符")
	}
	found := false
	content := ""
	for _, msg := range result.ToolMessages {
		if msg.ToolCallID == ref.ToolCallID {
			if found {
				return page, contextError("CONTEXT_SOURCE_INVALID", "原回复身份重复")
			}
			found = true
			content = msg.Content
		}
	}
	if !found || imageHash([]byte(content)) != ref.SHA256 || len(content) != ref.Bytes {
		return page, contextError("CONTEXT_SOURCE_CHANGED", "原工具结果已变化或缺失")
	}
	runes := []rune(content)
	if cursor > len(runes) {
		return page, contextError("CONTEXT_CURSOR_INVALID", "分页位置超出原结果")
	}
	end := cursor + 2048
	if end > len(runes) {
		end = len(runes)
	}
	page = ContextResourcePageV1{Kind: "context-resource-page", Resource: *ref, StartCodepoint: cursor, EndCodepoint: end, TotalCodepoints: len(runes), Text: string(runes[cursor:end])}
	if end < len(runes) {
		page.NextCursor = &end
	}
	// A forget or permission revocation during the source read must win before
	// returning content. This also prevents stale source pages resurrecting data.
	latest, e := r.ContextSnapshot(ctx, scope, runID, snapshotID)
	if e != nil {
		return ContextResourcePageV1{}, e
	}
	if latest.PayloadDeleted {
		return ContextResourcePageV1{}, contextError("CONTEXT_SOURCE_UNAVAILABLE", "原结果已遗忘")
	}
	return page, nil
}

// Narrow shape avoids exposing provider-private continuation in read APIs.
type gatewayResultAlias struct {
	ToolMessages []struct {
		ToolCallID string `json:"tool_call_id"`
		Content    string `json:"content"`
	} `json:"toolMessages"`
}

func purgeContextMemoryTx(ctx context.Context, tx pgx.Tx, workspace, project, id string) error {
	_, e := tx.Exec(ctx, `UPDATE runtime_context_snapshots SET payload_deleted=true,payload=jsonb_build_object('schemaVersion',1,'id',id::text,'algorithm',algorithm,'generatorVersion','1','policy',payload->'policy','scope',payload->'scope','sessionId',payload->>'sessionId','runId',run_id,'fence',payload->'fence','createdAt',created_at,'digest',payload->>'digest','payloadDeleted',true,'state','payload_deleted','projectionMessages','[]'::jsonb,'resources','[]'::jsonb,'sourcePins','[]'::jsonb,'memoryRetrievalPins','[]'::jsonb,'memoryIds','[]'::jsonb,'memorySources','[]'::jsonb,'inputReceipts','[]'::jsonb,'operationFacts','[]'::jsonb,'checks','[]'::jsonb,'blockingCodes',jsonb_build_array('MEMORY_FORGOTTEN')) WHERE workspace_id=$1 AND project_id=$2 AND (memory_ids ? $3 OR run_id IN(SELECT run_id FROM runtime_memory_retrievals WHERE workspace_id=$1 AND project_id=$2 AND memory_ids ? $3 AND run_id<>''))`, workspace, project, id)
	return e
}

// Rebuild from existing authoritative Run data and this step's original
// immutable retrieval only. The caller's rendered messages are never a source,
// and this function cannot perform a fresh retrieval or elevate a memory role.
func trustedContextBaseTx(ctx context.Context, tx pgx.Tx, run Run, step int, pin *MemoryRetrievalPinV1) (PromptRender, error) {
	q := defaultMemoryQuery(run.Scope, fmt.Sprintf("run:%s:step:%d", run.ID, step), run.Goal)
	q.RunID, q.Step = run.ID, step
	if pin == nil || pin.ID != q.ID {
		return PromptRender{}, contextError("CONTEXT_SOURCE_INVALID", "缺少该原Run步骤的固定记忆检索身份")
	}
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT payload FROM runtime_memory_retrievals WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4 FOR SHARE`, pin.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID).Scan(&raw); e != nil {
		return PromptRender{}, e
	}
	var record MemoryRetrievalV1
	if json.Unmarshal(raw, &record) != nil || record.PayloadDeleted || record.State != "ready" || record.Digest != pin.Digest || retrievalDigest(record) != pin.Digest || record.Request == nil || !reflect.DeepEqual(*record.Request, q) {
		return PromptRender{}, contextError("CONTEXT_SOURCE_INVALID", "原步骤检索内容或查询身份不符；不会重新查询")
	}
	prompt := run.Prompt
	prompt.Sections = append([]Section{}, prompt.Sections...)
	if run.Brief != nil {
		briefText, err := briefTextForRun(run)
		if err != nil {
			return PromptRender{}, err
		}
		prompt.Sections = append(prompt.Sections, Section{ID: "project-brief-frozen", Role: "user", Content: briefText, Revision: run.Brief.Revision, Required: true})
	}
	return Compile(prompt, run.Goal, record.Selected, 24000)
}

// The exact sources of historical context determine the required pins. A
// caller cannot silently omit one simply because current memory still matches.
func validateContextHistoryMemoryPins(source contextSource, render PromptRender) error {
	expected := map[string]MemoryRetrievalPinV1{}
	add := func(p MemoryRetrievalPinV1) { expected[p.ID] = p }
	for _, h := range source.History {
		if h.Render.MemoryRetrieval != nil {
			add(*h.Render.MemoryRetrieval)
		}
		for _, p := range h.Render.MemoryHistoryRetrievals {
			add(p)
		}
		for _, msg := range h.Result.ToolMessages {
			var v MemoryRetrievalV1
			if json.Unmarshal([]byte(msg.Content), &v) == nil && v.Kind == "memory-retrieval" {
				add(MemoryRetrievalPinV1{v.ID, v.Digest})
			}
		}
	}
	if render.MemoryRetrieval != nil {
		if p, ok := expected[render.MemoryRetrieval.ID]; ok && p == *render.MemoryRetrieval {
			delete(expected, p.ID)
		}
	}
	actual := map[string]MemoryRetrievalPinV1{}
	for _, p := range render.MemoryHistoryRetrievals {
		actual[p.ID] = p
	}
	if !reflect.DeepEqual(expected, actual) {
		return contextError("CONTEXT_SOURCE_INVALID", "历史检索pin不等于原已消费来源，不能省略或加入")
	}
	return nil
}
