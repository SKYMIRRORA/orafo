package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

func invocationIdentity(scope Scope) SkillInvocationScopeV1 {
	return SkillInvocationScopeV1{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID}
}
func invocationScope(scope SkillInvocationScopeV1) Scope {
	return Scope{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID}
}
func invocationError(code, message string) error { return &RuntimeError{code, message} }
func invocationCanonical(scope Scope, request any) (string, string) {
	raw := marshal(struct {
		Scope   SkillInvocationScopeV1 `json:"scope"`
		Request any                    `json:"request"`
	}{invocationIdentity(scope), request})
	return string(raw), imageHash(raw)
}
func invocationValidIdentity(scope Scope, in SkillInvocationRequestV1) error {
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, in.InvocationID} {
		if _, e := uuid.Parse(id); e != nil {
			return invocationError("METHOD_INVOCATION_IDENTITY_INVALID", "需要完整的项目、方案和原方法制作身份")
		}
	}
	if scope.BranchID != in.BranchID {
		return invocationError("METHOD_INVOCATION_SCOPE_MISMATCH", "原方案不匹配")
	}
	return nil
}
func (r *Repository) skillInvocationPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in SkillInvocationRequestV1, g *gateway.Gateway) (SkillInvocationPreviewV1, error) {
	out := SkillInvocationPreviewV1{SchemaVersion: 1, Sources: map[string]ProductionFrozen{}}
	if e := invocationValidIdentity(scope, in); e != nil {
		return out, e
	}
	if e := productionAuthority(ctx, tx, scope, scope.ActorID, true); e != nil {
		return out, e
	}
	// Existing domain mutations lock the aggregate. Freeze targets and Brief from
	// the same protected transaction that admits the final plan.
	var projectID string
	if e := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 FOR SHARE`, scope.ProjectID, scope.WorkspaceID).Scan(&projectID); e != nil {
		return out, e
	}
	selection := in.MethodSelection
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, selection.InstallID, scope.WorkspaceID, scope.ProjectID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, invocationError("METHOD_SELECTION_CONFLICT", "原固定安装不存在")
	}
	if e != nil {
		return out, e
	}
	if install.Status != "enabled" || install.Revision != selection.ExpectedRevision || install.DependencyLockID != selection.DependencyLockID || install.SkillID+"@"+install.SelectedVersion != in.SkillRef {
		return out, invocationError("METHOD_SELECTION_CONFLICT", "原方法版本或启用记录已变化")
	}
	lock, e := methodLockTx(ctx, tx, scope, selection.DependencyLockID)
	if e != nil {
		return out, e
	}
	skill, e := methodSkillTx(ctx, tx, scope, in.SkillRef, true)
	if e != nil {
		return out, e
	}
	if lock.InstallID != install.ID || lock.SkillRef != in.SkillRef || lock.SkillHash != methodSkillHash(skill) {
		return out, invocationError("METHOD_LOCK_INVALID", "原安装快照不匹配")
	}
	if g == nil {
		return out, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "无法核对制作服务配置")
	}
	live, problems := methodDependencies(skill, g)
	if len(problems) > 0 || live.Digest != lock.Digest {
		return out, invocationError("METHOD_CONFIGURATION_CONFLICT", "制作依赖与原安装快照不一致")
	}
	compilation, e := CompileSkillInvocation(skill, in)
	if e != nil {
		return out, invocationError("METHOD_INVOCATION_INVALID", e.Error())
	}
	for _, stage := range skill.Execution.Stages {
		target := in.Targets[stage.Target]
		spec := ProductionTaskSpec{TargetObjectID: target.ObjectID}
		frozen, e := r.freezeProduction(ctx, tx, scope, spec)
		if e != nil {
			return out, e
		}
		allowed := false
		for _, definition := range skill.Execution.Targets {
			if definition.Key == stage.Target {
				for _, kind := range definition.AllowedObjectTypes {
					allowed = allowed || kind == frozen.Type
				}
			}
		}
		if !allowed || frozen.ObjectRevision != target.ExpectedRevision {
			return out, invocationError("METHOD_SOURCE_CONFLICT", "目标类型或版本已经变化")
		}
		if frozen.Brief != nil && !frozen.Brief.Ready {
			return out, invocationError("METHOD_SOURCE_CONFLICT", "创作需求或必需来源尚未确认")
		}
		frozen.CapturedAt = time.Time{}
		out.Sources[stage.ID] = frozen
	}
	out.Compilation = compilation
	out.DependencyLock = lock
	out.PlanDigest = imageHash(marshal(out))
	return out, nil
}
func (r *Repository) PreviewSkillInvocation(ctx context.Context, scope Scope, in SkillInvocationRequestV1, g *gateway.Gateway) (SkillInvocationPreviewV1, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return SkillInvocationPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	return r.skillInvocationPreviewTx(ctx, tx, scope, in, g)
}

const invocationAdmissionColumns = `invocation_id,workspace_id,project_id,branch_id,actor_id,state,request,canonical_request,request_hash,preview,code,message,recorded_at`

func scanInvocationAdmission(row rowScanner) (SkillInvocationAdmissionV1, error) {
	a := SkillInvocationAdmissionV1{SchemaVersion: 1, Kind: "skill-invocation-admission"}
	var request, preview []byte
	e := row.Scan(&a.InvocationID, &a.Scope.WorkspaceID, &a.Scope.ProjectID, &a.Scope.BranchID, &a.Scope.ActorID, &a.State, &request, &a.CanonicalRequest, &a.RequestHash, &preview, &a.Code, &a.Message, &a.RecordedAt)
	if e != nil {
		return a, e
	}
	if e = json.Unmarshal(request, &a.Request); e != nil {
		return a, e
	}
	if len(preview) > 0 && string(preview) != "null" {
		if e = json.Unmarshal(preview, &a.Preview); e != nil {
			return a, e
		}
	}
	if a.Request == nil {
		return a, errors.New("METHOD_ADMISSION_CORRUPT")
	}
	canonical, hash := invocationCanonical(invocationScope(a.Scope), a.Request)
	if canonical != a.CanonicalRequest || hash != a.RequestHash || a.Request.Request.InvocationID != a.InvocationID {
		return a, errors.New("METHOD_ADMISSION_CORRUPT")
	}
	if a.State == "accepted" {
		if a.Preview == nil || a.Preview.PlanDigest != a.Request.ExpectedPlanDigest {
			return a, errors.New("METHOD_ADMISSION_CORRUPT")
		}
		check := *a.Preview
		check.PlanDigest = ""
		if imageHash(marshal(check)) != a.Preview.PlanDigest {
			return a, errors.New("METHOD_ADMISSION_CORRUPT")
		}
		a.PlanID = a.InvocationID
	}
	return a, nil
}
func (r *Repository) SkillInvocationAdmission(ctx context.Context, scope Scope, id string) (SkillInvocationAdmissionV1, error) {
	missing := SkillInvocationAdmissionV1{SchemaVersion: 1, Kind: "skill-invocation-admission", State: "not_found", InvocationID: id, Scope: invocationIdentity(scope), Code: "METHOD_INVOCATION_NOT_FOUND", Message: "当前原身份尚无方法准入记录；不会自动重新提交"}
	if _, e := uuid.Parse(id); e != nil {
		return missing, e
	}
	if e := productionAuthority(ctx, r.Pool, scope, scope.ActorID, false); e != nil {
		return missing, e
	}
	a, e := scanInvocationAdmission(r.Pool.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return missing, nil
	}
	if e != nil {
		return missing, e
	}
	if a.Scope != invocationIdentity(scope) {
		return missing, pgx.ErrNoRows
	}
	return a, nil
}
func (r *Repository) CreateSkillInvocation(ctx context.Context, scope Scope, in CreateSkillInvocationV1, g *gateway.Gateway) (SkillInvocationAdmissionV1, error) {
	empty := SkillInvocationAdmissionV1{}
	if e := invocationValidIdentity(scope, in.Request); e != nil {
		return empty, e
	}
	if len(in.ExpectedPlanDigest) != 64 {
		return empty, invocationError("METHOD_PLAN_DIGEST_REQUIRED", "先核对完整方法计划")
	}
	canonical, hash := invocationCanonical(scope, in)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+in.Request.InvocationID); e != nil {
		return empty, e
	}
	if e = productionAuthority(ctx, tx, scope, scope.ActorID, true); e != nil {
		return empty, e
	}
	old, e := scanInvocationAdmission(tx.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=$1`, in.Request.InvocationID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return empty, invocationError("METHOD_INVOCATION_IDEMPOTENCY_CONFLICT", "同一方法制作身份不能替换原内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	var existing bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1)`, in.Request.InvocationID).Scan(&existing); e != nil {
		return empty, e
	}
	if existing {
		return empty, invocationError("METHOD_INVOCATION_IDEMPOTENCY_CONFLICT", "原身份已用于另一份制作计划")
	}
	preview, e := r.skillInvocationPreviewTx(ctx, tx, scope, in.Request, g)
	if e == nil && preview.PlanDigest != in.ExpectedPlanDigest {
		e = invocationError("METHOD_SOURCE_CONFLICT", "核对后的方法、来源或输入已经变化")
	}
	state, code, message := "accepted", "METHOD_INVOCATION_ACCEPTED", "方法制作已受理；阶段结果仍须实际完成和人工核对"
	var savedPreview any = preview
	if e != nil {
		var re *RuntimeError
		// Only deterministic, specifically named admission failures become durable
		// rejections. Permission and infrastructure failures leave no false receipt.
		if !errors.As(e, &re) || !invocationDurableCode(re.Code) {
			return empty, e
		}
		state, code, message = "rejected", re.Code, re.Message
		savedPreview = nil
	}
	if _, e = tx.Exec(ctx, `INSERT INTO skill_invocation_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,state,request,canonical_request,request_hash,preview,code,message) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, in.Request.InvocationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, state, marshal(in), canonical, hash, marshal(savedPreview), code, message); e != nil {
		return empty, e
	}
	if state == "accepted" {
		scope.ObjectIDs = []string{}
		seen := map[string]bool{}
		for _, stage := range preview.Compilation.Spec.Tasks {
			if !seen[stage.TargetObjectID] {
				scope.ObjectIDs = append(scope.ObjectIDs, stage.TargetObjectID)
				seen[stage.TargetObjectID] = true
			}
		}
		scope.AllowedTools = []string{}
		scope.AllowGeneration = true
		if _, e = r.createProductionTx(ctx, tx, in.Request.InvocationID, scope, preview.Compilation.Spec); e != nil {
			return empty, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return empty, e
	}
	return r.SkillInvocationAdmission(ctx, scope, in.Request.InvocationID)
}
func invocationDurableCode(code string) bool {
	switch code {
	case "METHOD_SELECTION_CONFLICT", "METHOD_LOCK_INVALID", "METHOD_CONFIGURATION_CONFLICT", "METHOD_INVOCATION_INVALID", "METHOD_SOURCE_CONFLICT", "METHOD_VERSION_MISSING", "METHOD_VERSION_REVOKED", "TASK_SCOPE_MISMATCH":
		return true
	}
	return false
}
func (r *Repository) SkillInvocation(ctx context.Context, scope Scope, id string) (SkillInvocationV1, error) {
	out := SkillInvocationV1{SchemaVersion: 1, ID: id, PackageState: "partial", Results: []SkillInvocationResultV1{}}
	if e := productionAuthority(ctx, r.Pool, scope, scope.ActorID, false); e != nil {
		return out, e
	}
	a, e := scanInvocationAdmission(r.Pool.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=$1`, id))
	if e != nil {
		return out, e
	}
	if a.Scope.WorkspaceID != scope.WorkspaceID || a.Scope.ProjectID != scope.ProjectID || a.Scope.BranchID != scope.BranchID || a.State != "accepted" {
		return out, pgx.ErrNoRows
	}
	// Collaborators may inspect results, but only the original actor receives the
	// full original admission proof used for recovery and explicit same-ID retry.
	if a.Scope.ActorID == scope.ActorID {
		out.Admission = &a
	}
	plan, e := r.Production(ctx, id)
	if e != nil {
		return out, e
	}
	out.Plan = plan
	complete := true
	byStage := map[string]ProductionTask{}
	for _, task := range plan.Tasks {
		byStage[task.Spec.LocalID] = task
		complete = complete && task.State == "accepted"
	}
	for _, result := range a.Preview.Compilation.Results {
		task := byStage[result.StageID]
		if task.State != "accepted" {
			complete = false
			continue
		}
		var raw []byte
		e = r.Pool.QueryRow(ctx, `SELECT proof FROM skill_invocation_selected WHERE invocation_id=$1 AND task_id=$2 AND generation=$3`, id, task.ID, task.Generation).Scan(&raw)
		if errors.Is(e, pgx.ErrNoRows) {
			complete = false
			continue
		}
		if e != nil {
			return out, e
		}
		var item SkillInvocationResultV1
		if e = json.Unmarshal(raw, &item); e != nil {
			return out, e
		}
		item.Key = result.Key
		if item.Generation != task.Generation || item.RunID != task.RunID || item.StageID != result.StageID {
			return out, fmt.Errorf("METHOD_RESULT_CORRUPT")
		}
		out.Results = append(out.Results, item)
	}
	if complete && len(out.Results) == len(a.Preview.Compilation.Results) {
		out.PackageState = "complete"
	} else {
		for _, task := range plan.Tasks {
			if task.State == "delivered" {
				out.PackageState = "needs_review"
				break
			}
		}
	}
	return out, nil
}
func invocationPlan(ctx context.Context, q branchQuery, id string) (bool, error) {
	var yes bool
	e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 AND state='accepted')`, id).Scan(&yes)
	return yes, e
}
func invocationStageCapability(recipe string) string {
	return strings.TrimPrefix(recipe, "provider.") + ".generate"
}
