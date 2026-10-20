package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ResearchMethodEditReceiptV1 struct {
	SchemaVersion    int                              `json:"schemaVersion"`
	Kind             string                           `json:"kind"`
	Scope            domain.ResearchMethodScopeV1     `json:"scope"`
	InvocationID     string                           `json:"invocationId"`
	MessageID        string                           `json:"messageId"`
	State            string                           `json:"state"`
	Plan             *domain.ResearchMethodEditPlanV1 `json:"plan,omitempty"`
	CanonicalRequest string                           `json:"canonicalRequest"`
	RequestHash      string                           `json:"requestHash"`
	Revision         int64                            `json:"revision"`
	RecordsRevision  int64                            `json:"recordsRevision"`
	AfterDigest      string                           `json:"afterDigest"`
	Code             string                           `json:"code"`
	Message          string                           `json:"message"`
	RecordedAt       *time.Time                       `json:"recordedAt,omitempty"`
}

func researchEditCanonical(p Principal, project string, plan domain.ResearchMethodEditPlanV1) (string, string) {
	raw := marshalJSON(struct {
		Scope domain.ResearchMethodScopeV1    `json:"scope"`
		Plan  domain.ResearchMethodEditPlanV1 `json:"plan"`
	}{domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: plan.Request.Action.BranchID, ActorID: p.UserID}, plan})
	return string(raw), Hash(string(raw))
}
func researchEditPlanDigestValid(plan domain.ResearchMethodEditPlanV1) bool {
	cp := plan
	cp.Digest = ""
	return plan.SchemaVersion == 1 && plan.LocalOperations == 1 && plan.AfterDigest == domain.ResearchMethodWorkingStateDigestV1(plan.After) && domain.ValidSHA256(plan.BeforeDigest) && plan.Digest == Hash(string(marshalJSON(cp))) && plan.Request.Validate() == nil
}
func researchEditDurable(e error) bool {
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	return strings.HasPrefix(de.Code, "research_") && !strings.HasSuffix(de.Code, "unverifiable") && de.Code != "research_source_unverified"
}
func scanResearchEditReceipt(row interface{ Scan(...any) error }) (ResearchMethodEditReceiptV1, error) {
	var out ResearchMethodEditReceiptV1
	var id, invocation, actor, kind, canonical, hash, state, operation string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &invocation, &actor, &kind, &canonical, &hash, &state, &operation, &raw, &at); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "research-method-edit-receipt" || out.InvocationID != invocation || out.MessageID != id || out.Scope.ActorID != actor || out.State != state || out.Plan == nil || out.Plan.Request.Kind != kind || out.Plan.Request.Action.InvocationID != invocation || out.Plan.Request.Action.MessageID != id || out.Plan.Request.Action.BranchID != out.Scope.BranchID || !researchEditPlanDigestValid(*out.Plan) || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.RecordsRevision < 2 || operation != domain.ResearchMethodDerivedID(id, "operation", kind) {
		return ResearchMethodEditReceiptV1{}, domain.E("research_record_unverifiable", "原人工操作的完整回执与身份不能核对")
	}
	p := Principal{WorkspaceID: out.Scope.WorkspaceID, UserID: out.Scope.ActorID}
	c, h := researchEditCanonical(p, out.Scope.ProjectID, *out.Plan)
	if c != canonical || h != hash {
		return ResearchMethodEditReceiptV1{}, domain.E("research_record_unverifiable", "原人工操作内容与请求校验不一致")
	}
	if state == "applied" {
		if out.Code != "RESEARCH_EDIT_APPLIED" || out.Revision != out.Plan.Request.Action.ExpectedRevision+1 || out.AfterDigest != out.Plan.AfterDigest {
			return ResearchMethodEditReceiptV1{}, domain.E("research_record_unverifiable", "原人工操作结果证明不完整")
		}
	} else if state != "rejected" || out.AfterDigest != "" || !researchEditDurable(domain.E(out.Code, out.Message)) {
		return ResearchMethodEditReceiptV1{}, domain.E("research_record_unverifiable", "原人工拒绝记录无效")
	}
	return out, nil
}

const researchEditReceiptColumns = `message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt,recorded_at`

