package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

func storyReopenCanonical(scope domain.StoryMethodSourceScopeV1, plan domain.StoryMethodReopenPlanV1) (string, string) {
	raw := marshalJSON(struct {
		Scope   domain.StoryMethodSourceScopeV1 `json:"scope"`
		Request domain.StoryMethodReopenPlanV1  `json:"request"`
	}{scope, plan})
	return string(raw), Hash(string(raw))
}
func validStoryReopenPlan(v domain.StoryMethodReopenPlanV1) error {
	if e := v.Request.Validate(); e != nil {
		return e
	}
	copy := v
	copy.Digest = ""
	if v.SchemaVersion != 1 || v.Kind != "story-method-reopen-plan" || !domain.ValidSHA256(v.Digest) || Hash(string(marshalJSON(copy))) != v.Digest || v.SourceDigest != v.Request.Action.SourceDigest || v.FromGeneration != v.Request.Action.Generation || v.ToGeneration != v.FromGeneration+1 || len(v.Groups) != 6 || v.LocalOperationsAfter != v.LocalOperationsBefore+1 || v.LocalOperationsAfter > v.MaxLocalOperations {
		return storyActionConflict("返回结构的完整预览无法核对")
	}
	return nil
}

// Parent then project/member locks are held by both callers. The previous
// acceptance remains an immutable fact; only the active pointers are reopened.
func previewStoryReopenTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.StoryMethodReopenRequestV1) (domain.StoryMethodReopenPlanV1, error) {
	a := in.Action
	out := domain.StoryMethodReopenPlanV1{SchemaVersion: 1, Kind: "story-method-reopen-plan", Scope: storySourceIdentity(p, project, a.BranchID), Request: in, SourceDigest: a.SourceDigest, FromGeneration: a.Generation, ToGeneration: a.Generation + 1, Groups: []domain.StoryMethodReopenGroupV1{}}
	if e := in.Validate(); e != nil {
		return out, e
	}
	var actor, workspace, pr, branch, control, lifecycle, key, gs, is, digest string
	var iv, gv, itv int64
	var generation int
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT p.actor_id::text,p.workspace_id::text,p.project_id::text,p.branch_id::text,i.revision,i.control,i.lifecycle,g.stage_key,g.state,g.revision,t.state,t.revision,t.generation,COALESCE(g.accepted_result_id::text,''),s.snapshot,s.snapshot_digest
 FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_items t ON t.group_id=g.id JOIN story_method_source_lineage s ON s.id=i.source_head_id
 WHERE i.invocation_id=$1 AND g.id=$2 AND t.id=$3 AND t.selected_result_id=g.accepted_result_id`, a.InvocationID, a.GroupID, a.ItemID).Scan(&actor, &workspace, &pr, &branch, &iv, &control, &lifecycle, &key, &gs, &gv, &is, &itv, &generation, &out.OriginalStructureResultID, &raw, &digest)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, storyActionConflict("原结构尚未完成确认，不能返回")
	}
	if e != nil {
		return out, e
	}
	if actor != p.UserID || workspace != p.WorkspaceID || pr != project || branch != a.BranchID {
		return out, domain.E("not_found", "当前身份不能修改这份方法")
	}
	if control != "" || lifecycle != "open" || key != "structure" || gs != "accepted" || is != "accepted" || iv != a.ExpectedInvocationRevision || gv != a.ExpectedGroupRevision || itv != a.ExpectedItemRevision || generation != a.Generation || digest != a.SourceDigest {
		return out, storyActionConflict("原阶段、代次、来源或控制状态已变化")
	}
	if e = CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, project); e != nil {
		return out, e
	}
	var original domain.StoryMethodSourceSnapshotV1
	if json.Unmarshal(raw, &original) != nil {
		return out, storyActionConflict("原来源不可核验")
	}
	if pin, err := domain.StoryMethodSnapshotDigest(original); err != nil || pin != digest {
		return out, storyActionConflict("原来源摘要不一致")
	}
	current, e := ResolveStoryMethodSourceTx(ctx, tx, p, project, a.BranchID, original.Source)
	if e != nil {
		return out, e
	}
	if pin, err := domain.StoryMethodSnapshotDigest(current); err != nil || pin != digest {
		return out, storyActionConflict("原稿已有方法外修改，不能以返回结构接受新来源")
	}
	out.ScriptDocumentID, out.ScriptRevision = original.Source.ScriptDocumentID, original.Source.ScriptRevision
	var acceptanceID string
	var proof []byte
	var checker string
	if e = tx.QueryRow(ctx, `SELECT action_id::text,proof,checker_digest FROM story_method_results WHERE id=$1 AND invocation_id=$2 AND group_id=$3 AND item_id=$4 AND generation=$5`, out.OriginalStructureResultID, a.InvocationID, a.GroupID, a.ItemID, a.Generation).Scan(&acceptanceID, &proof, &checker); e != nil {
		return out, e
	}
	accepted, e := scanStoryReview(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, acceptanceID))
	if e != nil {
		return out, e
	}
	if accepted.Scope != out.Scope || accepted.ResultID != out.OriginalStructureResultID || accepted.Check.SourceDigest != digest || accepted.Check.Digest != checker || !sameTextRevisionJSON(proof, marshalJSON(accepted.Check)) {
		return out, storyActionConflict("原结构人工确认与来源不一致")
	}
	var pending, usedLater bool
	e = tx.QueryRow(ctx, `SELECT
 EXISTS(SELECT 1 FROM story_method_operations WHERE invocation_id=$1 AND state IN('prepared','running','unknown')) OR EXISTS(SELECT 1 FROM story_method_actions WHERE invocation_id=$1 AND state='received') OR EXISTS(SELECT 1 FROM story_method_budget_allocations WHERE invocation_id=$1 AND state IN('reserved','unknown')) OR EXISTS(SELECT 1 FROM runtime_attempts a JOIN story_method_operations o ON o.run_id=a.run_id WHERE o.invocation_id=$1 AND a.status IN('dispatching','accepted_pending','unknown_outcome')) OR EXISTS(SELECT 1 FROM runtime_runs r JOIN story_method_operations o ON o.run_id=r.id WHERE o.invocation_id=$1 AND r.state NOT IN('succeeded','failed','cancelled')),
 EXISTS(SELECT 1 FROM story_method_operations o JOIN story_method_groups g ON g.id=(SELECT group_id FROM story_method_items WHERE id=o.item_id) WHERE o.invocation_id=$1 AND g.stage_key<>'structure') OR EXISTS(SELECT 1 FROM story_method_results WHERE invocation_id=$1 AND group_id<>$2) OR EXISTS(SELECT 1 FROM story_method_actions a WHERE a.invocation_id=$1 AND a.state<>'rejected' AND COALESCE(a.receipt#>>'{request,action,groupId}',a.receipt#>>'{request,request,action,groupId}')<>$2::text) OR EXISTS(SELECT 1 FROM story_method_items WHERE invocation_id=$1 AND group_id<>$2 AND (run_id IS NOT NULL OR selected_result_id IS NOT NULL OR state NOT IN('blocked','waiting_input')))`, a.InvocationID, a.GroupID).Scan(&pending, &usedLater)
	if e != nil {
		return out, e
	}
	if pending || usedLater {
		return out, storyActionConflict("后续阶段已操作，或仍有原结果待核对；不能返回结构")
	}
	rows, e := tx.Query(ctx, `SELECT id::text,stage_key,revision,state,accepted_result_id IS NOT NULL FROM story_method_groups WHERE invocation_id=$1 ORDER BY ordinal`, a.InvocationID)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var g domain.StoryMethodReopenGroupV1
		var has bool
		if e = rows.Scan(&g.ID, &g.Key, &g.Revision, &g.BeforeState, &has); e != nil {
			rows.Close()
			return out, e
		}
		g.AfterState = "blocked"
		if g.Key == "structure" {
			g.AfterState = "waiting_input"
		} else if has || g.BeforeState != "blocked" && g.BeforeState != "waiting_input" {
			rows.Close()
			return out, storyActionConflict("后续阶段已有确认或活动")
		}
		out.Groups = append(out.Groups, g)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Groups) != 6 {
		return out, storyActionConflict("原六阶段记录不完整")
	}
	var enabled, deadline bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=(i.dependency_lock->>'installId') AND s.status='enabled' AND s.dependency_lock_id=(i.dependency_lock->>'id')),now()<i.created_at+make_interval(secs=>(i.budget->>'maxDurationSeconds')::integer),(i.budget->>'maxLocalOperations')::integer,(SELECT count(*) FROM story_method_budget_allocations b WHERE b.invocation_id=i.invocation_id AND (b.allocation->>'localOperations')::integer>0 AND b.state<>'confirmed_unused') FROM story_method_invocations i WHERE invocation_id=$1`, a.InvocationID).Scan(&enabled, &deadline, &out.MaxLocalOperations, &out.LocalOperationsBefore)
	if e != nil {
		return out, e
	}
	if !enabled {
		return out, storyActionConflict("原安装已停用或版本改变")
	}
	if !deadline || out.LocalOperationsBefore >= out.MaxLocalOperations {
		return out, domain.E("story_method_budget_exceeded", "原方法本地操作额度或时限已用完；不会扩大预算或延长期限")
	}
	out.LocalOperationsAfter = out.LocalOperationsBefore + 1
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewStoryMethodReopen(ctx context.Context, p Principal, project string, in domain.StoryMethodReopenRequestV1) (domain.StoryMethodReopenPlanV1, error) {
	var out domain.StoryMethodReopenPlanV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockStoryActionParent(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, in.Action.BranchID); e != nil {
		return out, e
	}
	return previewStoryReopenTx(ctx, tx, p, project, in)
}

func scanStoryReopen(row pgx.Row) (domain.StoryMethodReopenReceiptV1, error) {
	var out domain.StoryMethodReopenReceiptV1
	var raw []byte
	var id, parent, actor, canonical, hash, state string
	var at time.Time
	var applied *time.Time
	if e := row.Scan(&id, &parent, &actor, &canonical, &hash, &state, &raw, &at, &applied); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "reopen-structure" || state != "applied" || out.State != state || out.MessageID != id || out.InvocationID != parent || out.Scope.ActorID != actor || out.Request == nil || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || applied == nil || !at.Equal(*applied) {
		return out, storyActionConflict("原返回结构回执不完整")
	}
	if e := validStoryReopenPlan(*out.Request); e != nil {
		return out, e
	}
	c, h := storyReopenCanonical(out.Scope, *out.Request)
	if c != canonical || h != hash || out.CanonicalRequest != c || out.RequestHash != h || out.Request.Scope != out.Scope || out.Request.Request.Action.InvocationID != parent || out.Request.Request.Action.MessageID != id {
		return out, storyActionConflict("原返回结构请求摘要或身份不一致")
	}
	return out, nil
}
func verifyStoryReopenOperation(ctx context.Context, tx pgx.Tx, v domain.StoryMethodReopenReceiptV1) error {
	a := v.Request.Request.Action
	var valid bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_operations o JOIN story_method_budget_allocations b ON b.operation_id=o.id WHERE o.id=$1 AND o.invocation_id=$2 AND o.action_id=$3 AND o.item_id=$4 AND o.generation=$5 AND o.kind='reopen-structure' AND o.command_id IS NULL AND o.run_id IS NULL AND o.canonical_request=$6 AND o.request_hash=$7 AND o.source_digest=$8 AND o.state='succeeded' AND b.invocation_id=o.invocation_id AND b.state='consumed' AND b.allocation='{"localOperations":1}'::jsonb AND b.actual=b.allocation AND o.result=$9::jsonb)`, domain.StoryMethodDerivedID(a.MessageID, "operation", "reopen-structure"), a.InvocationID, a.MessageID, a.ItemID, a.Generation, v.CanonicalRequest, v.RequestHash, a.SourceDigest, marshalJSON(v)).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return storyActionConflict("原返回结构的真实操作与预算记录不一致")
	}
	return nil
}
func (s *Store) StoryMethodReopenReceipt(ctx context.Context, p Principal, project, branch, parent, id string) (domain.StoryMethodReopenReceiptV1, error) {
	out := domain.StoryMethodReopenReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "reopen-structure", State: "not_found", Scope: storySourceIdentity(p, project, branch), MessageID: id, InvocationID: parent}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	v, e := scanStoryReopen(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent {
		return out, domain.E("not_found", "此身份不能读取原返回结构回执")
	}
	if e = verifyStoryReopenOperation(ctx, tx, v); e != nil {
		return out, e
	}
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	return v, nil
}
func (s *Store) ExecuteStoryMethodReopen(ctx context.Context, p Principal, project string, in domain.ExecuteStoryMethodReopenV1) (domain.StoryMethodReopenReceiptV1, error) {
	var out domain.StoryMethodReopenReceiptV1
	plan := in.Plan
	if e := validStoryReopenPlan(plan); e != nil {
		return out, e
	}
	a := plan.Request.Action
	scope := storySourceIdentity(p, project, a.BranchID)
	canonical, hash := storyReopenCanonical(scope, plan)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockStoryActionParent(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	old, e := scanStoryReopen(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原返回结构身份不能换用其他内容")
		}
		if e = verifyStoryReopenOperation(ctx, tx, old); e != nil {
			return out, e
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	fresh, e := previewStoryReopenTx(ctx, tx, p, project, plan.Request)
	if e != nil {
		return out, e
	}
	if !sameTextRevisionJSON(marshalJSON(fresh), marshalJSON(plan)) {
		return out, storyActionConflict("预览后阶段、来源或预算已经变化")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = domain.StoryMethodReopenReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "reopen-structure", State: "applied", Scope: scope, MessageID: a.MessageID, InvocationID: a.InvocationID, Request: &plan, CanonicalRequest: canonical, RequestHash: hash, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,received_at,applied_at) VALUES($1,$2,$3,$4,$5,'applied',$6,$7,$7)`, a.MessageID, a.InvocationID, p.UserID, canonical, hash, marshalJSON(out), at); e != nil {
		return out, e
	}
	op := domain.StoryMethodDerivedID(a.MessageID, "operation", "reopen-structure")
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_operations(id,invocation_id,action_id,item_id,generation,kind,canonical_request,request_hash,source_digest,state,result) VALUES($1,$2,$3,$4,$5,'reopen-structure',$6,$7,$8,'succeeded',$9)`, op, a.InvocationID, a.MessageID, a.ItemID, a.Generation, canonical, hash, a.SourceDigest, marshalJSON(out)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_item_generations(item_id,generation,source_digest,operation_ids) VALUES($1,$2,$3,$4) ON CONFLICT(item_id,generation) DO UPDATE SET operation_ids=story_method_item_generations.operation_ids||EXCLUDED.operation_ids`, a.ItemID, a.Generation, a.SourceDigest, marshalJSON([]string{op})); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_budget_allocations(operation_id,invocation_id,allocation,actual,state) VALUES($1,$2,'{"localOperations":1}','{"localOperations":1}','consumed')`, op, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='waiting_input',generation=generation+1,revision=revision+1,run_id=NULL,selected_result_id=NULL,reason=$2 WHERE id=$1`, a.ItemID, plan.Request.Reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_item_generations(item_id,generation,source_digest) VALUES($1,$2,$3)`, a.ItemID, plan.ToGeneration, a.SourceDigest); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='blocked',revision=revision+1 WHERE invocation_id=$1 AND group_id<>$2`, a.InvocationID, a.GroupID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET state=CASE WHEN id=$2 THEN 'waiting_input' ELSE 'blocked' END,accepted_result_id=NULL,revision=revision+1,blockers='[]' WHERE invocation_id=$1`, a.InvocationID, a.GroupID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID); e != nil {
		return out, e
	}
	out, e = scanStoryReopen(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
