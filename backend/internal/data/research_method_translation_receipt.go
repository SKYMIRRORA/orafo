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

type ResearchMethodTranslationTextReceiptV1 struct {
	SchemaVersion    int                                  `json:"schemaVersion"`
	Kind             string                               `json:"kind"`
	Scope            domain.ResearchMethodScopeV1         `json:"scope"`
	InvocationID     string                               `json:"invocationId"`
	MessageID        string                               `json:"messageId"`
	State            string                               `json:"state"`
	Plan             *ResearchMethodTranslationTextPlanV1 `json:"plan,omitempty"`
	CanonicalRequest string                               `json:"canonicalRequest"`
	RequestHash      string                               `json:"requestHash"`
	Revision         int64                                `json:"revision"`
	RecordsRevision  int64                                `json:"recordsRevision"`
	Result           *domain.Result                       `json:"result,omitempty"`
	AfterDigest      string                               `json:"afterDigest"`
	Code             string                               `json:"code"`
	Message          string                               `json:"message"`
	RecordedAt       *time.Time                           `json:"recordedAt,omitempty"`
}

func researchTranslationTextPlanValid(plan ResearchMethodTranslationTextPlanV1) bool {
	cp := plan
	cp.Digest = ""
	sp := plan.Translation
	sp.Digest = ""
	a := plan.Translation.Request.Action
	return plan.SchemaVersion == 1 && plan.Kind == "research-method-translation-text-plan" && plan.Translation.Request.Validate() == nil && plan.Translation.Digest == Hash(string(marshalJSON(sp))) && plan.Digest == Hash(string(marshalJSON(cp))) && plan.Translation.AfterDigest == domain.ResearchMethodTranslationDigestV1(plan.Translation.After) && plan.Command.CommandID == domain.ResearchMethodDerivedID(a.MessageID, "command", "translation.save") && plan.Command.CorrelationID == a.MessageID && plan.Command.BranchID == a.BranchID && plan.Command.Validate() == nil && len(plan.Command.EditLeases) == 0 && plan.Translation.After.Text.Validate() == nil
}
func researchTranslationTextCanonical(p Principal, project string, plan ResearchMethodTranslationTextPlanV1) (string, string) {
	b := marshalJSON(struct {
		Scope domain.ResearchMethodScopeV1        `json:"scope"`
		Plan  ResearchMethodTranslationTextPlanV1 `json:"plan"`
	}{domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: plan.Translation.Request.Action.BranchID, ActorID: p.UserID}, plan})
	return string(b), Hash(string(b))
}
func scanResearchTranslationTextReceipt(row interface{ Scan(...any) error }) (ResearchMethodTranslationTextReceiptV1, error) {
	var v ResearchMethodTranslationTextReceiptV1
	var message, id, actor, kind, canonical, hash, state, operation, command string
	var raw []byte
	var at time.Time
	if e := row.Scan(&message, &id, &actor, &kind, &canonical, &hash, &state, &operation, &command, &raw, &at); e != nil {
		return v, e
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	if v.SchemaVersion != 1 || v.Kind != "research-method-translation-text-receipt" || v.InvocationID != id || v.MessageID != message || v.Scope.ActorID != actor || kind != "translation.save" || v.State != state || v.Plan == nil || !researchTranslationTextPlanValid(*v.Plan) || v.Plan.Command.CommandID != command || v.Plan.Command.WorkspaceID != v.Scope.WorkspaceID || v.Plan.Command.ProjectID != v.Scope.ProjectID || v.Plan.Command.BranchID != v.Scope.BranchID || v.Plan.Command.Actor.ID != v.Scope.ActorID || v.Plan.Translation.Request.Action.InvocationID != id || v.Plan.Translation.Request.Action.MessageID != message || v.CanonicalRequest != canonical || v.RequestHash != hash || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || operation != domain.ResearchMethodDerivedID(message, "operation", "translation.save") {
		return ResearchMethodTranslationTextReceiptV1{}, domain.E("research_record_unverifiable", "原转译稿操作范围或完整收据无法核对")
	}
	c, h := researchTranslationTextCanonical(Principal{WorkspaceID: v.Scope.WorkspaceID, UserID: v.Scope.ActorID}, v.Scope.ProjectID, *v.Plan)
	if c != canonical || h != hash {
		return ResearchMethodTranslationTextReceiptV1{}, domain.E("research_record_unverifiable", "原转译稿请求校验不一致")
	}
	switch state {
	case "received":
		if v.Result != nil || v.AfterDigest != "" || v.Code != "RESEARCH_TRANSLATION_TEXT_RECEIVED" {
			return ResearchMethodTranslationTextReceiptV1{}, domain.E("research_record_unverifiable", "待继续的原转译稿记录不一致")
		}
	case "applied":
		if v.Result == nil || v.Result.CommandID != command || v.Result.BranchID != v.Scope.BranchID || v.Result.EventID < 1 || v.Revision != v.Plan.Translation.Request.Action.ExpectedRevision+1 || v.AfterDigest != v.Plan.Translation.AfterDigest || v.Code != "RESEARCH_TRANSLATION_TEXT_APPLIED" {
			return ResearchMethodTranslationTextReceiptV1{}, domain.E("research_record_unverifiable", "原转译稿写入结果证明不完整")
		}
	case "rejected":
		if v.Result != nil || v.AfterDigest != "" || !researchTranslationTextPermanentCode(v.Code) {
			return ResearchMethodTranslationTextReceiptV1{}, domain.E("research_record_unverifiable", "原拒绝记录声称发生了正文写入")
		}
	default:
		return ResearchMethodTranslationTextReceiptV1{}, domain.E("research_record_unverifiable", "原转译稿收据状态无效")
	}
	return v, nil
}

const researchTranslationTextReceiptColumns = `message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,command_id::text,receipt,recorded_at`

func verifyResearchTranslationTextCommand(ctx context.Context, q querier, v ResearchMethodTranslationTextReceiptV1) error {
	if v.State != "applied" {
		return nil
	}
	var raw []byte
	var hash string
	e := q.QueryRow(ctx, `SELECT request_hash,result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, v.Plan.Command.CommandID, v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID, v.Scope.ActorID).Scan(&hash, &raw)
	if e != nil {
		return e
	}
	if hash != Hash(string(marshalJSON(v.Plan.Command))) || !sameTextRevisionJSON(raw, marshalJSON(v.Result)) {
		return domain.E("research_record_unverifiable", "实际原 Command 与正文收据不一致")
	}
	return nil
}
func (s *Store) ResearchMethodTranslationTextReceipt(ctx context.Context, p Principal, project, branch, id, message string) (ResearchMethodTranslationTextReceiptV1, error) {
	out := ResearchMethodTranslationTextReceiptV1{SchemaVersion: 1, Kind: "research-method-translation-text-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, InvocationID: id, MessageID: message, State: "not_found", Code: "RESEARCH_RECORD_UNAVAILABLE", Message: "未读到原转译稿操作；请保留原请求核对，不能因此另建新稿"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, domain.E("research_action_invalid", "原转译稿操作身份无效")
	}
	if e := researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return out, e
	}
	v, e := scanResearchTranslationTextReceipt(s.Pool.QueryRow(ctx, `SELECT `+researchTranslationTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1 AND kind='translation.save'`, message))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return ResearchMethodTranslationTextReceiptV1{}, e
	}
	if e == nil {
		if v.Scope != out.Scope || v.InvocationID != id {
			return ResearchMethodTranslationTextReceiptV1{}, domain.E("not_found", "原转译稿操作不属于当前制作")
		}
		if e = verifyResearchTranslationTextCommand(ctx, s.Pool, v); e != nil {
			return ResearchMethodTranslationTextReceiptV1{}, e
		}
		out = v
	}
	if e = researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return ResearchMethodTranslationTextReceiptV1{}, e
	}
	return out, nil
}

