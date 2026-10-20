package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"time"
)

func (r *Repository) researchSourceContext(ctx context.Context) context.Context {
	if r.ResearchTextLoader != nil {
		return data.WithResearchMethodTextLoader(ctx, r.ResearchTextLoader)
	}
	return ctx
}
func researchAdmissionLock(ctx context.Context, tx pgx.Tx, scope Scope, id string) error {
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id); e != nil {
		return e
	}
	var workspace string
	if e := tx.QueryRow(ctx, `SELECT workspace_id::text FROM projects WHERE id=$1 FOR UPDATE`, scope.ProjectID).Scan(&workspace); e != nil {
		return e
	}
	if workspace != scope.WorkspaceID {
		return pgx.ErrNoRows
	}
	if e := projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return e
	}
	if e := validateBranch(ctx, tx, scope, true); e != nil {
		return e
	}
	return checkProjectProduction(ctx, tx, scope)
}
func (r *Repository) researchPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in ResearchMethodInvocationRequestV1, g *gateway.Gateway) (ResearchMethodPreviewV1, error) {
	out := ResearchMethodPreviewV1{SchemaVersion: 1, Kind: "research-method-preview", Scope: invocationIdentity(scope), Request: in}
	if e := in.validate(scope); e != nil {
		return out, e
	}
	selection := in.MethodSelection
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, selection.InstallID, scope.WorkspaceID, scope.ProjectID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, invocationError("METHOD_SELECTION_CONFLICT", "原固定资料写作方法不可读取")
	}
	if e != nil {
		return out, e
	}
	if install.Status != "enabled" || install.Revision != selection.ExpectedRevision || install.DependencyLockID != selection.DependencyLockID || install.SkillID+"@"+install.SelectedVersion != in.SkillRef {
		return out, invocationError("METHOD_SELECTION_CONFLICT", "原方法固定版本或安装已经变化")
	}
	lock, e := methodLockTx(ctx, tx, scope, selection.DependencyLockID)
	if e != nil {
		return out, e
	}
	skill, e := methodSkillTx(ctx, tx, scope, in.SkillRef, true)
	if e != nil {
		return out, e
	}
	if skill.Execution != nil || skill.DomainExecution == nil || skill.DomainExecution.Kind != "research-writing" || skill.DomainExecution.Research == nil || skill.DomainExecution.Validate() != nil {
		return out, invocationError("RESEARCH_METHOD_INVALID", "所选方法没有完整资料写作领域合同")
	}
	if lock.InstallID != install.ID || lock.SkillRef != in.SkillRef || lock.SkillHash != methodSkillHash(skill) || !reflect.DeepEqual(lock.Skill.DomainExecution, skill.DomainExecution) {
		return out, invocationError("METHOD_LOCK_INVALID", "原资料写作方法锁无法完整核对")
	}
	if g == nil {
		return out, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "方法服务核对暂不可用")
	}
	live, issues := methodDependencies(skill, g)
	if len(issues) > 0 || live.Digest != lock.Digest {
		return out, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际文字服务与原安装依赖不一致")
	}
	source, e := data.ResolveResearchMethodSourcesTx(r.researchSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: scope.BranchID, Sources: in.Input.Sources, NoSources: in.Input.NoSources})
	if e != nil {
		return out, runtimeDomainError(e)
	}
	plan, e := domain.CompileResearchMethodInitialPlanV1(in.Input, source.Sources)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	out.DependencyLock = lock
	out.Sources = source
	out.Plan = plan
	out.PlanDigest = imageHash(marshal(out))
	return out, nil
}
func (r *Repository) PreviewResearchMethodInvocation(ctx context.Context, scope Scope, in ResearchMethodInvocationRequestV1, g *gateway.Gateway) (ResearchMethodPreviewV1, error) {
	var out ResearchMethodPreviewV1
	if e := in.validate(scope); e != nil {
		return out, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchAdmissionLock(ctx, tx, scope, in.InvocationID); e != nil {
		return out, e
	}
	return r.researchPreviewTx(ctx, tx, scope, in, g)
}

const researchAdmissionColumns = `invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at`

func researchAdmissionDurable(code string) bool {
	switch code {
	case "METHOD_SELECTION_CONFLICT", "METHOD_LOCK_INVALID", "METHOD_CONFIGURATION_CONFLICT", "METHOD_VERSION_REVOKED", "RESEARCH_METHOD_INVALID", "RESEARCH_METHOD_SOURCE_CHANGED", "RESEARCH_SOURCE_CHANGED", "RESEARCH_SOURCE_MISMATCH", "RESEARCH_SOURCE_INVALID", "RESEARCH_SOURCE_RANGE_INVALID", "RESEARCH_METHOD_BUDGET_EXCEEDED", "RESEARCH_METHOD_BUDGET_INVALID", "RESEARCH_METHOD_INPUT_INVALID":
		return true
	}
	return false
}
func scanResearchAdmission(row rowScanner) (ResearchMethodAdmissionV1, error) {
	var out ResearchMethodAdmissionV1
	var id, canonical, hash, state string
	var scope SkillInvocationScopeV1
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &canonical, &hash, &state, &raw, &at); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "research-method-admission" || out.InvocationID != id || out.Scope != scope || out.State != state || out.Request == nil || out.Request.Request.InvocationID != id || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原资料写作受理身份不完整")
	}
	c, h := invocationCanonical(invocationScope(scope), *out.Request)
	if c != canonical || h != hash {
		return out, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原受理完整请求不一致")
	}
	if state == "accepted" {
		if out.Code != "RESEARCH_METHOD_ACCEPTED" || out.Preview == nil || out.Preview.Scope != scope || !reflect.DeepEqual(out.Preview.Request, out.Request.Request) || out.Preview.PlanDigest != out.Request.ExpectedPlanDigest {
			return out, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原受理计划证明不完整")
		}
		copy := *out.Preview
		copy.PlanDigest = ""
		if imageHash(marshal(copy)) != out.Preview.PlanDigest {
			return out, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原受理计划摘要不同")
		}
	} else if state != "rejected" || out.Preview != nil || !researchAdmissionDurable(out.Code) {
		return out, invocationError("RESEARCH_RECORD_UNVERIFIABLE", "原拒绝受理内容无效")
	}
	return out, nil
}
func (r *Repository) ResearchMethodAdmission(ctx context.Context, scope Scope, id string) (ResearchMethodAdmissionV1, error) {
	out := ResearchMethodAdmissionV1{SchemaVersion: 1, Kind: "research-method-admission", State: "not_found", InvocationID: id, Scope: invocationIdentity(scope), Code: "RESEARCH_RECORD_UNAVAILABLE", Message: "未读到原受理；请保留完整原请求，不能据此换ID重发"}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("RESEARCH_METHOD_INVALID", "原制作身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	v, e := scanResearchAdmission(r.Pool.QueryRow(ctx, `SELECT `+researchAdmissionColumns+` FROM research_method_admissions WHERE invocation_id=$1`, id))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if v.Scope != out.Scope {
			return out, pgx.ErrNoRows
		}
		out = v
	}
	if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return ResearchMethodAdmissionV1{}, e
	}
	return out, nil
}
func (r *Repository) CreateResearchMethodInvocation(ctx context.Context, scope Scope, in CreateResearchMethodInvocationV1, g *gateway.Gateway) (ResearchMethodAdmissionV1, error) {
	var out ResearchMethodAdmissionV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPlanDigest) {
		return out, invocationError("RESEARCH_METHOD_INVALID", "请先核对完整资料、目标与预算预览")
	}
	canonical, hash := invocationCanonical(scope, in)
	id := in.Request.InvocationID
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = researchAdmissionLock(ctx, tx, scope, id); e != nil {
		return out, e
	}
	old, e := scanResearchAdmission(tx.QueryRow(ctx, `SELECT `+researchAdmissionColumns+` FROM research_method_admissions WHERE invocation_id=$1`, id))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("RESEARCH_METHOD_ID_CONFLICT", "原制作身份不能替换完整内容或范围")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1)`, id).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("RESEARCH_METHOD_ID_CONFLICT", "原身份已经属于其他方法或制作")
	}
	preview, issue := r.researchPreviewTx(ctx, tx, scope, in.Request, g)
	if issue == nil && preview.PlanDigest != in.ExpectedPlanDigest {
		issue = invocationError("RESEARCH_METHOD_SOURCE_CHANGED", "原资料、安装或预算预览已变化")
	}
	state, code, message := "accepted", "RESEARCH_METHOD_ACCEPTED", "资料写作已受理；模型提案和每阶段原文仍需作者核对"
	if issue != nil {
		var re *RuntimeError
		if !errors.As(issue, &re) || !researchAdmissionDurable(re.Code) {
			return out, issue
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = ResearchMethodAdmissionV1{SchemaVersion: 1, Kind: "research-method-admission", State: state, InvocationID: id, Scope: invocationIdentity(scope), Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		out.Preview = &preview
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, canonical, hash, state, marshal(out), at); e != nil {
		return out, e
	}
	if state == "accepted" {
		if e = r.createResearchMethodParentTx(ctx, tx, scope, preview); e != nil {
			return ResearchMethodAdmissionV1{}, e
		}
	}
	out, e = scanResearchAdmission(tx.QueryRow(ctx, `SELECT `+researchAdmissionColumns+` FROM research_method_admissions WHERE invocation_id=$1`, id))
	if e != nil {
		return ResearchMethodAdmissionV1{}, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) createResearchMethodParentTx(ctx context.Context, tx pgx.Tx, scope Scope, p ResearchMethodPreviewV1) error {
	id := p.Request.InvocationID
	parent := Run{ID: domain.ResearchMethodDerivedID(id, "parent-run", "coordination"), SessionID: domain.ResearchMethodDerivedID(id, "session", "coordination"), Scope: scope, Goal: "资料型长文与脚本阶段协调", Modality: "coordination", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: p.Request.Input.Budget.MaxDurationSeconds}}
	if e := insertProductionRun(ctx, tx, parent); e != nil {
		return e
	}
	spec := ProductionSpec{DomainProfile: &ProductionDomainProfileV1{SchemaVersion: 1, Kind: domain.ResearchMethodProfileV1, InvocationID: id}, Goal: parent.Goal, MaxConcurrent: p.Request.Input.Budget.MaxConcurrent, Budget: parent.Budget, Tasks: []ProductionTaskSpec{}}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec)VALUES($1,$2,$3,$4,$5,$6,$7)`, id, parent.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(spec)); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason)VALUES($1,1,$2,$3,'research-writing domain profile')`, id, marshal(spec), scope.ActorID); e != nil {
		return e
	}
	if e := data.CreateResearchMethodStateTx(r.researchSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, id, p.Plan, p.Sources, *p.DependencyLock.Skill.DomainExecution.Research, json.RawMessage(marshal(p.DependencyLock))); e != nil {
		return runtimeDomainError(e)
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind)VALUES($1,$2,'start')`, id, "orafo-plan-"+id)
	return e
}
