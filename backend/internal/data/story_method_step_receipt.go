package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

func storyStepCanonical(scope domain.StoryMethodSourceScopeV1, p domain.StoryMethodStepPlanV1) (string, string) {
	p = normalizeStoryStepPlan(p)
	raw := marshalJSON(struct {
		Scope   domain.StoryMethodSourceScopeV1 `json:"scope"`
		Request domain.StoryMethodStepPlanV1    `json:"request"`
	}{scope, p})
	return string(raw), Hash(string(raw))
}
func normalizeStoryStepPlan(p domain.StoryMethodStepPlanV1) domain.StoryMethodStepPlanV1 {
	var body domain.Row
	if json.Unmarshal(p.Command.Payload, &body) == nil && body != nil {
		p.Command.Payload = marshalJSON(body)
	}
	return p
}
func validStoryStepPlan(plan domain.StoryMethodStepPlanV1) error {
	plan = normalizeStoryStepPlan(plan)
	if e := plan.Command.Validate(); e != nil {
		return e
	}
	if e := plan.Request.Action.Validate(); e != nil {
		return e
	}
	if e := plan.Request.Operation.Validate(); e != nil {
		return e
	}
	if (plan.BeforeSource == nil) == (plan.BeforeOriginal == nil) || (plan.BeforeOriginal != nil) != (plan.Request.Operation.Kind == "outline-apply") {
		return storyActionConflict("原话与已有剧本来源必须明确二选一")
	}
	copy := plan
	copy.Digest = ""
	if plan.SchemaVersion != 1 || plan.Kind != "story-method-step-plan" || !domain.ValidSHA256(plan.Digest) || Hash(string(marshalJSON(copy))) != plan.Digest || len(plan.Changes) == 0 || len(plan.Command.EditLeases) != 0 {
		return domain.E("story_method_action_invalid", "核对计划不完整")
	}
	if plan.Command.CommandID != domain.StoryMethodDerivedID(plan.Request.Action.MessageID, "command", plan.Request.Operation.Kind) || plan.Command.CorrelationID != plan.Request.Action.MessageID || plan.Command.BranchID != plan.Request.Action.BranchID {
		return storyActionConflict("原计划的命令身份不一致")
	}
	return nil
}
func scanStoryStepReceipt(row pgx.Row) (domain.StoryMethodStepReceiptV1, error) {
	var out domain.StoryMethodStepReceiptV1
	var raw []byte
	var id, parent, actor, canonical, hash, state string
	var at time.Time
	var applied *time.Time
	if e := row.Scan(&id, &parent, &actor, &canonical, &hash, &state, &raw, &at, &applied); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "execute-domain-step" || out.Request == nil || out.InvocationID != parent || out.MessageID != id || out.Scope.ActorID != actor || out.State != state || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, storyActionConflict("原动作记录无法完整核对")
	}
	normalized := normalizeStoryStepPlan(*out.Request)
	out.Request = &normalized
	c, h := storyStepCanonical(out.Scope, *out.Request)
	if c != canonical || h != hash {
		return out, storyActionConflict("原动作请求摘要不一致")
	}
	if e := validStoryStepPlan(*out.Request); e != nil {
		return out, e
	}
	if out.Request.Request.Action.MessageID != id || out.Request.Request.Action.InvocationID != parent || out.Request.Command.Actor.ID != actor {
		return out, storyActionConflict("原动作身份不一致")
	}
	if state == "applied" {
		if out.Result == nil || out.AppliedAt == nil || applied == nil || !out.AppliedAt.Equal(*applied) || out.Result.CommandID != out.Request.Command.CommandID || out.Result.EventID < 1 || out.Result.BranchID != out.Scope.BranchID || out.Result.BranchHeadRevision < 1 || out.Result.Replayed {
			return out, storyActionConflict("原动作写入事实不完整")
		}
		if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(out.Result.Changes)), marshalJSON(out.Request.Changes)) {
			return out, storyActionConflict("原动作完整变更组无法核对")
		}
	} else if state != "received" && state != "rejected" || out.Result != nil || out.AppliedAt != nil || applied != nil {
		return out, storyActionConflict("原动作状态无法核对")
	}
	if state == "rejected" && !permanentStoryMethodStepCode(out.Code) {
		return out, storyActionConflict("原拒绝原因不可核对")
	}
	return out, nil
}

