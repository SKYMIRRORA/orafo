package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"time"
)

const researchModelReceiptColumns = `a.message_id,a.invocation_id,a.actor_id,a.kind,a.canonical_request,a.request_hash,a.state,a.operation_id,a.receipt,a.recorded_at,p.workspace_id,p.project_id,p.branch_id`

func scanResearchModelReceipt(row rowScanner) (ResearchMethodModelReceiptV1, error) {
	var v ResearchMethodModelReceiptV1
	var msg, id, actor, kind, canonical, hash, state, op, ws, project, branch string
	var raw []byte
	var at time.Time
	if e := row.Scan(&msg, &id, &actor, &kind, &canonical, &hash, &state, &op, &raw, &at, &ws, &project, &branch); e != nil {
		return v, e
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	scope := SkillInvocationScopeV1{WorkspaceID: ws, ProjectID: project, BranchID: branch, ActorID: actor}
	if kind != "model.create" || v.SchemaVersion != 1 || v.Kind != "research-model-receipt" || v.State != state || v.Scope != scope || v.InvocationID != id || v.MessageID != msg || v.Request == nil || v.Request.Request.Action.InvocationID != id || v.Request.Request.Action.MessageID != msg || v.Request.Request.Action.BranchID != branch || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.CanonicalRequest != canonical || v.RequestHash != hash || op != domain.ResearchMethodDerivedID(msg, "operation", "model") {
		return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原模型请求回执身份无法核对")
	}
	if e := v.Request.Request.Validate(); e != nil {
		return v, e
	}
	c, h := invocationCanonical(invocationScope(scope), *v.Request)
	if c != canonical || h != hash {
		return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原模型完整请求无法核对")
	}
	if state == "applied" {
		p := v.Preview
		if p == nil || p.Scope != scope || !reflect.DeepEqual(p.Request, v.Request.Request) || p.Digest != v.Request.ExpectedPreviewDigest || p.RunID != domain.ResearchMethodDerivedID(msg, "run", "model") || p.OperationID != op || p.ItemID != domain.ResearchMethodDerivedID(id, "item", researchModelKey(p.Request)) || p.Generation < 1 {
			return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原模型受理预览不完整")
		}
		copy := *p
		copy.Digest = ""
		if textRevisionHash(copy) != p.Digest {
			return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原模型预览摘要不同")
		}
		render, e := compileResearchMethodSelectionPrompt(p.Selection)
		if e != nil || !reflect.DeepEqual(render, p.Render) {
			return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原模型完整材料与渲染不同")
		}
	} else if state != "rejected" || v.Preview != nil || !researchModelDurable(v.Code) {
		return v, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原模型拒绝回执不完整")
	}
	return v, nil
}
func researchModelDurable(code string) bool {
	switch code {
	case "RESEARCH_ACTION_CHANGED", "RESEARCH_ACTION_STOPPED", "RESEARCH_SOURCE_CHANGED", "RESEARCH_MODEL_CHANGED", "RESEARCH_BUDGET_EXHAUSTED", "RESEARCH_METHOD_BUDGET_EXCEEDED", "RESEARCH_MODEL_UNPLANNED", "RESEARCH_METHOD_CONFIGURATION_CHANGED", "RESEARCH_METHOD_LOCK_CHANGED", "RESEARCH_HUMAN_REVIEW_REQUIRED", "RESEARCH_SOURCE_MISMATCH", "RESEARCH_SOURCE_INVALID", "RESEARCH_DRAFT_CHANGED":
		return true
	}
	return false
}
func (r *Repository) ResearchMethodModelReceipt(ctx context.Context, scope Scope, id, message string) (ResearchMethodModelReceiptV1, error) {
	out := ResearchMethodModelReceiptV1{SchemaVersion: 1, Kind: "research-model-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message, Code: "RESEARCH_RECORD_UNAVAILABLE", Message: "未读到原模型受理记录；请保留原请求，只查询这个身份"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, invocationError("RESEARCH_MODEL_INVALID", "原操作身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = data.ResearchMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, id, false); e != nil {
		return out, runtimeDomainError(e)
	}
	v, e := scanResearchModelReceipt(tx.QueryRow(ctx, `SELECT `+researchModelReceiptColumns+` FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.message_id=$1 AND a.kind='model.create'`, message))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if v.Scope != invocationIdentity(scope) || v.InvocationID != id {
			return out, pgx.ErrNoRows
		}
		out = v
		if e = verifyResearchModelReceiptTx(ctx, tx, out); e != nil {
			return out, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return ResearchMethodModelReceiptV1{}, e
	}
	return out, nil
}
func verifyResearchModelReceiptTx(ctx context.Context, tx pgx.Tx, v ResearchMethodModelReceiptV1) error {
	var state string
	var id string
	if e := tx.QueryRow(ctx, `SELECT state,run_id FROM research_method_model_admissions WHERE message_id=$1 AND invocation_id=$2`, v.MessageID, v.InvocationID).Scan(&state, &id); e != nil {
		return e
	}
	if state != v.State || id != domain.ResearchMethodDerivedID(v.MessageID, "run", "model") {
		return invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原 Run 身份占用记录不同")
	}
	if v.State == "applied" {
		var matches bool
		p := v.Preview
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_generations g JOIN runtime_runs r ON r.id=g.run_id WHERE g.invocation_id=$1 AND g.action_id=$2 AND g.operation_id=$3 AND g.item_id=$4 AND g.generation=$5 AND g.run_id=$6 AND g.frozen=$7::jsonb AND r.data->'researchMethodModel'=$7::jsonb)`, v.InvocationID, v.MessageID, p.OperationID, p.ItemID, p.Generation, p.RunID, marshal(p.Selection)).Scan(&matches); e != nil {
			return e
		}
		if !matches {
			return invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原模型与真实 Run 固定输入不同")
		}
	}
	return nil
}
func (s *Service) CreateResearchMethodModel(ctx context.Context, scope Scope, in CreateResearchMethodModelV1) (ResearchMethodModelReceiptV1, error) {
	var out ResearchMethodModelReceiptV1
	if e := in.Request.Validate(); e != nil {
		return out, runtimeDomainError(e)
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) || in.Request.Action.BranchID != scope.BranchID {
		return out, invocationError("RESEARCH_MODEL_INVALID", "需要核对原完整模型材料预览")
	}
	a := in.Request.Action
	canonical, hash := invocationCanonical(scope, in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchAdmissionLock(ctx, tx, scope, a.InvocationID); e != nil {
		return out, e
	}
	if _, e = data.ResearchMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, a.InvocationID, true); e != nil {
		return out, runtimeDomainError(e)
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "research-message:"+a.MessageID); e != nil {
		return out, e
	}
	var kind string
	e = tx.QueryRow(ctx, `SELECT kind FROM research_method_actions WHERE message_id=$1`, a.MessageID).Scan(&kind)
	if e == nil {
		if kind != "model.create" {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原操作身份已有另一完整动作")
		}
		v, e := scanResearchModelReceipt(tx.QueryRow(ctx, `SELECT `+researchModelReceiptColumns+` FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.message_id=$1`, a.MessageID))
		if e != nil {
			return out, e
		}
		if v.Scope != invocationIdentity(scope) || v.InvocationID != a.InvocationID || v.CanonicalRequest != canonical || v.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原模型请求不能更换完整输入")
		}
		return v, verifyResearchModelReceiptTx(ctx, tx, v)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	runID := domain.ResearchMethodDerivedID(a.MessageID, "run", "model")
	if e = rejectTextRunIDReuse(ctx, tx, runID); e != nil {
		return out, e
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1)`, runID).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, invocationError("IDEMPOTENCY_CONFLICT", "原模型 Run 身份已被占用")
	}
	run, preview, cause := s.prepareResearchMethodModelTx(ctx, tx, scope, in.Request)
	if cause == nil && preview.Digest != in.ExpectedPreviewDigest {
		cause = invocationError("RESEARCH_MODEL_CHANGED", "原模型完整预览已变化，未派发")
	}
	state, code, message := "applied", "RESEARCH_MODEL_ACCEPTED", "原模型请求已进入既有制作工作流；候选仍待作者核对"
	if cause != nil {
		var re *RuntimeError
		if !errors.As(runtimeDomainError(cause), &re) || !researchModelDurable(re.Code) {
			return out, cause
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	op := domain.ResearchMethodDerivedID(a.MessageID, "operation", "model")
	out = ResearchMethodModelReceiptV1{SchemaVersion: 1, Kind: "research-model-receipt", State: state, Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "applied" {
		out.Preview = &preview
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_actions(message_id,invocation_id,actor_id,kind,canonical_request,request_hash,state,operation_id,receipt,recorded_at)VALUES($1,$2,$3,'model.create',$4,$5,$6,$7,$8,$9)`, a.MessageID, a.InvocationID, scope.ActorID, canonical, hash, state, op, marshal(out), at); e != nil {
		return out, e
	}
	if state == "applied" {
		if e = insertProductionRun(ctx, tx, run); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO research_method_generations(item_id,generation,invocation_id,action_id,operation_id,run_id,task_key,frozen,source_digest)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, preview.ItemID, preview.Generation, a.InvocationID, a.MessageID, op, run.ID, preview.Selection.TaskKey, marshal(preview.Selection), a.SourcesDigest); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO research_method_budget_allocations(operation_id,invocation_id,action_id,allocation)VALUES($1,$2,$3,$4)`, op, a.InvocationID, a.MessageID, marshal(preview.Allocation)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET used_budget=jsonb_build_object('providerOperations',(used_budget->>'providerOperations')::int+$2,'reservedOutputTokens',(used_budget->>'reservedOutputTokens')::int+$3,'localOperations',(used_budget->>'localOperations')::int,'redo',(used_budget->>'redo')::int+$4),state='queued',reason='',updated_at=now() WHERE invocation_id=$1`, a.InvocationID, preview.Allocation.ProviderOperations, preview.Allocation.ReservedOutputTokens, preview.Allocation.Redo); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_model_admissions(run_id,message_id,invocation_id,state)VALUES($1,$2,$3,$4)`, runID, a.MessageID, a.InvocationID, state); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET records_revision=records_revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return out, e
	}
	out, e = scanResearchModelReceipt(tx.QueryRow(ctx, `SELECT `+researchModelReceiptColumns+` FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