func (s *Store) ReserveResearchMethodTranslationText(ctx context.Context, p Principal, project string, plan ResearchMethodTranslationTextPlanV1) (ResearchMethodTranslationTextReceiptV1, error) {
	var out ResearchMethodTranslationTextReceiptV1
	if !researchTranslationTextPlanValid(plan) {
		return out, domain.E("research_action_invalid", "请先核对本次正文完整预览")
	}
	a := plan.Translation.Request.Action
	canonical, hash := researchTranslationTextCanonical(p, project, plan)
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
	var foundKind string
	e = tx.QueryRow(ctx, `SELECT kind FROM research_method_actions WHERE message_id=$1`, a.MessageID).Scan(&foundKind)
	if e == nil {
		if foundKind != "translation.save" {
			return out, domain.E("idempotency_conflict", "原操作身份属于其他动作")
		}
		old, e := scanResearchTranslationTextReceipt(tx.QueryRow(ctx, `SELECT `+researchTranslationTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
		if e != nil {
			return out, e
		}
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原转译稿操作不能换用其他内容")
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
		return out, domain.E("research_action_conflict", "原命令身份已占用，不能借用为正文操作")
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
	compiled, issue := compileResearchMethodTranslationText(ctx, tx, p, branchContext(row, br), plan.Translation.Request)
	if issue == nil && !reflect.DeepEqual(compiled, plan) {
		issue = domain.E("research_action_changed", "原转译稿完整变更与当前修订不同")
	}
	state, code, message := "received", "RESEARCH_TRANSLATION_TEXT_RECEIVED", "原转译稿操作已收到，尚未写入；请按原请求明确继续"
	if issue != nil {
		var de *domain.Error
		if !errors.As(issue, &de) || de.Retryable || !researchTranslationTextPermanentCode(de.Code) {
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
	out = ResearchMethodTranslationTextReceiptV1{SchemaVersion: 1, Kind: "research-method-translation-text-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}, InvocationID: a.InvocationID, MessageID: a.MessageID, State: state, Plan: &plan, CanonicalRequest: canonical, RequestHash: hash, Revision: revision, RecordsRevision: records, Code: code, Message: message, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,command_id,command,receipt,recorded_at) VALUES($1,$2,$3,'translation.save',$4,$5,$6,$7,$8,$9,$10,$11)`, a.MessageID, a.InvocationID, p.UserID, canonical, hash, state, domain.ResearchMethodDerivedID(a.MessageID, "operation", "translation.save"), plan.Command.CommandID, marshalJSON(plan.Command), marshalJSON(out), at); e != nil {
		return ResearchMethodTranslationTextReceiptV1{}, e
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=$2 WHERE invocation_id=$1`, a.InvocationID, records); e != nil {
		return ResearchMethodTranslationTextReceiptV1{}, e
	}
	out, e = scanResearchTranslationTextReceipt(tx.QueryRow(ctx, `SELECT `+researchTranslationTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return ResearchMethodTranslationTextReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return ResearchMethodTranslationTextReceiptV1{}, e
	}
	return out, nil
}

type researchTranslationTextCommandBridge struct {
	plan       ResearchMethodTranslationTextPlanV1
	record     ResearchMethodRecordV1
	capability *researchTextInitCapability
}

func (b *researchTranslationTextCommandBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var id, ws, project, branch, actor string
	if e := tx.QueryRow(ctx, `SELECT a.invocation_id,p.workspace_id,p.project_id,p.branch_id,p.actor_id FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.command_id=$1 AND a.kind='translation.save' AND a.message_id=$2`, c.CommandID, b.plan.Translation.Request.Action.MessageID).Scan(&id, &ws, &project, &branch, &actor); e != nil {
		return e
	}
	if id != b.plan.Translation.Request.Action.InvocationID || ws != p.WorkspaceID || project != c.ProjectID || branch != c.BranchID || actor != p.UserID {
		return domain.E("research_action_conflict", "原命令不属于当前作者的资料写作")
	}
	return researchMethodParentLock(ctx, tx, id)
}
func (b *researchTranslationTextCommandBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	a := b.plan.Translation.Request.Action
	receipt, e := scanResearchTranslationTextReceipt(tx.QueryRow(ctx, `SELECT `+researchTranslationTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	_, hash := researchTranslationTextCanonical(p, c.ProjectID, b.plan)
	semantic := c
	semantic.EditLeases = nil
	if receipt.State != "received" || receipt.RequestHash != hash || !sameTextRevisionJSON(marshalJSON(semantic), marshalJSON(b.plan.Command)) {
		return domain.E("research_action_conflict", "原保留正文命令内容或状态不同")
	}
	compiled, e := compileResearchMethodTranslationText(ctx, tx, p, project, b.plan.Translation.Request)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(compiled, b.plan) {
		return domain.E("research_action_changed", "原转译稿完整变更已变化")
	}
	b.record, e = researchMethodReadyTx(ctx, tx, p, c.ProjectID, a)
	if e != nil {
		return e
	}
	b.capability = researchTranslationInitCapability(p, c.ProjectID, b.record, b.plan.Translation, c.CommandID)
	return nil
}
func (b *researchTranslationTextCommandBridge) prepare(x *commandTx) {
	x.film = newFilmExecution("research-translation-save")
	x.film.collect = false
	if b.capability != nil {
		x.ctx = context.WithValue(x.ctx, researchTextInitKey{}, b.capability)
	}
}
func (b *researchTranslationTextCommandBridge) verifyChanges(x *commandTx) error {
	if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(x.changes)), marshalJSON(b.plan.Changes)) {
		return domain.E("research_text_unverifiable", "实际正文完整变更与已核对计划不同")
	}
	row, e := one(x.ctx, x.tx, "script_documents", b.plan.Translation.ScriptID, x.c.ProjectID, false)
	if e != nil {
		return e
	}
	doc, e := decodeScript(row)
	if e != nil {
		return e
	}
	if int64(domain.Number(row, "revision")) != b.plan.Translation.After.Text.Revision || domain.ResearchMethodDocumentSHA256V1(doc) != b.plan.Translation.After.Text.SHA256 {
		return domain.E("research_text_unverifiable", "实际保存稿字节与原计划不同")
	}
	return nil
}
func (b *researchTranslationTextCommandBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	a := b.plan.Translation.Request.Action
	r := b.record
	next, e := domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0)
	if e != nil {
		return e
	}
	r.Working = domain.ApplyResearchMethodTranslationV1(r.Working, b.plan.Translation.After)
	if e = r.Working.Validate(r.CurrentPlan); e != nil {
		return e
	}
	digest := domain.ResearchMethodWorkingStateDigestV1(r.Working)
	var at time.Time
	var records int64
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now()),records_revision+1 FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&at, &records); e != nil {
		return e
	}
	at = at.UTC()
	out, e := scanResearchTranslationTextReceipt(tx.QueryRow(ctx, `SELECT `+researchTranslationTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	out.State = "applied"
	out.Revision = r.Revision + 1
	out.RecordsRevision = records
	out.AfterDigest = b.plan.Translation.AfterDigest
	out.Result = &result
	out.Code = "RESEARCH_TRANSLATION_TEXT_APPLIED"
	out.Message = "转译稿已保存；逐段含义、不确定性与省略仍需单独核对"
	out.RecordedAt = &at
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET revision=$2,records_revision=$3,working_state=$4,working_digest=$5,used_budget=$6,stage='check-translate',updated_at=$7 WHERE invocation_id=$1`, a.InvocationID, out.Revision, records, marshalJSON(r.Working), digest, marshalJSON(next), at); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_revisions(invocation_id,revision,action_id,current_plan,source_preview,working_state,working_digest,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.InvocationID, out.Revision, a.MessageID, marshalJSON(r.CurrentPlan), marshalJSON(r.Sources), marshalJSON(r.Working), digest, at); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_budget_allocations(operation_id,invocation_id,action_id,allocation,recorded_at) VALUES($1,$2,$3,$4,$5)`, domain.ResearchMethodDerivedID(a.MessageID, "operation", "translation.save"), a.InvocationID, a.MessageID, marshalJSON(domain.ResearchMethodBudgetUsageV1{LocalOperations: 1}), at); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE research_method_actions SET state='applied',receipt=$2,recorded_at=$3 WHERE message_id=$1 AND state='received'`, a.MessageID, marshalJSON(out), at)
	return e
}
func (s *Store) ExecuteResearchMethodTranslationText(ctx context.Context, p Principal, project string, plan ResearchMethodTranslationTextPlanV1, leases []domain.EditLeaseProof) (ResearchMethodTranslationTextReceiptV1, error) {
	r, e := s.ReserveResearchMethodTranslationText(ctx, p, project, plan)
	if e != nil || r.State != "received" {
		return r, e
	}
	c := plan.Command
	c.EditLeases = leases
	if _, e = s.execute(ctx, p, c, &researchTranslationTextCommandBridge{plan: plan}); e != nil {
		var de *domain.Error
		if errors.As(e, &de) && !de.Retryable && researchTranslationTextPermanentCode(de.Code) {
			return s.rejectResearchMethodTranslationText(ctx, p, project, plan, de)
		}
		return r, e
	}
	a := plan.Translation.Request.Action
	return s.ResearchMethodTranslationTextReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}

func researchTranslationTextPermanentCode(code string) bool {
	switch code {
	case "research_translation_invalid", "research_translation_stale", "research_translation_unplanned", "research_action_changed", "research_action_conflict", "research_action_invalid", "research_action_pending", "research_action_stopped", "research_budget_exhausted", "research_draft_stale", "research_human_review_required", "research_outline_changed", "research_protected_text_changed", "research_review_stale", "research_source_changed", "research_source_mismatch", "research_text_invalid", "research_text_no_change", "research_text_scope_conflict", "research_text_too_large", "revision_conflict", "constraint_violation", "source_changed", "range_invalid", "no_change":
		return true
	}
	return false
}

// Only a definite domain refusal may settle received. Database, transport,
// unreadable proof and renewable lease failures remain queryable/continuable.
func (s *Store) rejectResearchMethodTranslationText(ctx context.Context, p Principal, project string, plan ResearchMethodTranslationTextPlanV1, cause *domain.Error) (ResearchMethodTranslationTextReceiptV1, error) {
	var out ResearchMethodTranslationTextReceiptV1
	a := plan.Translation.Request.Action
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
	out, e = scanResearchTranslationTextReceipt(tx.QueryRow(ctx, `SELECT `+researchTranslationTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	canonical, hash := researchTranslationTextCanonical(p, project, plan)
	if out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, domain.E("idempotency_conflict", "原转译稿请求不可改写")
	}
	if out.State != "received" {
		return out, nil
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, domain.E("research_record_unverifiable", "已有原命令结果，不能改记为拒绝")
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
	out, e = scanResearchTranslationTextReceipt(tx.QueryRow(ctx, `SELECT `+researchTranslationTextReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
