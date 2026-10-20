package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ResearchMethodRefreshReceiptV1 struct {
	SchemaVersion    int                          `json:"schemaVersion"`
	Kind             string                       `json:"kind"`
	Scope            domain.ResearchMethodScopeV1 `json:"scope"`
	InvocationID     string                       `json:"invocationId"`
	MessageID        string                       `json:"messageId"`
	State            string                       `json:"state"`
	Plan             *ResearchMethodRefreshPlanV1 `json:"plan,omitempty"`
	CanonicalRequest string                       `json:"canonicalRequest"`
	RequestHash      string                       `json:"requestHash"`
	Revision         int64                        `json:"revision"`
	RecordsRevision  int64                        `json:"recordsRevision"`
	AfterDigest      string                       `json:"afterDigest"`
	Code             string                       `json:"code"`
	Message          string                       `json:"message"`
	RecordedAt       *time.Time                   `json:"recordedAt,omitempty"`
}

func researchRefreshCanonical(p Principal, project string, plan ResearchMethodRefreshPlanV1) (string, string) {
	raw := marshalJSON(struct {
		Scope domain.ResearchMethodScopeV1 `json:"scope"`
		Plan  ResearchMethodRefreshPlanV1  `json:"plan"`
	}{domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: plan.Request.Action.BranchID, ActorID: p.UserID}, plan})
	return string(raw), Hash(string(raw))
}
func scanResearchRefreshReceipt(row interface{ Scan(...any) error }) (ResearchMethodRefreshReceiptV1, error) {
	var out ResearchMethodRefreshReceiptV1
	var id, invocation, actor, kind, canonical, hash, state, operation string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &invocation, &actor, &kind, &canonical, &hash, &state, &operation, &raw, &at); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "research-method-refresh-receipt" || out.InvocationID != invocation || out.MessageID != id || out.Scope.ActorID != actor || out.State != state || out.Plan == nil || out.Plan.Request.Kind != kind || out.Plan.Request.Action.InvocationID != invocation || out.Plan.Request.Action.MessageID != id || out.Plan.Request.Action.BranchID != out.Scope.BranchID || !researchRefreshPlanDigestValid(*out.Plan) || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.RecordsRevision < 2 || operation != domain.ResearchMethodDerivedID(id, "operation", kind) {
		return ResearchMethodRefreshReceiptV1{}, domain.E("research_record_unverifiable", "原人工操作的完整回执与身份不能核对")
	}
	p := Principal{WorkspaceID: out.Scope.WorkspaceID, UserID: out.Scope.ActorID}
	c, h := researchRefreshCanonical(p, out.Scope.ProjectID, *out.Plan)
	if c != canonical || h != hash {
		return ResearchMethodRefreshReceiptV1{}, domain.E("research_record_unverifiable", "原人工操作内容与请求校验不一致")
	}
	if state == "applied" {
		if out.Code != "RESEARCH_REFRESH_APPLIED" || out.Revision != out.Plan.Request.Action.ExpectedRevision+1 || out.AfterDigest != out.Plan.AfterDigest {
			return ResearchMethodRefreshReceiptV1{}, domain.E("research_record_unverifiable", "原人工操作结果证明不完整")
		}
	} else if state != "rejected" || out.AfterDigest != "" || !researchEditDurable(domain.E(out.Code, out.Message)) {
		return ResearchMethodRefreshReceiptV1{}, domain.E("research_record_unverifiable", "原人工拒绝记录无效")
	}
	return out, nil
}

const researchRefreshReceiptColumns = `message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt,recorded_at`

