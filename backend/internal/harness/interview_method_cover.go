package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type InterviewLocal struct {
	Repo     *Repository
	Store    *data.Store
	Assets   *assets.Service
	Renderer interface {
		Profile(context.Context) (artboard.Profile, error)
		Render(context.Context, artboard.Request) (artboard.Result, error)
	}
	SourceArchiveBuilder ProductVisualSourceArchiveBuilder
}
type InterviewCoverCandidateV1 struct {
	RunID         string `json:"runId"`
	AssetID       string `json:"assetId"`
	TakeID        string `json:"takeId"`
	SHA256        string `json:"sha256"`
	Bytes         int64  `json:"bytes"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	PlanDigest    string `json:"planDigest"`
	InputDigest   string `json:"inputDigest"`
	ProfileDigest string `json:"profileDigest"`
}
type InterviewCoverReceiptV1 struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	Kind             string                      `json:"kind"`
	State            string                      `json:"state"`
	Scope            data.InterviewMethodScopeV1 `json:"scope"`
	InvocationID     string                      `json:"invocationId"`
	OperationID      string                      `json:"operationId"`
	Plan             *InterviewCoverPlanV1       `json:"plan,omitempty"`
	CanonicalRequest string                      `json:"canonicalRequest"`
	RequestHash      string                      `json:"requestHash"`
	RunID            string                      `json:"runId"`
	Revision         int64                       `json:"revision"`
	Code             string                      `json:"code"`
	Message          string                      `json:"message"`
	RecordedAt       *time.Time                  `json:"recordedAt,omitempty"`
	JobState         string                      `json:"jobState"`
	Candidate        *InterviewCoverCandidateV1  `json:"candidate,omitempty"`
}

const interviewCoverColumns = `j.operation_id::text,j.invocation_id,j.run_id,j.receipt,j.recorded_at,j.state,j.candidate`

func scanInterviewCover(row pgx.Row) (out InterviewCoverReceiptV1, e error) {
	var op, inv, run, state string
	var raw, candidate []byte
	var at time.Time
	if e = row.Scan(&op, &inv, &run, &raw, &at, &state, &candidate); e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "interview-cover-admission" || out.State != "accepted" || out.Plan == nil || out.Plan.Validate() != nil || out.Plan.Request.OperationID != op || out.Plan.Request.InvocationID != inv || out.OperationID != op || out.InvocationID != inv || out.Scope != out.Plan.Scope || out.RunID != run || run != domain.InterviewMethodID(op, "cover-run") || out.Revision != out.Plan.MethodRevision+1 || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Candidate != nil || out.JobState != "" || out.Code != "interview_cover_accepted" {
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面受理回执无法核验")
	}
	if out.CanonicalRequest != string(marshal(*out.Plan)) || out.RequestHash != imageHash([]byte(out.CanonicalRequest)) {
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面完整请求不同")
	}
	switch state {
	case "queued", "running", "unknown", "cancelled":
		if len(candidate) > 0 {
			return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "未完成封面不能带成品")
		}
	case "delivered":
		var c InterviewCoverCandidateV1
		if json.Unmarshal(candidate, &c) != nil || c.RunID != run || !domain.ValidProjectRecipeID(c.AssetID) || !domain.ValidProjectRecipeID(c.TakeID) || !domain.ValidSHA256(c.SHA256) || c.Bytes < 1 || c.Width != 1080 || c.Height != 1080 || c.PlanDigest != out.Plan.Digest || c.ProfileDigest != out.Plan.Profile.Digest || c.InputDigest != imageHash(marshal(out.Plan.Render)) {
			return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原实际封面候选无法核验")
		}
		out.Candidate = &c
	default:
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面状态无法核验")
	}
	out.JobState = state
	return
}
func interviewCoverScope(scope Scope) data.InterviewMethodScopeV1 {
	return data.InterviewMethodScopeV1{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID}
}
func interviewCoverReadAuthority(ctx context.Context, tx pgx.Tx, scope Scope, inv string) error {
	if !domain.ValidProjectRecipeID(inv) {
		return invocationError("INTERVIEW_COVER_INVALID", "封面原制作身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return e
	}
	var actual data.InterviewMethodScopeV1
	if e := tx.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,branch_id::text,actor_id::text FROM interview_method_admissions WHERE invocation_id=$1 AND state='accepted'`, inv).Scan(&actual.WorkspaceID, &actual.ProjectID, &actual.BranchID, &actual.ActorID); e != nil {
		return e
	}
	if actual != interviewCoverScope(scope) {
		return pgx.ErrNoRows
	}
	return nil
}
func (s *InterviewLocal) Cover(ctx context.Context, scope Scope, inv, op string) (out InterviewCoverReceiptV1, e error) {
	out = InterviewCoverReceiptV1{SchemaVersion: 1, Kind: "interview-cover-admission", State: "not_found", Scope: interviewCoverScope(scope), InvocationID: inv, OperationID: op, Code: "interview_cover_not_found", Message: "暂未读到原封面任务，请保留原身份查询"}
	if s == nil || s.Repo == nil || !domain.ValidProjectRecipeID(op) {
		return out, invocationError("INTERVIEW_COVER_UNAVAILABLE", "原封面服务或身份不可核对")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = interviewCoverReadAuthority(ctx, tx, scope, inv); e != nil {
		return out, e
	}
	old, e := scanInterviewCover(tx.QueryRow(ctx, `SELECT `+interviewCoverColumns+` FROM interview_method_cover_jobs j WHERE j.operation_id=$1`, op))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if old.Scope != out.Scope || old.InvocationID != inv {
		return out, pgx.ErrNoRows
	}
	if e = interviewCoverStoredProofTx(ctx, tx, scope, old); e != nil {
		return out, e
	}
	return old, tx.Commit(ctx)
}
func interviewCoverStoredProofTx(ctx context.Context, tx pgx.Tx, scope Scope, cover InterviewCoverReceiptV1) error {
	if cover.Plan == nil {
		return invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面请求缺失")
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, cover.RunID))
	if e != nil {
		return e
	}
	wantScope := Scope{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: cover.Plan.ProgramBranchID, ActorID: scope.ActorID, ObjectIDs: []string{cover.Plan.DesignID}}
	marker := ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.InterviewMethodProfileV1, InvocationID: cover.InvocationID, OperationID: cover.OperationID, ItemID: cover.Plan.DesignID, Generation: 1, SourceDigest: cover.Plan.Digest}
	if run.ProductionDomain == nil || *run.ProductionDomain != marker || !reflect.DeepEqual(run.Scope, wantScope) || run.Modality != "local" || run.ProductionTaskID != "" || run.ProductionGeneration != 0 {
		return invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面制作任务标记不同")
	}
	if cover.Candidate == nil {
		return nil
	}
	c := cover.Candidate
	if run.State != Succeeded {
		return invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面实际结果和任务状态不同")
	}
	var sha, mime string
	var size int64
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.asset_id=$2 AND t.entity_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 FOR SHARE OF t,a`, c.TakeID, c.AssetID, cover.Plan.DesignID, scope.WorkspaceID, scope.ProjectID, cover.Plan.ProgramBranchID).Scan(&sha, &size, &mime, &raw)
	if e != nil {
		return e
	}
	var provenance domain.Row
	if json.Unmarshal(raw, &provenance) != nil || sha != c.SHA256 || size != c.Bytes || mime != "image/png" || domain.String(provenance, "kind") != "interview-original-cover" || domain.String(provenance, "invocationId") != cover.InvocationID || domain.String(provenance, "operationId") != domain.InterviewMethodID(cover.OperationID, "cover-publication") || domain.String(provenance, "planDigest") != c.PlanDigest || domain.String(provenance, "inputDigest") != c.InputDigest || domain.String(provenance, "profileDigest") != c.ProfileDigest {
		return invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "实际封面来源与原完整制作记录不同")
	}
	return nil
}
func (s *InterviewLocal) PreviewCover(ctx context.Context, scope Scope, in InterviewCoverRequestV1) (out InterviewCoverPlanV1, e error) {
	if s == nil || s.Repo == nil || s.Store == nil || s.Renderer == nil {
		return out, invocationError("INTERVIEW_COVER_UNAVAILABLE", "固定封面渲染环境尚未配置")
	}
	if scope.BranchID != in.BranchID {
		return out, pgx.ErrNoRows
	}
	profile, e := s.Renderer.Profile(ctx)
	if e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	return PreviewInterviewCoverTx(s.Repo.interviewSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}, scope.ProjectID, in, profile, true)
}
func interviewCoverDispatch(plan InterviewCoverPlanV1) ProductionDispatch {
	return ProductionDispatch{TaskID: plan.DesignID, RunID: domain.InterviewMethodID(plan.Request.OperationID, "cover-run"), Generation: 1, ExecutionKind: "local-recipe", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.InterviewMethodProfileV1, InvocationID: plan.Request.InvocationID, OperationID: plan.Request.OperationID, ItemID: plan.DesignID}}
}
func (s *InterviewLocal) CreateCover(ctx context.Context, scope Scope, plan InterviewCoverPlanV1) (out InterviewCoverReceiptV1, e error) {
	if e = plan.Validate(); e != nil {
		return
	}
	if plan.Scope != interviewCoverScope(scope) {
		return out, pgx.ErrNoRows
	}
	old, e := s.Cover(ctx, scope, plan.Request.InvocationID, plan.Request.OperationID)
	if e != nil {
		return out, e
	}
	canonical := string(marshal(plan))
	hash := imageHash([]byte(canonical))
	if old.State != "not_found" {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原封面任务不能替换完整请求")
		}
		return old, nil
	}
	if s.Renderer == nil {
		return out, invocationError("INTERVIEW_COVER_UNAVAILABLE", "固定封面渲染环境尚未配置")
	}
	profile, e := s.Renderer.Profile(ctx)
	if e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+plan.Request.InvocationID); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "interview-cover:"+plan.Request.OperationID); e != nil {
		return
	}
	if e = interviewCoverReadAuthority(ctx, tx, scope, plan.Request.InvocationID); e != nil {
		return
	}
	old, e = scanInterviewCover(tx.QueryRow(ctx, `SELECT `+interviewCoverColumns+` FROM interview_method_cover_jobs j WHERE j.operation_id=$1`, plan.Request.OperationID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "同一原封面任务有不同请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	actual, e := PreviewInterviewCoverTx(s.Repo.interviewSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}, scope.ProjectID, plan.Request, profile, true)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(actual, plan) {
		return out, invocationError("INTERVIEW_COVER_CHANGED", "原封面设计、字体环境或制作修订已经变化")
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM interview_method_cover_jobs WHERE invocation_id=$1 AND state IN('queued','running','unknown'))`, plan.Request.InvocationID).Scan(&pending); e != nil {
		return
	}
	if pending {
		return out, invocationError("INTERVIEW_COVER_PENDING", "请先核对原封面任务，不能另发替代任务")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return
	}
	at = at.UTC()
	dispatch := interviewCoverDispatch(plan)
	runScope := Scope{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: plan.ProgramBranchID, ActorID: scope.ActorID, ObjectIDs: []string{plan.DesignID}}
	run := Run{ID: dispatch.RunID, SessionID: domain.InterviewMethodID(plan.Request.InvocationID, "cover-session"), Scope: runScope, Goal: "制作已保存的实际节目封面", Mode: "delegate", Modality: "local", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 120}, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.InterviewMethodProfileV1, InvocationID: plan.Request.InvocationID, OperationID: plan.Request.OperationID, ItemID: plan.DesignID, Generation: 1, SourceDigest: plan.Digest}}
	if e = insertProductionRun(ctx, tx, run); e != nil {
		return out, e
	}
	out = InterviewCoverReceiptV1{SchemaVersion: 1, Kind: "interview-cover-admission", State: "accepted", Scope: plan.Scope, InvocationID: plan.Request.InvocationID, OperationID: plan.Request.OperationID, Plan: &plan, CanonicalRequest: canonical, RequestHash: hash, RunID: run.ID, Revision: plan.MethodRevision + 1, Code: "interview_cover_accepted", Message: "原封面任务已受理，实际图片制作后仍需独立核对", RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO interview_method_cover_jobs(operation_id,invocation_id,run_id,receipt,recorded_at,state)VALUES($1,$2,$3,$4,$5,'queued')`, out.OperationID, out.InvocationID, out.RunID, marshal(out), at); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, out.InvocationID); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, out.InvocationID, "orafo-plan-"+out.InvocationID, out.OperationID); e != nil {
		return
	}
	if e = tx.Commit(ctx); e != nil {
		return
	}
	out.JobState = "queued"
	return out, nil
}