const storyStepReceiptColumns = `message_id::text,invocation_id,actor_id::text,canonical_request,request_hash,state,receipt,received_at,applied_at`

func (s *Store) StoryMethodStepReceipt(ctx context.Context, p Principal, project, branch, parent, id string) (domain.StoryMethodStepReceiptV1, error) {
	out := domain.StoryMethodStepReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "execute-domain-step", State: "not_found", Scope: storySourceIdentity(p, project, branch), InvocationID: parent, MessageID: id}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	v, e := scanStoryStepReceipt(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent {
		return out, domain.E("not_found", "此身份不能读取原动作证明")
	}
	return v, nil
}

// Persist-before-execute is intentional. A received receipt is not application.
// If transport/process stops, only explicit same-content retry executes the
// original reserved command; GET never invokes it.
func (s *Store) ReserveStoryMethodStep(ctx context.Context, p Principal, project string, plan domain.StoryMethodStepPlanV1) (domain.StoryMethodStepReceiptV1, error) {
	plan = normalizeStoryStepPlan(plan)
	var out domain.StoryMethodStepReceiptV1
	if e := validStoryStepPlan(plan); e != nil {
		return out, e
	}
	a := plan.Request.Action
	scope := storySourceIdentity(p, project, a.BranchID)
	canonical, hash := storyStepCanonical(scope, plan)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockStoryActionParent(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, a.BranchID)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	old, e := scanStoryStepReceipt(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原动作身份不能换用其他内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	operation := domain.StoryMethodDerivedID(a.MessageID, "operation", plan.Request.Operation.Kind)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(plan.Command.CommandID)); e != nil {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 UNION ALL SELECT 1 FROM text_revision_admissions WHERE id=$1 UNION ALL SELECT 1 FROM story_method_operations WHERE command_id=$1)`, plan.Command.CommandID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, storyActionConflict("原命令身份已被占用")
	}
	if e = CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, project); e != nil {
		return out, e
	}
	compiled, e := compileStoryStep(ctx, tx, p, row, plan.Request, operation)
	if e != nil {
		return out, e
	}
	if !sameTextRevisionJSON(marshalJSON(compiled), marshalJSON(plan)) {
		return out, storyActionConflict("核对后来源或完整变更组已变化")
	}
	// Pin the installed version and reserve one local action under the same lock.
	var enabled, withinDeadline bool
	var maximum, used int
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=(i.dependency_lock->>'installId') AND s.status='enabled' AND s.dependency_lock_id=(i.dependency_lock->>'id')),now()<i.created_at+make_interval(secs=>(i.budget->>'maxDurationSeconds')::integer),(i.budget->>'maxLocalOperations')::integer,(SELECT count(*) FROM story_method_budget_allocations b WHERE b.invocation_id=i.invocation_id AND (b.allocation->>'localOperations')::integer>0 AND b.state<>'confirmed_unused') FROM story_method_invocations i WHERE invocation_id=$1`, a.InvocationID).Scan(&enabled, &withinDeadline, &maximum, &used)
	if e != nil {
		return out, e
	}
	if !enabled {
		return out, storyActionConflict("原安装已停用或版本改变")
	}
	if !withinDeadline || used >= maximum {
		return out, domain.E("story_method_budget_exceeded", "本次方法的本地操作额度或时限已用完，原记录仍可核对")
	}
	allocation := domain.Row{"localOperations": 1}
	if plan.Command.Type == "transcript.start" {
		// The original ASR worker owns dispatch/recovery. Reserving its paid
		// operation is still part of this parent, not a free side channel.
		var providerMaximum, providerUsed int
		if e = tx.QueryRow(ctx, `SELECT (i.budget->>'maxProviderOperations')::integer,COALESCE((SELECT sum(COALESCE((b.allocation->>'providerOperations')::integer,0)) FROM story_method_budget_allocations b WHERE b.invocation_id=i.invocation_id AND b.state<>'confirmed_unused'),0) FROM story_method_invocations i WHERE invocation_id=$1`, a.InvocationID).Scan(&providerMaximum, &providerUsed); e != nil {
			return out, e
		}
		if providerUsed >= providerMaximum {
			return out, domain.E("story_method_budget_exceeded", "本次方法的外部请求额度已用完，未派发转录")
		}
		allocation["providerOperations"] = 1
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	// Match the JSON receipt representation independently of process time.Local.
	at = at.UTC()
	out = domain.StoryMethodStepReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "execute-domain-step", State: "received", Scope: scope, MessageID: a.MessageID, InvocationID: a.InvocationID, Request: &plan, CanonicalRequest: canonical, RequestHash: hash, Code: "STORY_METHOD_ACTION_RECEIVED", Message: "原操作已保留，尚待写入", RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,received_at) VALUES($1,$2,$3,$4,$5,'received',$6,$7)`, a.MessageID, a.InvocationID, p.UserID, canonical, hash, marshalJSON(out), at); e != nil {
		return out, e
	}
	commandCanonical := string(marshalJSON(plan.Command))
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_operations(id,invocation_id,action_id,item_id,generation,kind,command_id,canonical_request,request_hash,source_digest,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'prepared')`, operation, a.InvocationID, a.MessageID, a.ItemID, a.Generation, plan.Request.Operation.Kind, plan.Command.CommandID, commandCanonical, Hash(commandCanonical), a.SourceDigest); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_item_generations(item_id,generation,source_digest,operation_ids) VALUES($1,$2,$3,$4) ON CONFLICT(item_id,generation) DO UPDATE SET operation_ids=story_method_item_generations.operation_ids||EXCLUDED.operation_ids`, a.ItemID, a.Generation, a.SourceDigest, marshalJSON([]string{operation})); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_budget_allocations(operation_id,invocation_id,allocation,state) VALUES($1,$2,$3,'reserved')`, operation, a.InvocationID, marshalJSON(allocation)); e != nil {
		return out, e
	}
	// Return the same strictly checked stored representation as GET/replay.
	// Nested domain.Row values otherwise retain different Go map types from
	// their JSON readback despite identical canonical bytes.
	out, e = scanStoryStepReceipt(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return domain.StoryMethodStepReceiptV1{}, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) ExecuteStoryMethodStep(ctx context.Context, p Principal, project string, in domain.StoryMethodExecuteStepV1) (domain.StoryMethodStepReceiptV1, error) {
	in.Plan = normalizeStoryStepPlan(in.Plan)
	receipt, e := s.ReserveStoryMethodStep(ctx, p, project, in.Plan)
	if e != nil {
		return receipt, e
	}
	if receipt.State != "received" {
		return receipt, nil
	}
	c := in.Plan.Command
	c.EditLeases = in.EditLeases
	if _, e = s.execute(ctx, p, c, &storyMethodCommandBridge{plan: in.Plan}); e != nil {
		var de *domain.Error
		if errors.As(e, &de) && !de.Retryable && permanentStoryMethodStepCode(de.Code) {
			return s.rejectStoryMethodStep(ctx, p, project, in.Plan, de)
		}
		return receipt, e
	}
	a := in.Plan.Request.Action
	return s.StoryMethodStepReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}

