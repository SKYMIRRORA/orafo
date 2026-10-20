package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func (s *InterviewLocal) coverGateTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, d ProductionDispatch) (out InterviewCoverReceiptV1, run Run, e error) {
	if s == nil || d.Domain == nil || d.Domain.Kind != domain.InterviewMethodProfileV1 || d.Domain.InvocationID != p.ID || d.ExecutionKind != "local-recipe" || d.Provider || p.DomainProfile == nil || p.DomainProfile.Kind != domain.InterviewMethodProfileV1 {
		return out, run, invocationError("INTERVIEW_COVER_INVALID", "原封面派发身份无效")
	}
	if e = interviewCoverReadAuthority(ctx, tx, p.Scope, p.ID); e != nil {
		return
	}
	out, e = scanInterviewCover(tx.QueryRow(ctx, `SELECT `+interviewCoverColumns+` FROM interview_method_cover_jobs j WHERE j.operation_id=$1 AND j.invocation_id=$2`, d.Domain.OperationID, p.ID))
	if e != nil {
		return
	}
	if out.Plan == nil || !reflect.DeepEqual(interviewCoverDispatch(*out.Plan), d) || out.Scope != interviewCoverScope(p.Scope) {
		return out, run, invocationError("INTERVIEW_COVER_INVALID", "原封面与固定完整请求不一致")
	}
	run, e = scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, d.RunID))
	if e != nil {
		return
	}
	wantScope := Scope{WorkspaceID: p.Scope.WorkspaceID, ProjectID: p.Scope.ProjectID, BranchID: out.Plan.ProgramBranchID, ActorID: p.Scope.ActorID, ObjectIDs: []string{out.Plan.DesignID}}
	marker := ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.InterviewMethodProfileV1, InvocationID: p.ID, OperationID: d.Domain.OperationID, ItemID: d.TaskID, Generation: 1, SourceDigest: out.Plan.Digest}
	if run.ProductionDomain == nil || *run.ProductionDomain != marker || !reflect.DeepEqual(run.Scope, wantScope) || run.Modality != "local" || run.ProductionTaskID != "" || run.ProductionGeneration != 0 {
		return out, run, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原本地封面任务标记不一致")
	}
	var attempted bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID).Scan(&attempted); e != nil {
		return
	}
	if attempted {
		return out, run, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "本地封面不能冒用外部服务请求")
	}
	if out.JobState == "delivered" {
		if run.State != Succeeded {
			return out, run, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面完成状态不一致")
		}
		return
	}
	if out.JobState == "cancelled" {
		return out, run, invocationError("INTERVIEW_COVER_STOPPED", "原封面任务已经取消")
	}
	if out.JobState == "unknown" || run.State == Interrupted {
		return out, run, invocationError("INTERVIEW_COVER_UNKNOWN", "原封面结果待核对，保留原任务")
	}
	if e = projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, run, e
	}
	if p.Control != "" && out.JobState != "running" {
		return out, run, invocationError("INTERVIEW_COVER_STOPPED", "原制作已暂停或结束")
	}
	actual, e := PreviewInterviewCoverTx(s.Repo.interviewSourceContext(ctx), tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID, Role: "editor"}, p.Scope.ProjectID, out.Plan.Request, out.Plan.Profile, false)
	if e != nil {
		return out, run, e
	}
	if !SameInterviewCoverIntent(actual, *out.Plan) {
		return out, run, invocationError("INTERVIEW_COVER_CHANGED", "保存的原封面设计已经变化")
	}
	return
}
func (s *InterviewLocal) coverGate(ctx context.Context, d ProductionDispatch) (out InterviewCoverReceiptV1, run Run, e error) {
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.Domain.InvocationID)
	if e != nil {
		return out, run, e
	}
	return s.coverGateTx(ctx, tx, p, d)
}
func (a *Activities) interviewCoverSpool(run string) string {
	return filepath.Join(a.SpoolRoot, "interview-cover-"+run+".json")
}
func (a *Activities) readInterviewCoverSpool(run string, request artboard.Request) (out artboard.Result, found bool, e error) {
	raw, e := os.ReadFile(a.interviewCoverSpool(run))
	if errors.Is(e, os.ErrNotExist) {
		return out, false, nil
	}
	if e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || !productVisualOutputValid(out, request) {
		return out, false, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "保留的实际封面与原请求不同")
	}
	return out, true, nil
}
func (a *Activities) saveInterviewCoverSpool(run string, request artboard.Request, result artboard.Result) error {
	if a.SpoolRoot == "" || !productVisualOutputValid(result, request) {
		return invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "实际封面图片无法完整核验")
	}
	if prior, found, e := a.readInterviewCoverSpool(run, request); e != nil {
		return e
	} else if found {
		if !reflect.DeepEqual(prior, result) {
			return invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "同一封面任务出现不同实际原件")
		}
		return nil
	}
	if e := os.MkdirAll(a.SpoolRoot, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(a.SpoolRoot, "interview-cover-atomic-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(marshal(result)); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), a.interviewCoverSpool(run))
}
func (a *Activities) executeInterviewCover(ctx context.Context, d ProductionDispatch) (ProductionTick, error) {
	s := a.InterviewLocal
	if s == nil || s.Renderer == nil || s.Assets == nil || a.SpoolRoot == "" {
		return ProductionTick{}, invocationError("INTERVIEW_COVER_UNAVAILABLE", "固定封面渲染或原件保存尚未配置")
	}
	local, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductionTick{}, e
	}
	defer local.Rollback(context.WithoutCancel(ctx))
	if _, e = local.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "interview-cover-local:"+d.RunID); e != nil {
		return ProductionTick{}, e
	}
	admitted, _, e := s.coverGate(ctx, d)
	if e != nil {
		return ProductionTick{}, e
	}
	if admitted.JobState == "delivered" {
		return ProductionTick{Done: true}, nil
	}
	actual, found, e := a.readInterviewCoverSpool(d.RunID, admitted.Plan.Render)
	if e != nil {
		return ProductionTick{}, e
	}
	if !found {
		actual, e = s.Renderer.Render(ctx, admitted.Plan.Render)
		if e != nil {
			return ProductionTick{}, e
		}
		if e = a.saveInterviewCoverSpool(d.RunID, admitted.Plan.Render, actual); e != nil {
			return ProductionTick{}, e
		}
	}
	if _, _, e = s.coverGate(ctx, d); e != nil {
		return ProductionTick{}, e
	}
	p := data.Principal{WorkspaceID: admitted.Scope.WorkspaceID, UserID: admitted.Scope.ActorID, Role: "editor"}
	asset, take, e := s.Assets.RegisterOperationInBranchWithProvenance(ctx, p, admitted.Scope.ProjectID, admitted.Plan.ProgramBranchID, admitted.Plan.DesignID, domain.InterviewMethodID(admitted.OperationID, "cover-publication"), "节目封面.png", "image/png", bytes.NewReader(actual.PNG), domain.Row{"kind": "interview-original-cover", "invocationId": admitted.InvocationID, "operationId": domain.InterviewMethodID(admitted.OperationID, "cover-publication"), "planDigest": admitted.Plan.Digest, "inputDigest": actual.InputDigest, "profileDigest": actual.ProfileDigest})
	if e != nil {
		return ProductionTick{}, e
	}
	candidate := InterviewCoverCandidateV1{RunID: d.RunID, AssetID: asset.ID, TakeID: take.ID, SHA256: actual.SHA256, Bytes: int64(actual.Bytes), Width: actual.Width, Height: actual.Height, PlanDigest: admitted.Plan.Digest, InputDigest: actual.InputDigest, ProfileDigest: actual.ProfileDigest}
	return a.settleInterviewCover(ctx, d, candidate)
}
func (a *Activities) settleInterviewCover(ctx context.Context, d ProductionDispatch, c InterviewCoverCandidateV1) (out ProductionTick, e error) {
	s := a.InterviewLocal
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.Domain.InvocationID)
	if e != nil {
		return out, e
	}
	admitted, run, e := s.coverGateTx(ctx, tx, p, d)
	if e != nil {
		return out, e
	}
	if admitted.JobState == "delivered" {
		return ProductionTick{Done: true}, nil
	}
	var sha, mime string
	var size int64
	var provenance []byte
	if e = tx.QueryRow(ctx, `SELECT a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.asset_id=$2 AND t.entity_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 FOR SHARE OF t,a`, c.TakeID, c.AssetID, admitted.Plan.DesignID, p.Scope.WorkspaceID, p.Scope.ProjectID, admitted.Plan.ProgramBranchID).Scan(&sha, &size, &mime, &provenance); e != nil {
		return
	}
	var proof domain.Row
	if json.Unmarshal(provenance, &proof) != nil || domain.String(proof, "operationId") != domain.InterviewMethodID(admitted.OperationID, "cover-publication") || domain.String(proof, "planDigest") != admitted.Plan.Digest || sha != c.SHA256 || size != c.Bytes || mime != "image/png" {
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "实际保存封面与原任务不同")
	}
	original, found, e := a.readInterviewCoverSpool(run.ID, admitted.Plan.Render)
	if e != nil {
		return out, e
	}
	if !found || original.SHA256 != c.SHA256 || original.InputDigest != c.InputDigest || original.ProfileDigest != c.ProfileDigest || c.PlanDigest != admitted.Plan.Digest || c.Width != original.Width || c.Height != original.Height {
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "实际封面渲染原件缺失")
	}
	file, e := s.Assets.Resolve(ctx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID, Role: "editor"}, c.AssetID)
	if e != nil {
		return out, e
	}
	actual, n, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return out, e
	}
	if actual != sha || n != size {
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "完整封面文件与保存内容不同")
	}
	if _, e = tx.Exec(ctx, `UPDATE interview_method_cover_jobs SET state='delivered',candidate=$2 WHERE operation_id=$1`, admitted.OperationID, marshal(c)); e != nil {
		return
	}
	if e = productionRunState(ctx, tx, run.ID, Succeeded, ""); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, run.ID, marshal(productionResult([]string{"take:" + c.TakeID}))); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, p.ID, "orafo-plan-"+p.ID, domain.InterviewMethodID(admitted.OperationID, "cover-delivered")); e != nil {
		return
	}
	out.Done = true
	return out, tx.Commit(ctx)
}

