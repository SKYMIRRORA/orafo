package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

func (s *ProductVisualLocal) recordMethodRenderedOutputTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask, artifact ProductionArtifact) error {
	b, _, e := readProductVisualRenderBinding(ctx, tx, p.Scope, p.ID)
	if e != nil {
		return e
	}
	if b.Method == nil {
		return nil
	}
	if !artifact.ContractPassed || artifact.Disposition != "delivered" {
		return nil
	}
	if len(artifact.Refs) != 1 || !strings.HasPrefix(artifact.Refs[0], "take:") {
		return productVisualLocalError("实际PNG缺少原存储回执")
	}
	take := strings.TrimPrefix(artifact.Refs[0], "take:")
	pin := domain.ProductVisualCandidateV1{ItemID: b.Admission.Design.EntityID, Generation: t.Generation, OperationID: domain.ProductVisualDerivedID(b.Method.Request.Action.MessageID, "output", b.Admission.OutputSize), RunID: t.RunID, TakeID: take}
	var provenance []byte
	if e = tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size,a.width,a.height,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5`, take, b.Admission.Design.EntityID, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID).Scan(&pin.AssetID, &pin.SHA256, &pin.Bytes, &pin.Width, &pin.Height, &provenance); e != nil {
		return e
	}
	var proof domain.Row
	if json.Unmarshal(provenance, &proof) != nil || domain.String(proof, "operationId") != t.RunID+"-product-visual-render-v1" || domain.String(proof, "bindingDigest") != b.Digest || domain.String(proof, "profileDigest") != b.Admission.ProfileDigest || domain.String(proof, "sha256") != pin.SHA256 {
		return productVisualLocalError("实际PNG与本地渲染原件证明不一致")
	}
	inputDigest, _ := artifact.Report["inputDigest"].(string)
	if domain.String(proof, "inputDigest") != inputDigest || artifact.Report["sha256"] != pin.SHA256 {
		return productVisualLocalError("PNG实际存储与渲染报告不一致")
	}
	out := domain.ProductVisualOutputPinV1{InvocationID: b.Method.Request.Action.InvocationID, Size: b.Admission.OutputSize, SourceDigest: b.Source.Digest, PlanDigest: b.Plan.Digest, Background: b.Method.Background, Design: b.Admission.Design, RenderID: p.ID, RenderInputDigest: inputDigest, RenderProfileDigest: b.Admission.ProfileDigest, PNG: pin}
	if e = out.Validate(b.Plan); e != nil {
		return e
	}
	actor := data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}
	if e = data.VerifyProductVisualCandidateTx(ctx, tx, actor, b.Source.Scope, pin, b.Admission.Design.EntityID, t.RunID+"-product-visual-render-v1", s.Assets.VerifyProductVisualAsset); e != nil {
		return e
	}
	tag, e := tx.Exec(ctx, `UPDATE product_visual_method_renders SET output=$2 WHERE render_id=$1 AND invocation_id=$3 AND output IS NULL`, p.ID, marshal(out), out.InvocationID)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return productVisualLocalError("原渲染结果已登记，未覆盖")
	}
	// Completion changes readiness, not the authoring CAS revision. A pending
	// human action cannot be invalidated just because a sibling PNG completed.
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, out.InvocationID, "orafo-plan-"+out.InvocationID, "rendered:"+p.ID)
	return e
}
func (s *ProductVisualLocal) verifyMethodOutputTx(ctx context.Context, tx pgx.Tx, p data.Principal, record data.ProductVisualMethodRecordV1, out domain.ProductVisualOutputPinV1) error {
	bad := func() error {
		return domain.E("product_visual_output_changed", "原PNG、保存设计或实际渲染证明已变化")
	}
	if e := out.Validate(record.Plan); e != nil {
		return e
	}
	if out.InvocationID != record.InvocationID {
		return bad()
	}
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT output FROM product_visual_method_renders WHERE render_id=$1 AND invocation_id=$2`, out.RenderID, record.InvocationID).Scan(&raw); e != nil {
		return e
	}
	var actual domain.ProductVisualOutputPinV1
	if len(raw) == 0 || json.Unmarshal(raw, &actual) != nil || !reflect.DeepEqual(actual, out) {
		return bad()
	}
	scope := Scope{WorkspaceID: record.Source.Scope.WorkspaceID, ProjectID: record.Source.Scope.ProjectID, BranchID: record.Source.Scope.BranchID, ActorID: record.Source.Scope.ActorID}
	b, _, e := readProductVisualRenderBinding(ctx, tx, scope, out.RenderID)
	if e != nil {
		return e
	}
	if b.Method == nil || b.RunID != out.PNG.RunID || b.Admission.Design != out.Design || b.Method.Background != out.Background || b.Admission.ProfileDigest != out.RenderProfileDigest {
		return bad()
	}
	if e = s.validateBindingTx(ctx, tx, scope, b); e != nil {
		return e
	}
	var success bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN runtime_runs r ON r.id=a.run_id WHERE a.task_id=$1 AND a.generation=$2 AND a.run_id=$3 AND a.contract_passed AND a.disposition IN('delivered','accepted') AND r.state='succeeded' AND t.run_id=a.run_id AND t.generation=a.generation AND a.report->>'bindingDigest'=$4 AND a.report->>'inputDigest'=$5 AND a.report->>'sha256'=$6 AND a.refs=$7::jsonb)`, b.TaskID, b.Generation, b.RunID, b.Digest, out.RenderInputDigest, out.PNG.SHA256, marshal([]string{"take:" + out.PNG.TakeID})).Scan(&success); e != nil {
		return e
	}
	if !success {
		return bad()
	}
	return data.VerifyProductVisualCandidateTx(ctx, tx, p, record.Source.Scope, out.PNG, out.Design.EntityID, b.RunID+"-product-visual-render-v1", s.Assets.VerifyProductVisualAsset)
}

// Read an actual retained PNG identity with current authority. This GET does
// not assert current review eligibility; review rechecks the complete binding.
func (s *ProductVisualLocal) ProductVisualMethodOutput(ctx context.Context, scope Scope, parent, render string) (domain.ProductVisualOutputPinV1, error) {
	var out domain.ProductVisualOutputPinV1
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(render) {
		return out, pgx.ErrNoRows
	}
	if e := readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	record, e := data.ProductVisualMethodRecordTx(ctx, tx, p, scope.ProjectID, scope.BranchID, parent)
	if e != nil {
		return out, e
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT output FROM product_visual_method_renders WHERE render_id=$1 AND invocation_id=$2`, render, parent).Scan(&raw); e != nil {
		return out, e
	}
	if len(raw) == 0 || string(raw) == "null" {
		return out, invocationError("PRODUCT_VISUAL_OUTPUT_PENDING", "原本地任务尚未登记实际PNG，请查询原任务")
	}
	if json.Unmarshal(raw, &out) != nil || out.InvocationID != parent || out.RenderID != render {
		return out, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原PNG记录不可读取")
	}
	if e = out.Validate(record.Plan); e != nil {
		return out, e
	}
	if e = data.VerifyProductVisualCandidateTx(ctx, tx, p, record.Source.Scope, out.PNG, out.Design.EntityID, out.PNG.RunID+"-product-visual-render-v1", s.Assets.VerifyProductVisualAsset); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return domain.ProductVisualOutputPinV1{}, e
	}
	return out, nil
}
func (s *ProductVisualLocal) RecordProductVisualReview(ctx context.Context, p data.Principal, project string, in domain.ProductVisualReviewRequestV1) (data.ProductVisualReviewReceiptV1, error) {
	return s.Store.ReviewProductVisualOutput(ctx, p, project, in, s.Assets.VerifyProductVisualAsset, s.verifyMethodOutputTx, data.ProductVisualReviewHooks{Lock: s.lockMethodReviewRenderTx, Commit: s.settleMethodHumanReviewTx})
}