func (s *Store) ResearchMethodRefreshReceipt(ctx context.Context, p Principal, project, branch, id, message string) (ResearchMethodRefreshReceiptV1, error) {
	out := ResearchMethodRefreshReceiptV1{SchemaVersion: 1, Kind: "research-method-refresh-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, InvocationID: id, MessageID: message, State: "not_found", Code: "RESEARCH_RECORD_UNAVAILABLE", Message: "未读到原操作；不能据此认定没有发生，请保留原请求核对"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, domain.E("research_action_invalid", "原操作身份无效")
	}
	if e := researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return out, e
	}
	v, e := scanResearchRefreshReceipt(s.Pool.QueryRow(ctx, `SELECT `+researchRefreshReceiptColumns+` FROM research_method_actions WHERE message_id=$1 AND command_id IS NULL AND kind IN('sources.rebase','text.import')`, message))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return ResearchMethodRefreshReceiptV1{}, e
	}
	if e == nil {
		if v.Scope != out.Scope || v.InvocationID != id {
			return ResearchMethodRefreshReceiptV1{}, domain.E("not_found", "原操作不属于当前制作")
		}
		out = v
	}
	if e = researchMethodParentScope(ctx, s.Pool, p, project, branch, id, false); e != nil {
		return ResearchMethodRefreshReceiptV1{}, e
	}
	return out, nil
}
func (s *Store) CommitResearchMethodRefresh(ctx context.Context, p Principal, project string, plan ResearchMethodRefreshPlanV1) (ResearchMethodRefreshReceiptV1, error) {
	var out ResearchMethodRefreshReceiptV1
	if !researchRefreshPlanDigestValid(plan) {
		return out, domain.E("research_action_invalid", "请提交已核对的完整原预览")
	}
	a := plan.Request.Action
	canonical, hash := researchRefreshCanonical(p, project, plan)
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
	old, e := scanResearchRefreshReceipt(tx.QueryRow(ctx, `SELECT `+researchRefreshReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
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
	if issue == nil {
		compiled, ce := compileResearchMethodRefresh(ctx, tx, p, project, r, plan.Request)
		issue = ce
		if issue == nil && !researchRefreshMatches(compiled, plan) {
			issue = domain.E("research_action_changed", "原预览与当前实际资料、稿件或失效范围不同")
		}
	}
	state, code, message := "applied", "RESEARCH_REFRESH_APPLIED", "明确的资料或稿件更新已保存；原文未改写，受影响的审核需重新完成"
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
	out = ResearchMethodRefreshReceiptV1{SchemaVersion: 1, Kind: "research-method-refresh-receipt", Scope: domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}, InvocationID: a.InvocationID, MessageID: a.MessageID, State: state, Plan: &plan, CanonicalRequest: canonical, RequestHash: hash, Revision: revision, RecordsRevision: records, Code: code, Message: message, RecordedAt: &at}
	if state == "applied" {
		out.Revision++
		out.AfterDigest = plan.AfterDigest
	}
	operation := domain.ResearchMethodDerivedID(a.MessageID, "operation", plan.Request.Kind)
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, a.MessageID, a.InvocationID, p.UserID, plan.Request.Kind, canonical, hash, state, operation, marshalJSON(out), at); e != nil {
		return ResearchMethodRefreshReceiptV1{}, e
	}
	if state == "applied" {
		if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET revision=$2,records_revision=$3,working_state=$4,working_digest=$5,used_budget=$6,stage=$7,state='waiting_input',reason='',updated_at=$8,current_plan=$9,source_preview=$10 WHERE invocation_id=$1`, a.InvocationID, out.Revision, records, marshalJSON(plan.After), plan.AfterDigest, marshalJSON(next), plan.Stage, at, marshalJSON(plan.AfterPlan), marshalJSON(plan.AfterSources)); e != nil {
			return ResearchMethodRefreshReceiptV1{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO research_method_revisions(invocation_id,revision,action_id,current_plan,source_preview,working_state,working_digest,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.InvocationID, out.Revision, a.MessageID, marshalJSON(plan.AfterPlan), marshalJSON(plan.AfterSources), marshalJSON(plan.After), plan.AfterDigest, at); e != nil {
			return ResearchMethodRefreshReceiptV1{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO research_method_budget_allocations(operation_id,invocation_id,action_id,allocation,recorded_at) VALUES($1,$2,$3,$4,$5)`, operation, a.InvocationID, a.MessageID, marshalJSON(domain.ResearchMethodBudgetUsageV1{LocalOperations: 1}), at); e != nil {
			return ResearchMethodRefreshReceiptV1{}, e
		}
	} else {
		if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=$2 WHERE invocation_id=$1`, a.InvocationID, records); e != nil {
			return ResearchMethodRefreshReceiptV1{}, e
		}
	}
	// Read the persisted JSON through the same strict scanner as GET/replay. This
	// makes the returned representation independent of PostgreSQL/time.Local.
	out, e = scanResearchRefreshReceipt(tx.QueryRow(ctx, `SELECT `+researchRefreshReceiptColumns+` FROM research_method_actions WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return ResearchMethodRefreshReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return ResearchMethodRefreshReceiptV1{}, e
	}
	return out, nil
}