func (a *Activities) interviewCoverFailed(ctx context.Context, d ProductionDispatch) error {
	if e := validateProductionDomainDispatch(d); e != nil {
		return e
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.Domain.InvocationID)
	if e != nil {
		return e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.InterviewMethodProfileV1 {
		return invocationError("INTERVIEW_COVER_INVALID", "原封面父计划不同")
	}
	original, e := scanInterviewCover(tx.QueryRow(ctx, `SELECT `+interviewCoverColumns+` FROM interview_method_cover_jobs j WHERE j.operation_id=$1 AND j.invocation_id=$2`, d.Domain.OperationID, p.ID))
	if e != nil {
		return e
	}
	if original.Plan == nil || !reflect.DeepEqual(interviewCoverDispatch(*original.Plan), d) {
		return invocationError("INTERVIEW_COVER_INVALID", "原封面任务身份不同")
	}
	if original.JobState == "delivered" || original.JobState == "unknown" || original.JobState == "cancelled" {
		return nil
	}
	if _, e = tx.Exec(ctx, `UPDATE interview_method_cover_jobs SET state='unknown' WHERE operation_id=$1`, original.OperationID); e != nil {
		return e
	}
	if e = productionRunState(ctx, tx, original.RunID, Interrupted, "原封面任务中断，保留实际原件与原身份核对"); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