func permanentStoryMethodStepCode(code string) bool {
	switch code {
	case "story_method_action_conflict", "story_method_source_changed", "revision_conflict", "constraint_violation", "source_changed", "range_invalid", "already_applied", "no_change":
		return true
	}
	return false
}
func (s *Store) rejectStoryMethodStep(ctx context.Context, p Principal, project string, plan domain.StoryMethodStepPlanV1, cause *domain.Error) (domain.StoryMethodStepReceiptV1, error) {
	var out domain.StoryMethodStepReceiptV1
	a := plan.Request.Action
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
	out, e = scanStoryStepReceipt(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	canonical, hash := storyStepCanonical(storySourceIdentity(p, project, a.BranchID), plan)
	if out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, storyActionConflict("原动作不能更改身份")
	}
	if out.State != "received" {
		return out, nil
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, storyActionConflict("原命令已有写入，不能改记为拒绝")
	}
	out.State = "rejected"
	out.Code = cause.Code
	out.Message = cause.Message
	if _, e = tx.Exec(ctx, `UPDATE story_method_actions SET state='rejected',receipt=$2 WHERE message_id=$1`, a.MessageID, marshalJSON(out)); e != nil {
		return out, e
	}
	operation := domain.StoryMethodDerivedID(a.MessageID, "operation", plan.Request.Operation.Kind)
	if _, e = tx.Exec(ctx, `UPDATE story_method_operations SET state='failed',result=$2 WHERE id=$1 AND state='prepared'`, operation, marshalJSON(out)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_budget_allocations SET state='confirmed_unused' WHERE operation_id=$1 AND state='reserved'`, operation); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (b *storyMethodCommandBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	a := b.plan.Request.Action
	receipt, e := scanStoryStepReceipt(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	if receipt.State != "received" || !sameTextRevisionJSON(marshalJSON(receipt.Request), marshalJSON(b.plan)) {
		return storyActionConflict("原动作已变化，整次未写入")
	}
	if v := b.plan.Request.Operation.Editing; v != nil && v.Operation.Kind == "auxiliary-create" {
		if v.Context == nil || c.Type != "entity.create" {
			return storyActionConflict("声音剪辑建立证明不完整")
		}
		if _, e = tx.Exec(ctx, `INSERT INTO story_method_edit_contexts(invocation_id,item_id,action_id,audio_entity_id,selection) VALUES($1,$2,$3,$4,$5)`, a.InvocationID, a.ItemID, a.MessageID, v.Operation.Target.EntityID, marshalJSON(v.Context)); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_items SET entity_id=$2 WHERE id=$1 AND entity_id IS NULL`, a.ItemID, v.Operation.Target.EntityID); e != nil {
			return e
		}
	}
	var head *string
	if e = tx.QueryRow(ctx, `SELECT source_head_id::text FROM story_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&head); e != nil {
		return e
	}
	if b.plan.BeforeOriginal != nil {
		// Only after the real original command was stored can it be an origin.
		actual, e := ResolveStoryMethodSourceTx(ctx, tx, p, c.ProjectID, c.BranchID, b.plan.AfterSource.Source)
		if e != nil {
			return e
		}
		pin, e := domain.StoryMethodSnapshotDigest(actual)
		if e != nil {
			return e
		}
		if head != nil || pin != b.plan.AfterSourceDigest {
			return storyActionConflict("实际起稿来源与核对计划不一致")
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='waiting_input',entity_id=$2,reason='原提案已明确应用，剧本和分镜仍待整组核对' WHERE id=$1`, a.ItemID, actual.ScriptEntity.ID); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_operations SET state='succeeded' WHERE item_id=$1 AND generation=$2 AND kind='creative-idea' AND state='waiting_review'`, a.ItemID, a.Generation); e != nil {
			return e
		}
	}
	sourceID := domain.StoryMethodDerivedID(a.MessageID, "source", "after")
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_source_lineage(id,invocation_id,previous_id,action_id,snapshot,snapshot_digest,command_id,effect_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, sourceID, a.InvocationID, head, a.MessageID, marshalJSON(b.plan.AfterSource), b.plan.AfterSourceDigest, c.CommandID, Hash(string(marshalJSON(b.plan.Changes)))); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET source_head_id=$2,revision=revision+1 WHERE invocation_id=$1`, a.InvocationID, sourceID); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET revision=revision+1 WHERE id=$1`, a.GroupID); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET revision=revision+1 WHERE id=$1`, a.ItemID); e != nil {
		return e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return e
	}
	// Match the JSON receipt representation independently of process time.Local.
	at = at.UTC()
	receipt.State = "applied"
	receipt.AppliedAt = &at
	receipt.Result = &result
	receipt.Code = "STORY_METHOD_ACTION_APPLIED"
	receipt.Message = "原操作已写入，阶段仍须核对和明确接收"
	if _, e = tx.Exec(ctx, `UPDATE story_method_actions SET state='applied',receipt=$2,applied_at=$3 WHERE message_id=$1`, a.MessageID, marshalJSON(receipt), at); e != nil {
		return e
	}
	operation := domain.StoryMethodDerivedID(a.MessageID, "operation", b.plan.Request.Operation.Kind)
	if _, e = tx.Exec(ctx, `UPDATE story_method_operations SET state='succeeded',result=$2 WHERE id=$1`, operation, marshalJSON(result)); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_budget_allocations SET state='consumed',actual='{"localOperations":1}' WHERE operation_id=$1`, operation); e != nil {
		return e
	}
	// The operation keeps the exact original request bytes. Existing command
	// receipt columns have narrower profiles; do not widen those old contracts.
	var originalHash string
	if e = tx.QueryRow(ctx, `SELECT request_hash FROM commands WHERE id=$1`, c.CommandID).Scan(&originalHash); e != nil {
		return e
	}
	if originalHash != Hash(string(canonical)) {
		return storyActionConflict("原命令与方法记录摘要不一致")
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID)
	return e
}