func (s *Store) PreviewResearchMethodEdit(ctx context.Context, p Principal, project string, in domain.ResearchMethodEditRequestV1) (domain.ResearchMethodEditPlanV1, error) {
	var out domain.ResearchMethodEditPlanV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	r, e := researchMethodReadyTx(ctx, tx, p, project, in.Action)
	if e != nil {
		return out, e
	}
	if _, e = domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0); e != nil {
		return out, e
	}
	if in.Kind == "draft.review" || in.Kind == "translation.review" {
		if e = researchActualDraftTx(ctx, tx, p, project, in.Action.BranchID, r.Working); e != nil {
			return out, e
		}
	}
	if in.Kind == "translation.review" {
		if e = researchActualTranslationTx(ctx, tx, p, project, in.Action.BranchID, r.Working, in.Translation.Kind); e != nil {
			return out, e
		}
	}
	out, e = domain.CompileResearchMethodEditV1(p.UserID, r.CurrentPlan, r.Working, in)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = researchMethodParentScope(ctx, s.Pool, p, project, in.Action.BranchID, in.Action.InvocationID, true); e != nil {
		return domain.ResearchMethodEditPlanV1{}, e
	}
	return out, nil
}
func (s *Store) ResearchMethodEditReceipt(ctx context.Context, p Principal, project, branch, id, message string) (ResearchMethodEditReceiptV1, error) {
	out := ResearchMethodEditReceiptV1{SchemaVersion: 1, Kind: "research-method-edit-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, InvocationID: id, MessageID: message, State: "not_found", Code: "RESEARCH_RECORD_UNAVAILABLE", Message: "未读到原操作；不能据此认定没有发生，请保留原请求核对"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, domain.E("research_action_invalid", "原操作身份无效")
	}
	if e := researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return out, e
	}
	v, e := scanResearchEditReceipt(s.Pool.QueryRow(ctx, `SELECT `+researchEditReceiptColumns+` FROM research_method_actions WHERE message_id=$1 AND command_id IS NULL`, message))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return ResearchMethodEditReceiptV1{}, e
	}
	if e == nil {
		if v.Scope != out.Scope || v.InvocationID != id {
			return ResearchMethodEditReceiptV1{}, domain.E("not_found", "原操作不属于当前制作")
		}
		out = v
	}
	if e = researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return ResearchMethodEditReceiptV1{}, e
	}
	return out, nil
}
func (s *Store) CommitResearchMethodEdit(ctx context.Context, p Principal, project string, plan domain.ResearchMethodEditPlanV1) (ResearchMethodEditReceiptV1, error) {
	var out ResearchMethodEditReceiptV1
	if !researchEditPlanDigestValid(plan) {
		return out, domain.E("research_action_invalid", "请提交已核对的完整原预览")
	}
	a := plan.Request.Action
	canonical, hash := researchEditCanonical(p, project, plan)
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
	var oldKind string
	e = tx.QueryRow(ctx, `SELECT kind FROM research_method_actions WHERE message_id=$1`, a.MessageID).Scan(&oldKind)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil && oldKind != plan.Request.Kind {
		return out, domain.E("idempotency_conflict", "原操作身份属于其他动作")
	}
	old, e := scanResearchEditReceipt(tx.QueryRow(ctx, `SELECT `+researchEditReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原操作身份不能换成其他内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	r, issue := researchMethodReadyTx(ctx, tx, p, project, a)
	var next domain.ResearchMethodBudgetUsageV1
	if issue == nil {
		next, issue = domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0)
	}
	if issue == nil && (plan.Request.Kind == "draft.review" || plan.Request.Kind == "translation.review") {
		issue = researchActualDraftTx(ctx, tx, p, project, a.BranchID, r.Working)
	}
	if issue == nil && plan.Request.Kind == "translation.review" {
		issue = researchActualTranslationTx(ctx, tx, p, project, a.BranchID, r.Working, plan.Request.Translation.Kind)
	}
	if issue == nil {
		compiled, ce := domain.CompileResearchMethodEditV1(p.UserID, r.CurrentPlan, r.Working, plan.Request)
		issue = ce
		if issue == nil && !reflect.DeepEqual(compiled, plan) {
			issue = domain.E("research_action_changed", "原预览与当前资料、文字或人工理由不一致")
		}
	}
	state, code, message := "applied", "RESEARCH_EDIT_APPLIED", "原人工核对已保存；未调用模型，也未改写已保存正文"
	if issue != nil {
		if !researchEditDurable(issue) {
			return out, issue
		}
		var de *domain.Error
		errors.As(issue, &de)
		state, code, message = "rejected", de.Code, de.Message
	}
	var at time.Time
	var revision, records int64
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now()),revision,records_revision FROM research_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&at, &revision, &records); e != nil {
		return out, e
	}
	at = at.UTC()
	records++
	out = ResearchMethodEditReceiptV1{SchemaVersion: 1, Kind: "research-method-edit-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}, InvocationID: a.InvocationID, MessageID: a.MessageID, State: state, Plan: &plan, CanonicalRequest: canonical, RequestHash: hash, Revision: revision, RecordsRevision: records, Code: code, Message: message, RecordedAt: &at}
	if state == "applied" {
		out.Revision++
		out.AfterDigest = plan.AfterDigest
	}
	operation := domain.ResearchMethodDerivedID(a.MessageID, "operation", plan.Request.Kind)
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, a.MessageID, a.InvocationID, p.UserID, plan.Request.Kind, canonical, hash, state, operation, marshalJSON(out), at); e != nil {
		return ResearchMethodEditReceiptV1{}, e
	}
	if state == "applied" {
		if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET revision=$2,records_revision=$3,working_state=$4,working_digest=$5,used_budget=$6,stage=$7,state='waiting_input',reason='',updated_at=$8 WHERE invocation_id=$1`, a.InvocationID, out.Revision, records, marshalJSON(plan.After), plan.AfterDigest, marshalJSON(next), plan.Stage, at); e != nil {
			return ResearchMethodEditReceiptV1{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO research_method_revisions(invocation_id,revision,action_id,current_plan,source_preview,working_state,working_digest,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.InvocationID, out.Revision, a.MessageID, marshalJSON(r.CurrentPlan), marshalJSON(r.Sources), marshalJSON(plan.After), plan.AfterDigest, at); e != nil {
			return ResearchMethodEditReceiptV1{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO research_method_budget_allocations(operation_id,invocation_id,action_id,allocation,recorded_at) VALUES($1,$2,$3,$4,$5)`, operation, a.InvocationID, a.MessageID, marshalJSON(domain.ResearchMethodBudgetUsageV1{LocalOperations: 1}), at); e != nil {
			return ResearchMethodEditReceiptV1{}, e
		}
	} else {
		if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=$2 WHERE invocation_id=$1`, a.InvocationID, records); e != nil {
			return ResearchMethodEditReceiptV1{}, e
		}
	}
	// Read the persisted JSON through the same strict scanner as GET/replay. This
	// makes the returned representation independent of PostgreSQL/time.Local.
	out, e = scanResearchEditReceipt(tx.QueryRow(ctx, `SELECT `+researchEditReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return ResearchMethodEditReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return ResearchMethodEditReceiptV1{}, e
	}
	return out, nil
}
