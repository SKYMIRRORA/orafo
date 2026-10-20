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

func narrationMethodLock(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func (r *Repository) narrationSourceContext(ctx context.Context) context.Context {
	if r.NarrationAudioVerifier != nil {
		return data.WithNarrationMethodAudioVerifier(ctx, r.NarrationAudioVerifier)
	}
	return ctx
}
func narrationCanonical(scope Scope, in CreateNarrationMethodInvocationV1) (string, string, error) {
	raw, e := json.Marshal(struct {
		Scope   SkillInvocationScopeV1            `json:"scope"`
		Request CreateNarrationMethodInvocationV1 `json:"request"`
	}{invocationIdentity(scope), in})
	if e != nil {
		return "", "", e
	}
	return string(raw), imageHash(raw), nil
}
func (r *Repository) narrationMethodPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in NarrationMethodInvocationRequestV1, g *gateway.Gateway) (NarrationMethodPreviewV1, error) {
	out := NarrationMethodPreviewV1{SchemaVersion: 1, Kind: "narration-method-preview", Scope: invocationIdentity(scope), Request: in}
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
		return out, invocationError("METHOD_SELECTION_CONFLICT", "原固定安装不可读取")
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
	if skill.Execution != nil || skill.DomainExecution == nil || skill.DomainExecution.Kind != "narration-caption" || skill.DomainExecution.Narration == nil {
		return out, invocationError("NARRATION_METHOD_INVALID", "所选方法没有旁白与字幕领域合同")
	}
	if e = skill.DomainExecution.Validate(); e != nil {
		return out, runtimeDomainError(e)
	}
	if lock.InstallID != install.ID || lock.SkillRef != in.SkillRef || lock.SkillHash != methodSkillHash(skill) || !reflect.DeepEqual(lock.Skill.DomainExecution, skill.DomainExecution) {
		return out, invocationError("METHOD_LOCK_INVALID", "原旁白方法的完整内容无法核对")
	}
	if g == nil {
		return out, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "制作服务核对暂不可用")
	}
	live, problems := methodDependencies(skill, g)
	if len(problems) > 0 || live.Digest != lock.Digest {
		return out, invocationError("METHOD_CONFIGURATION_CONFLICT", "当前声音与转录服务和原安装依赖不一致")
	}
	source, e := data.ResolveNarrationMethodSourceTx(r.narrationSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, in.Input.Source)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	plan, e := domain.CompileNarrationMethodInitialPlanV1(in.InvocationID, in.Input, source, in.Budget, in.MaxConcurrent)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	out.DependencyLock, out.Plan = lock, plan
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.PlanDigest = imageHash(raw)
	return out, nil
}
func (r *Repository) PreviewNarrationMethodInvocation(ctx context.Context, scope Scope, in NarrationMethodInvocationRequestV1, g *gateway.Gateway) (NarrationMethodPreviewV1, error) {
	if e := in.validate(scope); e != nil {
		return NarrationMethodPreviewV1{}, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return NarrationMethodPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = narrationMethodLock(ctx, tx, in.InvocationID); e != nil {
		return NarrationMethodPreviewV1{}, e
	}
	return r.narrationMethodPreviewTx(ctx, tx, scope, in, g)
}

const narrationAdmissionColumns = `invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at`

func narrationDurableCode(code string) bool {
	switch code {
	case "NARRATION_METHOD_SOURCE_CHANGED", "NARRATION_SOURCE_CHANGED", "NARRATION_SOURCE_INVALID", "NARRATION_INPUT_INVALID", "NARRATION_BUDGET_INVALID", "NARRATION_METHOD_INVALID", "METHOD_SELECTION_CONFLICT", "METHOD_CONFIGURATION_CONFLICT", "METHOD_LOCK_INVALID":
		return true
	}
	return false
}
func scanNarrationAdmission(row rowScanner) (NarrationMethodAdmissionV1, error) {
	var v NarrationMethodAdmissionV1
	var id, canonical, hash, state string
	var scope SkillInvocationScopeV1
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &canonical, &hash, &state, &raw, &at); e != nil {
		return v, e
	}
	invalid := func() (NarrationMethodAdmissionV1, error) {
		return NarrationMethodAdmissionV1{}, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白受理证明不完整，请保留原身份核对")
	}
	if json.Unmarshal(raw, &v) != nil || v.SchemaVersion != 1 || v.Kind != "narration-method-admission" || v.InvocationID != id || v.Scope != scope || v.State != state || v.Request == nil || v.Request.Request.validate(invocationScope(scope)) != nil || v.Request.Request.InvocationID != id || !domain.ValidSHA256(v.Request.ExpectedPlanDigest) || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.Message == "" || v.CanonicalRequest != canonical || v.RequestHash != hash {
		return invalid()
	}
	c, h, e := narrationCanonical(invocationScope(scope), *v.Request)
	if e != nil || c != canonical || h != hash {
		return invalid()
	}
	if state == "rejected" {
		if v.Preview != nil || !narrationDurableCode(v.Code) {
			return invalid()
		}
		return v, nil
	}
	if state != "accepted" || v.Code != "NARRATION_METHOD_ACCEPTED" || v.Preview == nil {
		return invalid()
	}
	p := *v.Preview
	if p.SchemaVersion != 1 || p.Kind != "narration-method-preview" || p.Scope != scope || !reflect.DeepEqual(p.Request, v.Request.Request) || p.PlanDigest != v.Request.ExpectedPlanDigest {
		return invalid()
	}
	copy := p
	copy.PlanDigest = ""
	b, e := json.Marshal(copy)
	if e != nil || imageHash(b) != p.PlanDigest {
		return invalid()
	}
	plan, e := domain.CompileNarrationMethodInitialPlanV1(id, p.Request.Input, p.Plan.Source, p.Request.Budget, p.Request.MaxConcurrent)
	if e != nil || !reflect.DeepEqual(plan, p.Plan) {
		return invalid()
	}
	if p.DependencyLock.Skill.DomainExecution == nil || p.DependencyLock.Skill.DomainExecution.Kind != "narration-caption" || p.DependencyLock.Skill.DomainExecution.Narration == nil || p.DependencyLock.Skill.DomainExecution.Validate() != nil || p.DependencyLock.SkillHash != methodSkillHash(p.DependencyLock.Skill) || p.DependencyLock.SkillRef != p.Request.SkillRef || p.DependencyLock.InstallID != p.Request.MethodSelection.InstallID || p.DependencyLock.ID != p.Request.MethodSelection.DependencyLockID {
		return invalid()
	}
	return v, nil
}
func (r *Repository) NarrationMethodAdmission(ctx context.Context, scope Scope, id string) (NarrationMethodAdmissionV1, error) {
	out := NarrationMethodAdmissionV1{SchemaVersion: 1, Kind: "narration-method-admission", State: "not_found", InvocationID: id, Scope: invocationIdentity(scope), Code: "NARRATION_METHOD_RECORD_UNAVAILABLE", Message: "尚未读取到原受理记录，请保留原身份核对"}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("NARRATION_METHOD_INVALID", "原制作身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	v, e := scanNarrationAdmission(r.Pool.QueryRow(ctx, `SELECT `+narrationAdmissionColumns+` FROM narration_method_admissions WHERE invocation_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope {
		return out, pgx.ErrNoRows
	}
	return v, nil
}
func (r *Repository) CreateNarrationMethodInvocation(ctx context.Context, scope Scope, in CreateNarrationMethodInvocationV1, g *gateway.Gateway) (NarrationMethodAdmissionV1, error) {
	var out NarrationMethodAdmissionV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPlanDigest) {
		return out, invocationError("NARRATION_METHOD_INVALID", "请先核对本次旁白的完整方案")
	}
	canonical, hash, e := narrationCanonical(scope, in)
	if e != nil {
		return out, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	id := in.Request.InvocationID
	if e = narrationMethodLock(ctx, tx, id); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	old, e := scanNarrationAdmission(tx.QueryRow(ctx, `SELECT `+narrationAdmissionColumns+` FROM narration_method_admissions WHERE invocation_id=$1`, id))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("NARRATION_METHOD_ID_CONFLICT", "原制作身份必须保持同一范围与完整内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1)`, id).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("NARRATION_METHOD_ID_CONFLICT", "原身份已有其他制作或方法记录")
	}
	p, e := r.narrationMethodPreviewTx(ctx, tx, scope, in.Request, g)
	if e == nil && p.PlanDigest != in.ExpectedPlanDigest {
		e = invocationError("NARRATION_METHOD_SOURCE_CHANGED", "核对后的原件、安装或完整方案已经变化")
	}
	state, code, message := "accepted", "NARRATION_METHOD_ACCEPTED", "原旁白方法已受理；逐句制作、审看与固定结果包仍待完成"
	if e != nil {
		var re *RuntimeError
		if !errors.As(e, &re) || !narrationDurableCode(re.Code) {
			return out, e
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = NarrationMethodAdmissionV1{SchemaVersion: 1, Kind: "narration-method-admission", State: state, InvocationID: id, Scope: invocationIdentity(scope), Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		out.Preview = &p
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO narration_method_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, canonical, hash, state, raw, at); e != nil {
		return out, e
	}
	if state == "accepted" {
		if e = r.createNarrationMethodParentTx(ctx, tx, scope, p); e != nil {
			return NarrationMethodAdmissionV1{}, e
		}
	}
	// Read the actual stored typed receipt, normalizing PostgreSQL JSON values
	// and UTC timestamp representation before the first successful response.
	out, e = scanNarrationAdmission(tx.QueryRow(ctx, `SELECT `+narrationAdmissionColumns+` FROM narration_method_admissions WHERE invocation_id=$1`, id))
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return NarrationMethodAdmissionV1{}, e
	}
	return out, nil
}
func (r *Repository) createNarrationMethodParentTx(ctx context.Context, tx pgx.Tx, scope Scope, p NarrationMethodPreviewV1) error {
	id := p.Request.InvocationID
	parent := Run{ID: domain.NarrationMethodDerivedID(id, "parent-run", "coordination"), SessionID: domain.NarrationMethodDerivedID(id, "session", "coordination"), Scope: scope, Goal: "旁白与字幕阶段协调", Modality: "coordination", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: p.Request.Budget.MaxDurationSeconds}}
	if e := insertProductionRun(ctx, tx, parent); e != nil {
		return e
	}
	spec := ProductionSpec{DomainProfile: &ProductionDomainProfileV1{SchemaVersion: 1, Kind: domain.NarrationMethodProfileV1, InvocationID: id}, Goal: parent.Goal, MaxConcurrent: p.Request.MaxConcurrent, Budget: parent.Budget, Tasks: []ProductionTaskSpec{}}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, parent.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(spec)); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,1,$2,$3,'narration-method domain profile')`, id, marshal(spec), scope.ActorID); e != nil {
		return e
	}
	workspace := NarrationMethodWorkspaceV1{}
	if !p.Plan.InitialASRRequired {
		draft, e := domain.NarrationInitialTextDraftV1(id, p.Plan.Source, nil)
		if e != nil {
			return runtimeDomainError(e)
		}
		workspace.Text = &draft
	}
	if _, e := tx.Exec(ctx, `INSERT INTO narration_method_invocations(invocation_id,workspace_id,project_id,branch_id,actor_id,plan,definition,dependency_lock,draft) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(p.Plan), marshal(p.DependencyLock.Skill.DomainExecution.Narration), marshal(p.DependencyLock), marshal(workspace)); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO narration_method_revisions(invocation_id,revision,snapshot,actor_id) SELECT invocation_id,revision,to_jsonb(n),actor_id FROM narration_method_invocations n WHERE invocation_id=$1`, id); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind) VALUES($1,$2,'start')`, id, "orafo-plan-"+id)
	return e
}
