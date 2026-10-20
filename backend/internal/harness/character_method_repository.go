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
	"strings"
	"time"
)

func characterMethodLock(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func (r *Repository) characterMethodSourceContext(ctx context.Context) context.Context {
	if r.ProductVisualAssetVerifier != nil {
		ctx = withProductVisualVerifier(ctx, r.ProductVisualAssetVerifier)
	}
	if r.CharacterImageVerifier != nil {
		return data.WithCharacterMethodImageVerifier(ctx, r.CharacterImageVerifier)
	}
	return ctx
}
func (r *Repository) characterMethodPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in CharacterMethodInvocationRequestV1, g *gateway.Gateway) (CharacterMethodPreviewV1, error) {
	out := CharacterMethodPreviewV1{SchemaVersion: 1, Kind: "character-method-preview", Scope: invocationIdentity(scope), Request: in}
	if e := in.validate(scope); e != nil {
		return out, e
	}
	if e := projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e := validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if e := checkProjectProduction(ctx, tx, scope); e != nil {
		return out, e
	}
	selection := in.MethodSelection
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, selection.InstallID, scope.WorkspaceID, scope.ProjectID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, invocationError("METHOD_SELECTION_CONFLICT", "原固定方法安装不可读取")
	}
	if e != nil {
		return out, e
	}
	if install.Status != "enabled" || install.Revision != selection.ExpectedRevision || install.DependencyLockID != selection.DependencyLockID || install.SkillID+"@"+install.SelectedVersion != in.SkillRef {
		return out, invocationError("METHOD_SELECTION_CONFLICT", "固定方法安装或版本已经变化")
	}
	lock, e := methodLockTx(ctx, tx, scope, selection.DependencyLockID)
	if e != nil {
		return out, e
	}
	skill, e := methodSkillTx(ctx, tx, scope, in.SkillRef, true)
	if e != nil {
		return out, e
	}
	if skill.Execution != nil || skill.DomainExecution == nil || skill.DomainExecution.Kind != "character-package" || skill.DomainExecution.Character == nil {
		return out, invocationError("CHARACTER_METHOD_INVALID", "所选方法没有对应的角色资产包执行合同")
	}
	if e = skill.DomainExecution.Validate(); e != nil {
		return out, runtimeDomainError(e)
	}
	if lock.InstallID != install.ID || lock.SkillRef != in.SkillRef || lock.SkillHash != methodSkillHash(skill) || !reflect.DeepEqual(lock.Skill.DomainExecution, skill.DomainExecution) {
		return out, invocationError("METHOD_LOCK_INVALID", "原角色方法内容无法完整核对")
	}
	if g == nil {
		return out, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "制作服务核对暂不可用")
	}
	live, problems := methodDependencies(skill, g)
	if len(problems) > 0 || live.Digest != lock.Digest {
		return out, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际服务与原安装依赖不一致")
	}
	source, e := data.ResolveCharacterMethodSourceTx(r.characterMethodSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, in.Input.Source)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	plan, e := domain.CompileCharacterMethodInitialPlanV1(in.InvocationID, source.Source, in.Input)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	out.DependencyLock = lock
	out.Plan = plan
	out.PlanDigest = imageHash(marshal(out))
	return out, nil
}
func (r *Repository) PreviewCharacterMethodInvocation(ctx context.Context, scope Scope, in CharacterMethodInvocationRequestV1, g *gateway.Gateway) (CharacterMethodPreviewV1, error) {
	if e := in.validate(scope); e != nil {
		return CharacterMethodPreviewV1{}, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return CharacterMethodPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = characterMethodLock(ctx, tx, in.InvocationID); e != nil {
		return CharacterMethodPreviewV1{}, e
	}
	return r.characterMethodPreviewTx(ctx, tx, scope, in, g)
}

const characterMethodAdmissionColumns = `invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at`

func scanCharacterMethodAdmission(row rowScanner) (CharacterMethodAdmissionV1, error) {
	var v CharacterMethodAdmissionV1
	var id, canonical, hash, state string
	var scope SkillInvocationScopeV1
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &canonical, &hash, &state, &raw, &at); e != nil {
		return v, e
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	if v.SchemaVersion != 1 || v.Kind != "character-method-admission" || v.InvocationID != id || v.Scope != scope || v.State != state || v.Request == nil || v.Request.Request.InvocationID != id || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.CanonicalRequest != canonical || v.RequestHash != hash {
		return CharacterMethodAdmissionV1{}, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原角色方法受理身份不完整")
	}
	c, h := invocationCanonical(invocationScope(scope), *v.Request)
	if c != canonical || h != hash {
		return CharacterMethodAdmissionV1{}, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原受理请求内容无法核对")
	}
	if state == "accepted" {
		if v.Code != "CHARACTER_METHOD_ACCEPTED" || v.Preview == nil || v.Preview.Scope != scope || !reflect.DeepEqual(v.Preview.Request, v.Request.Request) || v.Preview.PlanDigest != v.Request.ExpectedPlanDigest {
			return CharacterMethodAdmissionV1{}, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原受理计划证明不完整")
		}
		cp := *v.Preview
		cp.PlanDigest = ""
		if imageHash(marshal(cp)) != v.Preview.PlanDigest {
			return CharacterMethodAdmissionV1{}, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原受理计划摘要不一致")
		}
	} else if state != "rejected" || v.Preview != nil || !characterMethodDurableCode(v.Code) {
		return CharacterMethodAdmissionV1{}, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原受理拒绝记录无效")
	}
	return v, nil
}
func characterMethodDurableCode(code string) bool {
	return invocationDurableCode(code) || strings.HasPrefix(code, "CHARACTER_METHOD_") && code != "CHARACTER_METHOD_UNAVAILABLE" && code != "CHARACTER_METHOD_UNVERIFIABLE" && code != "CHARACTER_METHOD_SOURCE_UNVERIFIED"
}
func (r *Repository) CharacterMethodAdmission(ctx context.Context, scope Scope, id string) (CharacterMethodAdmissionV1, error) {
	out := CharacterMethodAdmissionV1{SchemaVersion: 1, Kind: "character-method-admission", State: "not_found", InvocationID: id, Scope: invocationIdentity(scope), Code: "CHARACTER_METHOD_RECORD_UNAVAILABLE", Message: "未读到原受理记录；请保留原身份核对，不能据此换ID重发"}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("CHARACTER_METHOD_INVALID", "原方法身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	v, e := scanCharacterMethodAdmission(r.Pool.QueryRow(ctx, `SELECT `+characterMethodAdmissionColumns+` FROM character_method_admissions WHERE invocation_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != invocationIdentity(scope) {
		return out, pgx.ErrNoRows
	}
	return v, nil
}
func (r *Repository) CreateCharacterMethodInvocation(ctx context.Context, scope Scope, in CreateCharacterMethodInvocationV1, g *gateway.Gateway) (CharacterMethodAdmissionV1, error) {
	var out CharacterMethodAdmissionV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPlanDigest) {
		return out, invocationError("CHARACTER_METHOD_INVALID", "请先核对本次完整来源、视图与预算计划")
	}
	canonical, hash := invocationCanonical(scope, in)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	id := in.Request.InvocationID
	if e = characterMethodLock(ctx, tx, id); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	old, e := scanCharacterMethodAdmission(tx.QueryRow(ctx, `SELECT `+characterMethodAdmissionColumns+` FROM character_method_admissions WHERE invocation_id=$1`, id))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "同一方法身份必须保留原范围与完整请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1)`, id).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("CHARACTER_METHOD_ID_CONFLICT", "原身份已经有其他方法或制作计划")
	}
	preview, e := r.characterMethodPreviewTx(ctx, tx, scope, in.Request, g)
	if e == nil && preview.PlanDigest != in.ExpectedPlanDigest {
		e = invocationError("CHARACTER_METHOD_SOURCE_CHANGED", "核对后的来源、安装或完整预算计划已经变化")
	}
	state, code, message := "accepted", "CHARACTER_METHOD_ACCEPTED", "角色资产包方法已受理；各阶段仍需实际制作和人工检查"
	if e != nil {
		var re *RuntimeError
		if !errors.As(e, &re) || !characterMethodDurableCode(re.Code) {
			return out, e
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	// Match the JSON receipt representation independently of process time.Local.
	at = at.UTC()
	out = CharacterMethodAdmissionV1{SchemaVersion: 1, Kind: "character-method-admission", State: state, InvocationID: id, Scope: invocationIdentity(scope), Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		out.Preview = &preview
	}
	if _, e = tx.Exec(ctx, `INSERT INTO character_method_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, canonical, hash, state, marshal(out), at); e != nil {
		return CharacterMethodAdmissionV1{}, e
	}
	if state == "accepted" {
		if e = r.createCharacterMethodParentTx(ctx, tx, scope, preview); e != nil {
			return CharacterMethodAdmissionV1{}, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return CharacterMethodAdmissionV1{}, e
	}
	return out, nil
}
func (r *Repository) createCharacterMethodParentTx(ctx context.Context, tx pgx.Tx, scope Scope, p CharacterMethodPreviewV1) error {
	id := p.Request.InvocationID
	parent := Run{ID: domain.CharacterMethodDerivedID(id, "parent-run", "coordination"), SessionID: domain.CharacterMethodDerivedID(id, "session", "coordination"), Scope: scope, Goal: "角色资产包阶段协调", Modality: "coordination", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: p.Request.Input.Budget.MaxDurationSeconds}}
	if e := insertProductionRun(ctx, tx, parent); e != nil {
		return e
	}
	spec := ProductionSpec{DomainProfile: &ProductionDomainProfileV1{SchemaVersion: 1, Kind: domain.CharacterMethodProfileV1, InvocationID: id}, Goal: parent.Goal, MaxConcurrent: p.Request.Input.MaxConcurrent, Budget: parent.Budget, Tasks: []ProductionTaskSpec{}}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, parent.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(spec)); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,1,$2,$3,'character-method domain profile')`, id, marshal(spec), scope.ActorID); e != nil {
		return e
	}
	if e := data.CreateCharacterMethodStateTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, p.Plan, *p.DependencyLock.Skill.DomainExecution.Character, json.RawMessage(marshal(p.DependencyLock))); e != nil {
		return runtimeDomainError(e)
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind) VALUES($1,$2,'start')`, id, "orafo-plan-"+id)
	return e
}
