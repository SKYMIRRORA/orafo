package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type ResearchMethodUndoReceiptV1 struct {
	SchemaVersion    int                           `json:"schemaVersion"`
	Kind             string                        `json:"kind"`
	Scope            domain.ResearchMethodScopeV1  `json:"scope"`
	InvocationID     string                        `json:"invocationId"`
	MessageID        string                        `json:"messageId"`
	State            string                        `json:"state"`
	Plan             *ResearchMethodTextUndoPlanV1 `json:"plan,omitempty"`
	CanonicalRequest string                        `json:"canonicalRequest"`
	RequestHash      string                        `json:"requestHash"`
	Revision         int64                         `json:"revision"`
	RecordsRevision  int64                         `json:"recordsRevision"`
	Result           *domain.Result                `json:"result,omitempty"`
	AfterDigest      string                        `json:"afterDigest"`
	Code             string                        `json:"code"`
	Message          string                        `json:"message"`
	RecordedAt       *time.Time                    `json:"recordedAt,omitempty"`
}

func researchUndoCanonical(p Principal, project string, plan ResearchMethodTextUndoPlanV1) (string, string) {
	raw := marshalJSON(struct {
		Scope domain.ResearchMethodScopeV1 `json:"scope"`
		Plan  ResearchMethodTextUndoPlanV1 `json:"plan"`
	}{domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: plan.Request.Action.BranchID, ActorID: p.UserID}, plan})
	return string(raw), Hash(string(raw))
}
func researchUndoPlanValid(plan ResearchMethodTextUndoPlanV1) bool {
	copy := plan
	copy.Digest = ""
	a := plan.Request.Action
	return plan.SchemaVersion == 1 && plan.Kind == "research-method-text-undo-plan" && plan.Request.Validate() == nil && plan.Command.Validate() == nil && plan.Command.Type == "command.undo" && plan.Command.CommandID == domain.ResearchMethodDerivedID(a.MessageID, "command", "draft.undo-initialize") && plan.Command.CorrelationID == a.MessageID && plan.Command.BranchID == a.BranchID && plan.AfterDigest == domain.ResearchMethodWorkingStateDigestV1(plan.After) && plan.After.Draft == nil && plan.Digest == Hash(string(marshalJSON(copy))) && len(plan.Command.EditLeases) == 0 && len(plan.Changes) == 3
}
func researchUndoPermanentCode(code string) bool {
	return researchTextPermanentCode(code) || code == "research_undo_invalid" || code == "research_undo_conflict" || code == "undo_conflict" || code == "not_undoable"
}
func scanResearchUndoReceipt(row interface{ Scan(...any) error }) (ResearchMethodUndoReceiptV1, error) {
	var out ResearchMethodUndoReceiptV1
	var message, id, actor, kind, canonical, hash, state, operation, command string
	var raw []byte
	var at time.Time
	if e := row.Scan(&message, &id, &actor, &kind, &canonical, &hash, &state, &operation, &command, &raw, &at); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "research-method-undo-receipt" || out.MessageID != message || out.InvocationID != id || out.Scope.ActorID != actor || kind != "draft.undo-initialize" || out.State != state || out.Plan == nil || !researchUndoPlanValid(*out.Plan) || out.Plan.Command.CommandID != command || out.Plan.Command.WorkspaceID != out.Scope.WorkspaceID || out.Plan.Command.ProjectID != out.Scope.ProjectID || out.Plan.Command.BranchID != out.Scope.BranchID || out.Plan.Command.Actor.ID != actor || out.Plan.Request.Action.InvocationID != id || out.Plan.Request.Action.MessageID != message || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || operation != domain.ResearchMethodDerivedID(message, "operation", "draft.undo-initialize") {
		return ResearchMethodUndoReceiptV1{}, domain.E("research_record_unverifiable", "原撤销回执范围或请求证明不完整")
	}
	c, h := researchUndoCanonical(Principal{WorkspaceID: out.Scope.WorkspaceID, UserID: actor}, out.Scope.ProjectID, *out.Plan)
	if c != canonical || h != hash {
		return ResearchMethodUndoReceiptV1{}, domain.E("research_record_unverifiable", "原撤销请求摘要不一致")
	}
	switch state {
	case "received":
		if out.Result != nil || out.AfterDigest != "" || out.Code != "RESEARCH_UNDO_RECEIVED" {
			return out, domain.E("research_record_unverifiable", "原撤销尚未写入却含结果")
		}
	case "applied":
		if out.Result == nil || out.Result.CommandID != command || out.Result.BranchID != out.Scope.BranchID || out.Result.EventID < 1 || out.Result.Replayed || out.AfterDigest != out.Plan.AfterDigest || out.Revision != out.Plan.Request.Action.ExpectedRevision+1 || out.Code != "RESEARCH_UNDO_APPLIED" || !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(out.Result.Changes)), marshalJSON(out.Plan.Changes)) {
			return out, domain.E("research_record_unverifiable", "原撤销实际完整变更无法核对")
		}
	case "rejected":
		if out.Result != nil || out.AfterDigest != "" || !researchUndoPermanentCode(out.Code) {
			return out, domain.E("research_record_unverifiable", "原撤销拒绝记录不完整")
		}
	default:
		return out, domain.E("research_record_unverifiable", "原撤销状态无效")
	}
	return out, nil
}
func verifyResearchUndoCommand(ctx context.Context, q querier, out ResearchMethodUndoReceiptV1) error {
	if out.State != "applied" {
		return nil
	}
	var raw []byte
	var hash, undone string
	e := q.QueryRow(ctx, `SELECT c.request_hash,c.result,o.undone_by::text FROM commands c JOIN commands o ON o.id=$6 WHERE c.id=$1 AND c.workspace_id=$2 AND c.project_id=$3 AND c.branch_id=$4 AND c.actor_id=$5`, out.Plan.Command.CommandID, out.Scope.WorkspaceID, out.Scope.ProjectID, out.Scope.BranchID, out.Scope.ActorID, out.Plan.OriginalCommandID).Scan(&hash, &raw, &undone)
	if e != nil {
		return e
	}
	if hash != Hash(string(marshalJSON(out.Plan.Command))) || undone != out.Plan.Command.CommandID || !sameTextRevisionJSON(raw, marshalJSON(out.Result)) {
		return domain.E("research_record_unverifiable", "原撤销与实际 Command 不一致")
	}
	return nil
}
func (s *Store) ResearchMethodUndoReceipt(ctx context.Context, p Principal, project, branch, id, message string) (ResearchMethodUndoReceiptV1, error) {
	out := ResearchMethodUndoReceiptV1{SchemaVersion: 1, Kind: "research-method-undo-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, InvocationID: id, MessageID: message, State: "not_found", Code: "RESEARCH_RECORD_UNAVAILABLE", Message: "尚未读到原撤销，不能据此推定未执行或换用请求身份"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, domain.E("research_undo_invalid", "原撤销身份无效")
	}
	if e := researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return out, e
	}
	v, e := scanResearchUndoReceipt(s.Pool.QueryRow(ctx, `SELECT `+researchTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1 AND kind='draft.undo-initialize'`, message))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return ResearchMethodUndoReceiptV1{}, e
	}
	if e == nil {
		if v.Scope != out.Scope || v.InvocationID != id {
			return ResearchMethodUndoReceiptV1{}, domain.E("not_found", "原撤销不属于当前制作")
		}
		if e = verifyResearchUndoCommand(ctx, s.Pool, v); e != nil {
			return ResearchMethodUndoReceiptV1{}, e
		}
		out = v
	}
	if e = researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return ResearchMethodUndoReceiptV1{}, e
	}
	return out, nil
}
func (s *Store) ReserveResearchMethodTextUndo(ctx context.Context, p Principal, project string, plan ResearchMethodTextUndoPlanV1) (ResearchMethodUndoReceiptV1, error) {
	var out ResearchMethodUndoReceiptV1
	if !researchUndoPlanValid(plan) {
		return out, domain.E("research_undo_invalid", "请先核对撤销完整预览")
	}
	a := plan.Request.Action
	canonical, hash := researchUndoCanonical(p, project, plan)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = researchMethodProjectLock(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if e = researchMethodParentScope(ctx, tx, p, project, a.BranchID, a.InvocationID, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "research-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	var kind string
	e = tx.QueryRow(ctx, `SELECT kind FROM research_method_actions WHERE message_id=$1`, a.MessageID).Scan(&kind)
	if e == nil {
		if kind != "draft.undo-initialize" {
			return out, domain.E("idempotency_conflict", "原操作身份属于其他动作")
		}
		old, e := scanResearchUndoReceipt(tx.QueryRow(ctx, `SELECT `+researchTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
		if e != nil {
			return out, e
		}
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原撤销不能替换内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(plan.Command.CommandID)); e != nil {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 UNION ALL SELECT 1 FROM text_revision_admissions WHERE id=$1)`, plan.Command.CommandID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, domain.E("research_action_conflict", "原命令身份已被占用")
	}
	if e = rejectReservedDomainCommand(ctx, tx, plan.Command.CommandID); e != nil {
		return out, e
	}
	row, e := one(ctx, tx, "projects", project, project, false)
	if e != nil {
		return out, e
	}
	br, e := branchRow(ctx, tx, project, a.BranchID)
	if e != nil {
		return out, e
	}
	compiled, issue := compileResearchMethodTextUndo(ctx, tx, p, branchContext(row, br), plan.Request)
	if issue == nil && !reflect.DeepEqual(compiled, plan) {
		issue = domain.E("research_undo_conflict", "原撤销完整变化与当前事实不同")
	}
	state, code, message := "received", "RESEARCH_UNDO_RECEIVED", "已保留原撤销，尚未删除原稿；请明确继续原操作"
	if issue != nil {
		var de *domain.Error
		if !errors.As(issue, &de) || de.Retryable || !researchUndoPermanentCode(de.Code) {
			return out, issue
		}
		state, code, message = "rejected", de.Code, de.Message
	}
	var at time.Time
	var revision, records int64
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now()),revision,records_revision+1 FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&at, &revision, &records); e != nil {
		return out, e
	}
	at = at.UTC()
	out = ResearchMethodUndoReceiptV1{SchemaVersion: 1, Kind: "research-method-undo-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}, InvocationID: a.InvocationID, MessageID: a.MessageID, State: state, Plan: &plan, CanonicalRequest: canonical, RequestHash: hash, Revision: revision, RecordsRevision: records, Code: code, Message: message, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,command_id,command,receipt,recorded_at)VALUES($1,$2,$3,'draft.undo-initialize',$4,$5,$6,$7,$8,$9,$10,$11)`, a.MessageID, a.InvocationID, p.UserID, canonical, hash, state, domain.ResearchMethodDerivedID(a.MessageID, "operation", "draft.undo-initialize"), plan.Command.CommandID, marshalJSON(plan.Command), marshalJSON(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=$2 WHERE invocation_id=$1`, a.InvocationID, records); e != nil {
		return out, e
	}
	out, e = scanResearchUndoReceipt(tx.QueryRow(ctx, `SELECT `+researchTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

type researchTextUndoBridge struct {
	plan   ResearchMethodTextUndoPlanV1
	record ResearchMethodRecordV1
	proof  *researchTextUndoCapability
}

func (b *researchTextUndoBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var id, ws, project, branch, actor string
	e := tx.QueryRow(ctx, `SELECT a.invocation_id,p.workspace_id,p.project_id,p.branch_id,p.actor_id FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.command_id=$1 AND a.message_id=$2 AND a.kind='draft.undo-initialize'`, c.CommandID, b.plan.Request.Action.MessageID).Scan(&id, &ws, &project, &branch, &actor)
	if e != nil {
		return e
	}
	if id != b.plan.Request.Action.InvocationID || ws != p.WorkspaceID || project != c.ProjectID || branch != c.BranchID || actor != p.UserID {
		return domain.E("research_undo_conflict", "原撤销不属于当前范围")
	}
	return researchMethodParentLock(ctx, tx, id)
}
func (b *researchTextUndoBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	a := b.plan.Request.Action
	receipt, e := scanResearchUndoReceipt(tx.QueryRow(ctx, `SELECT `+researchTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	_, hash := researchUndoCanonical(p, c.ProjectID, b.plan)
	semantic := c
	semantic.EditLeases = nil
	if receipt.State != "received" || receipt.RequestHash != hash || !sameTextRevisionJSON(marshalJSON(semantic), marshalJSON(b.plan.Command)) {
		return domain.E("research_undo_conflict", "原撤销内容或状态不同")
	}
	compiled, e := compileResearchMethodTextUndo(ctx, tx, p, project, b.plan.Request)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(compiled, b.plan) {
		return domain.E("research_undo_conflict", "原撤销范围已经变化")
	}
	b.record, e = researchMethodReadyTx(ctx, tx, p, c.ProjectID, a)
	if e != nil {
		return e
	}
	changes := []domain.Change{}
	for _, change := range b.plan.Changes {
		row, e := one(ctx, tx, tableNames[change.ResourceType], change.ResourceID, c.ProjectID, false)
		if e != nil {
			return e
		}
		change.Before = row
		changes = append(changes, change)
	}
	b.proof = &researchTextUndoCapability{scope: receipt.Scope, invocation: a.InvocationID, command: c.CommandID, original: b.plan.OriginalCommandID, workingDigest: b.record.WorkingDigest, changes: changes}
	return nil
}
func (b *researchTextUndoBridge) prepare(x *commandTx) {
	x.film = newFilmExecution("research-text-undo")
	x.film.collect = false
	x.ctx = context.WithValue(x.ctx, researchTextUndoKey{}, b.proof)
}
func (b *researchTextUndoBridge) verifyChanges(x *commandTx) error {
	if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(x.changes)), marshalJSON(b.plan.Changes)) {
		return domain.E("research_record_unverifiable", "实际撤销完整变化与已确认计划不同")
	}
	return nil
}
func (b *researchTextUndoBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	a := b.plan.Request.Action
	r := b.record
	next, e := domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0)
	if e != nil {
		return e
	}
	out, e := scanResearchUndoReceipt(tx.QueryRow(ctx, `SELECT `+researchTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now()),records_revision+1 FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&at, &out.RecordsRevision); e != nil {
		return e
	}
	at = at.UTC()
	out.RecordedAt = &at
	out.Revision = r.Revision + 1
	out.State = "applied"
	out.Result = &result
	out.AfterDigest = b.plan.AfterDigest
	out.Code = "RESEARCH_UNDO_APPLIED"
	out.Message = "本次新稿已撤销；资料、论断、大纲与历史保留，预算不退还"
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET revision=$2,records_revision=$3,working_state=$4,working_digest=$5,used_budget=$6,stage='draft',updated_at=$7 WHERE invocation_id=$1`, a.InvocationID, out.Revision, out.RecordsRevision, marshalJSON(b.plan.After), b.plan.AfterDigest, marshalJSON(next), at); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_revisions(invocation_id,revision,action_id,current_plan,source_preview,working_state,working_digest,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.InvocationID, out.Revision, a.MessageID, marshalJSON(r.CurrentPlan), marshalJSON(r.Sources), marshalJSON(b.plan.After), b.plan.AfterDigest, at); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_budget_allocations(operation_id,invocation_id,action_id,allocation,recorded_at)VALUES($1,$2,$3,$4,$5)`, domain.ResearchMethodDerivedID(a.MessageID, "operation", "draft.undo-initialize"), a.InvocationID, a.MessageID, marshalJSON(domain.ResearchMethodBudgetUsageV1{LocalOperations: 1}), at); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE research_method_actions SET state='applied',receipt=$2,recorded_at=$3 WHERE message_id=$1 AND state='received'`, a.MessageID, marshalJSON(out), at)
	return e
}
func (s *Store) ExecuteResearchMethodTextUndo(ctx context.Context, p Principal, project string, plan ResearchMethodTextUndoPlanV1, leases []domain.EditLeaseProof) (ResearchMethodUndoReceiptV1, error) {
	out, e := s.ReserveResearchMethodTextUndo(ctx, p, project, plan)
	if e != nil || out.State != "received" {
		return out, e
	}
	c := plan.Command
	c.EditLeases = leases
	if _, e = s.execute(ctx, p, c, &researchTextUndoBridge{plan: plan}); e != nil {
		var de *domain.Error
		if errors.As(e, &de) && !de.Retryable && researchUndoPermanentCode(de.Code) {
			return s.rejectResearchMethodUndo(ctx, p, project, plan, de)
		}
		return out, e
	}
	a := plan.Request.Action
	return s.ResearchMethodUndoReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}
func (s *Store) rejectResearchMethodUndo(ctx context.Context, p Principal, project string, plan ResearchMethodTextUndoPlanV1, cause *domain.Error) (ResearchMethodUndoReceiptV1, error) {
	var out ResearchMethodUndoReceiptV1
	a := plan.Request.Action
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchMethodParentLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = researchMethodProjectLock(ctx, tx, p, project, a.BranchID); e != nil {
		return out, e
	}
	if e = researchMethodParentScope(ctx, tx, p, project, a.BranchID, a.InvocationID, true); e != nil {
		return out, e
	}
	out, e = scanResearchUndoReceipt(tx.QueryRow(ctx, `SELECT `+researchTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	canonical, hash := researchUndoCanonical(p, project, plan)
	if out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, domain.E("idempotency_conflict", "原撤销请求不能替换")
	}
	if out.State != "received" {
		return out, nil
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, domain.E("research_record_unverifiable", "撤销已有实际写入，不可改为拒绝")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT revision,records_revision+1,date_trunc('microseconds',now()) FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&out.Revision, &out.RecordsRevision, &at); e != nil {
		return out, e
	}
	at = at.UTC()
	out.RecordedAt = &at
	out.State = "rejected"
	out.Code = cause.Code
	out.Message = cause.Message
	if _, e = tx.Exec(ctx, `UPDATE research_method_actions SET state='rejected',receipt=$2,recorded_at=$3 WHERE message_id=$1`, a.MessageID, marshalJSON(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=$2 WHERE invocation_id=$1`, a.InvocationID, out.RecordsRevision); e != nil {
		return out, e
	}
	out, e = scanResearchUndoReceipt(tx.QueryRow(ctx, `SELECT `+researchTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
