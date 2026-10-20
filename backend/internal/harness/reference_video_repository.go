package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"time"
)

func referenceVideoCanonical(scope Scope, in CreateReferenceVideoAnalysisV1) string {
	return string(marshal(struct {
		Scope   ReferenceVideoScopeV1          `json:"scope"`
		Request CreateReferenceVideoAnalysisV1 `json:"request"`
	}{referenceVideoScope(scope), in}))
}
func readReferenceVideoAdmission(ctx context.Context, q branchQuery, scope Scope, id string) (ReferenceVideoAdmissionV1, error) {
	out := ReferenceVideoAdmissionV1{Kind: "reference-video-admission", SchemaVersion: 1, State: "not_found", Scope: referenceVideoScope(scope), OperationID: id}
	var w, p, b, a, canonical, hash, state string
	var raw []byte
	e := q.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,branch_id::text,actor_id::text,state,canonical_request,request_hash,receipt FROM reference_video_admissions WHERE operation_id=$1`, id).Scan(&w, &p, &b, &a, &state, &canonical, &hash, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if (ReferenceVideoScopeV1{w, p, b, a}) != out.Scope {
		return out, referenceVideoError("REFERENCE_VIDEO_ID_OCCUPIED", "原分析身份不属于当前请求范围")
	}
	if json.Unmarshal(raw, &out) != nil || out.Request == nil || out.Kind != "reference-video-admission" || out.SchemaVersion != 1 || out.State != state || out.Scope != (ReferenceVideoScopeV1{w, p, b, a}) || out.OperationID != id || out.Request.OperationID != id || out.CanonicalRequest != canonical || out.RequestHash != hash || imageHash([]byte(canonical)) != hash || canonical != referenceVideoCanonical(scope, *out.Request) || (state != "accepted" && state != "rejected") {
		return out, referenceVideoError("REFERENCE_VIDEO_RECEIPT_CORRUPT", "原分析回执不能完整核验")
	}
	if out.RecordedAt == nil {
		return out, referenceVideoError("REFERENCE_VIDEO_RECEIPT_CORRUPT", "原准入时间缺失")
	}
	if state == "accepted" {
		bound, e := readReferenceVideoBinding(ctx, q, scope, id)
		if e != nil {
			return out, e
		}
		if out.PlanID != id || out.TaskID != bound.TaskID || out.RunID != bound.RunID || out.BindingDigest != bound.Digest || canonical != referenceVideoCanonical(scope, bound.Admission) || out.Code != "" || out.Message != "" {
			return out, referenceVideoError("REFERENCE_VIDEO_RECEIPT_CORRUPT", "已受理回执与原绑定不一致")
		}
	} else if out.PlanID != "" || out.TaskID != "" || out.RunID != "" || out.BindingDigest != "" || (out.Code != "REFERENCE_VIDEO_SOURCE_CHANGED" && out.Code != "REFERENCE_VIDEO_PROFILE_CHANGED" && out.Code != "REFERENCE_VIDEO_REVIEW_CHANGED") {
		return out, referenceVideoError("REFERENCE_VIDEO_RECEIPT_CORRUPT", "拒绝回执状态不一致")
	}
	return out, nil
}
func readReferenceVideoBinding(ctx context.Context, q branchQuery, scope Scope, id string) (referenceVideoBinding, error) {
	var out referenceVideoBinding
	var raw []byte
	var task, run, hash string
	var gen int
	e := q.QueryRow(ctx, `SELECT task_id::text,run_id,generation,binding,binding_hash FROM reference_video_bindings WHERE plan_id=$1`, id).Scan(&task, &run, &gen, &raw, &hash)
	if e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil {
		return out, referenceVideoError("REFERENCE_VIDEO_BINDING_CORRUPT", "原分析绑定不可解析")
	}
	d := out.Digest
	out.Digest = ""
	actual := imageHash(marshal(out))
	out.Digest = d
	if out.SchemaVersion != 1 || out.Scope != referenceVideoScope(scope) || out.Admission.OperationID != id || out.TaskID != task || out.RunID != run || out.Generation != gen || gen != 1 || d != hash || d != actual {
		return out, referenceVideoError("REFERENCE_VIDEO_BINDING_CORRUPT", "原分析绑定身份或摘要不一致")
	}
	methodPin, e := data.ReadReferenceVideoMethodPinTx(ctx, q, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, id)
	if e != nil {
		return out, e
	}
	if out.Admission.Method == nil {
		if methodPin != nil {
			return out, referenceVideoError("REFERENCE_VIDEO_BINDING_CORRUPT", "旧原分析不能多出方法绑定")
		}
	} else {
		m := out.Admission.Method
		if methodPin == nil || methodPin.SkillRef != m.SkillRef || methodPin.InstallID != m.MethodSelection.InstallID || methodPin.InstallRevision != m.MethodSelection.ExpectedRevision || methodPin.DependencyLockID != m.MethodSelection.DependencyLockID {
			return out, referenceVideoError("REFERENCE_VIDEO_BINDING_CORRUPT", "原分析方法固定记录不一致")
		}
	}
	return out, nil
}
func (s *ReferenceVideoLocal) readAuthority(ctx context.Context, scope Scope) error {
	if e := s.ready(); e != nil {
		return e
	}
	if !domain.ValidID(scope.BranchID) {
		return referenceVideoError("REFERENCE_VIDEO_INVALID", "分支身份无效")
	}
	_, e := s.Store.SnapshotBranch(ctx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID)
	return e
}
func (s *ReferenceVideoLocal) Admission(ctx context.Context, scope Scope, id string) (ReferenceVideoAdmissionV1, error) {
	var out ReferenceVideoAdmissionV1
	if !domain.ValidID(id) {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "分析身份无效")
	}
	if e := s.readAuthority(ctx, scope); e != nil {
		return out, e
	}
	out, e := readReferenceVideoAdmission(ctx, s.Repo.Pool, scope, id)
	if e != nil {
		return out, e
	}
	return out, s.readAuthority(ctx, scope)
}
func (s *ReferenceVideoLocal) Admit(ctx context.Context, scope Scope, in CreateReferenceVideoAnalysisV1) (ReferenceVideoAdmissionV1, error) {
	var out ReferenceVideoAdmissionV1
	if e := s.ready(); e != nil {
		return out, e
	}
	if e := in.Validate(); e != nil {
		return out, e
	}
	src := in.Request.Source
	if src.ActorID != scope.ActorID || src.WorkspaceID != scope.WorkspaceID || src.ProjectID != scope.ProjectID || src.BranchID != scope.BranchID {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "固定来源与当前身份不一致")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockReferenceBoundaryParent(ctx, tx, scope, in); e != nil {
		return out, e
	}
	// A boundary operation may not borrow any existing root identity; check
	// this before the child advisory lock to keep parent->child order acyclic.
	if in.Boundary != nil {
		var other bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_plans p WHERE p.id=$1 AND NOT EXISTS(SELECT 1 FROM reference_video_admissions a WHERE a.operation_id=p.id AND a.canonical_request=$2))`, in.OperationID, referenceVideoCanonical(scope, in)).Scan(&other); e != nil {
			return out, e
		}
		if other {
			return out, referenceVideoError("REFERENCE_VIDEO_ID_OCCUPIED", "此身份已经属于另一任务")
		}
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+in.OperationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	prior, e := readReferenceVideoAdmission(ctx, tx, scope, in.OperationID)
	if e != nil {
		return out, e
	}
	canonical := referenceVideoCanonical(scope, in)
	if prior.State != "not_found" {
		if prior.CanonicalRequest != canonical {
			return out, referenceVideoError("IDEMPOTENCY_CONFLICT", "原分析身份已绑定不同请求")
		}
		return prior, nil
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM runtime_runs WHERE id=$1::text UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1)`, in.OperationID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, referenceVideoError("REFERENCE_VIDEO_ID_OCCUPIED", "原分析身份已被其他任务占用")
	}
	methodPin, e := validateReferenceMethodSelectionTx(ctx, tx, scope, in)
	if e != nil {
		return out, e
	}
	now := time.Now().UTC()
	out = ReferenceVideoAdmissionV1{Kind: "reference-video-admission", SchemaVersion: 1, State: "accepted", Scope: referenceVideoScope(scope), OperationID: in.OperationID, Request: &in, CanonicalRequest: canonical, RequestHash: imageHash([]byte(canonical)), RecordedAt: &now}
	save := func() error {
		_, e := tx.Exec(ctx, `INSERT INTO reference_video_admissions(operation_id,workspace_id,project_id,branch_id,actor_id,state,canonical_request,request_hash,receipt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.OperationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, out.State, canonical, out.RequestHash, marshal(out))
		return e
	}
	reject := func(code, message string) (ReferenceVideoAdmissionV1, error) {
		out.State = "rejected"
		out.Code = code
		out.Message = message
		if e := save(); e != nil {
			return out, e
		}
		return out, tx.Commit(ctx)
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	if in.Boundary != nil {
		if _, _, e = validateReferenceBoundaryTx(ctx, tx, scope, in); e != nil {
			var re *RuntimeError
			if errors.As(e, &re) && re.Code == "REFERENCE_VIDEO_REVIEW_CHANGED" {
				return reject(re.Code, re.Message)
			}
			return out, e
		}
	}
	if e = data.ValidateReferenceVideoSourceTx(ctx, tx, p, src, true); e != nil {
		var de *domain.Error
		if errors.As(e, &de) && de.Code == "reference_video_source_changed" {
			return reject("REFERENCE_VIDEO_SOURCE_CHANGED", "固定视频来源已变化，请重新核对并使用新的分析身份")
		}
		return out, e
	}
	// Tool availability is transient; only a successfully read but different fixed
	// profile produces a durable semantic rejection.
	profile, e := media.ReferenceVideoExecutionProfile(ctx)
	if e != nil {
		return out, e
	}
	if profile.Digest != in.ExpectedProfileDigest {
		return reject("REFERENCE_VIDEO_PROFILE_CHANGED", "固定本地分析环境已变化")
	}
	budget := Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: in.MaxDurationSeconds}
	if e = budget.Validate(); e != nil {
		return out, e
	}
	spec := ProductionTaskSpec{LocalID: "reference-analysis", RoleID: "reference_video_analyst", RoleRevision: 1, Recipe: referenceVideoRecipe, TargetObjectID: src.EntityID, SourceAssetID: src.AssetID, Goal: "对固定授权视频执行本地关键帧与镜头边界候选分析；不代表人工确认，不采用镜头", DependsOn: []string{}, RequiresReview: false, Budget: budget}
	if in.Boundary != nil {
		spec.LocalID = "reference-boundaries"
		spec.Recipe = referenceVideoBoundaryRecipe
		spec.Goal = "按作者明确边界重新取得原视频实际帧；不代表内容核对，不采用镜头"
	}
	scope.ObjectIDs = []string{src.EntityID}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = false
	plan, e := s.Repo.createProductionTx(ctx, tx, in.OperationID, scope, ProductionSpec{Goal: spec.Goal, MaxConcurrent: 1, Budget: budget, Tasks: []ProductionTaskSpec{spec}})
	if e != nil {
		return out, e
	}
	task := plan.Tasks[0]
	b := referenceVideoBinding{SchemaVersion: 1, Scope: referenceVideoScope(scope), Admission: in, TaskID: task.ID, RunID: task.RunID, Generation: task.Generation}
	b.Digest = imageHash(marshal(b))
	if _, e = tx.Exec(ctx, `INSERT INTO reference_video_bindings(plan_id,task_id,run_id,generation,binding,binding_hash) VALUES($1,$2,$3,$4,$5,$6)`, plan.ID, task.ID, task.RunID, task.Generation, marshal(b), b.Digest); e != nil {
		return out, e
	}
	if methodPin != nil {
		if e = data.SaveReferenceVideoMethodPinTx(ctx, tx, p, scope.ProjectID, scope.BranchID, in.OperationID, *methodPin); e != nil {
			return out, e
		}
	}
	out.PlanID = plan.ID
	out.TaskID = task.ID
	out.RunID = task.RunID
	out.BindingDigest = b.Digest
	if e = save(); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
