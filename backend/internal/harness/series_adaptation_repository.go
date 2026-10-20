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

func seriesAdaptationLock(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func (r *Repository) seriesSourceContext(ctx context.Context) context.Context {
	return data.WithSeriesSourceVerifiersV1(ctx, r.SeriesAssetVerifier, r.SeriesFontVerifier)
}
func seriesCanonical(scope Scope, in CreateSeriesAdaptationV1) (string, string, error) {
	raw, e := json.Marshal(struct {
		Scope   SkillInvocationScopeV1   `json:"scope"`
		Request CreateSeriesAdaptationV1 `json:"request"`
	}{invocationIdentity(scope), in})
	if e != nil {
		return "", "", e
	}
	return string(raw), imageHash(raw), nil
}
func (r *Repository) seriesAdaptationPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesAdaptationRequestV1, g *gateway.Gateway) (SeriesAdaptationPreviewV1, error) {
	out := SeriesAdaptationPreviewV1{SchemaVersion: 1, Kind: "series-adaptation-preview", Scope: invocationIdentity(scope), Request: in}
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
	if skill.Execution != nil || skill.DomainExecution == nil || skill.DomainExecution.Kind != "series-adaptation" || skill.DomainExecution.SeriesAdaptation == nil {
		return out, invocationError("SERIES_ADAPTATION_INVALID", "所选方法没有系列内容适配领域合同")
	}
	if e = skill.DomainExecution.Validate(); e != nil {
		return out, runtimeDomainError(e)
	}
	if lock.InstallID != install.ID || lock.SkillRef != in.SkillRef || lock.SkillHash != methodSkillHash(skill) || !reflect.DeepEqual(lock.Skill.DomainExecution, skill.DomainExecution) {
		return out, invocationError("METHOD_LOCK_INVALID", "原系列适配方法的完整内容无法核对")
	}
	if g == nil {
		return out, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "制作服务核对暂不可用")
	}
	live, problems := methodDependencies(skill, g)
	if len(problems) > 0 || live.Digest != lock.Digest {
		return out, invocationError("METHOD_CONFIGURATION_CONFLICT", "当前文字、声音与转录服务和原安装依赖不一致")
	}
	source, e := data.ResolveSeriesMasterTx(r.seriesSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, in.Input.Source)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	if e = data.VerifySeriesOutputFontsV1(r.seriesSourceContext(ctx), in.Input.OutputFonts); e != nil {
		return out, runtimeDomainError(e)
	}
	plan, e := domain.CompileSeriesAdaptationInitialPlanV1(in.InvocationID, in.Input, source, in.MaxConcurrent)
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
func (r *Repository) PreviewSeriesAdaptationInvocation(ctx context.Context, scope Scope, in SeriesAdaptationRequestV1, g *gateway.Gateway) (SeriesAdaptationPreviewV1, error) {
	if e := in.validate(scope); e != nil {
		return SeriesAdaptationPreviewV1{}, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return SeriesAdaptationPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.InvocationID); e != nil {
		return SeriesAdaptationPreviewV1{}, e
	}
	return r.seriesAdaptationPreviewTx(ctx, tx, scope, in, g)
}

const seriesAdmissionColumns = `invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at`

func seriesDurableCode(code string) bool {
	switch code {
	case "SERIES_ADAPTATION_SOURCE_CHANGED", "SERIES_SOURCE_CHANGED", "SERIES_SOURCE_INVALID", "SERIES_INPUT_INVALID", "SERIES_BUDGET_INVALID", "SERIES_ADAPTATION_INVALID", "METHOD_SELECTION_CONFLICT", "METHOD_CONFIGURATION_CONFLICT", "METHOD_LOCK_INVALID":
		return true
	}
	return false
}
func scanSeriesAdmission(row rowScanner) (SeriesAdaptationAdmissionV1, error) {
	var v SeriesAdaptationAdmissionV1
	var id, canonical, hash, state string
	var scope SkillInvocationScopeV1
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &canonical, &hash, &state, &raw, &at); e != nil {
		return v, e
	}
	invalid := func() (SeriesAdaptationAdmissionV1, error) {
		return SeriesAdaptationAdmissionV1{}, invocationError("SERIES_ADAPTATION_UNVERIFIABLE", "原系列适配受理证明不完整，请保留原身份核对")
	}
	if json.Unmarshal(raw, &v) != nil || v.SchemaVersion != 1 || v.Kind != "series-adaptation-admission" || v.InvocationID != id || v.Scope != scope || v.State != state || v.Request == nil || v.Request.Request.validate(invocationScope(scope)) != nil || v.Request.Request.InvocationID != id || !domain.ValidSHA256(v.Request.ExpectedPlanDigest) || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.Message == "" || v.CanonicalRequest != canonical || v.RequestHash != hash {
		return invalid()
	}
	c, h, e := seriesCanonical(invocationScope(scope), *v.Request)
	if e != nil || c != canonical || h != hash {
		return invalid()
	}
	if state == "rejected" {
		if v.Preview != nil || !seriesDurableCode(v.Code) {
			return invalid()
		}
		return v, nil
	}
	if state != "accepted" || v.Code != "SERIES_ADAPTATION_ACCEPTED" || v.Preview == nil {
		return invalid()
	}
	p := *v.Preview
	if p.SchemaVersion != 1 || p.Kind != "series-adaptation-preview" || p.Scope != scope || !reflect.DeepEqual(p.Request, v.Request.Request) || p.PlanDigest != v.Request.ExpectedPlanDigest {
		return invalid()
	}
	copy := p
	copy.PlanDigest = ""
	b, e := json.Marshal(copy)
	if e != nil || imageHash(b) != p.PlanDigest {
		return invalid()
	}
	plan, e := domain.CompileSeriesAdaptationInitialPlanV1(id, p.Request.Input, p.Plan.Master, p.Request.MaxConcurrent)
	if e != nil || !reflect.DeepEqual(plan, p.Plan) {
		return invalid()
	}
	if p.DependencyLock.Skill.DomainExecution == nil || p.DependencyLock.Skill.DomainExecution.Kind != "series-adaptation" || p.DependencyLock.Skill.DomainExecution.SeriesAdaptation == nil || p.DependencyLock.Skill.DomainExecution.Validate() != nil || p.DependencyLock.SkillHash != methodSkillHash(p.DependencyLock.Skill) || p.DependencyLock.SkillRef != p.Request.SkillRef || p.DependencyLock.InstallID != p.Request.MethodSelection.InstallID || p.DependencyLock.ID != p.Request.MethodSelection.DependencyLockID {
		return invalid()
	}
	return v, nil
}
func (r *Repository) SeriesAdaptationAdmission(ctx context.Context, scope Scope, id string) (SeriesAdaptationAdmissionV1, error) {
	out := SeriesAdaptationAdmissionV1{SchemaVersion: 1, Kind: "series-adaptation-admission", State: "not_found", InvocationID: id, Scope: invocationIdentity(scope), Code: "SERIES_ADAPTATION_RECORD_UNAVAILABLE", Message: "尚未读取到原受理记录，请保留原身份核对"}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("SERIES_ADAPTATION_INVALID", "原制作身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	v, e := scanSeriesAdmission(r.Pool.QueryRow(ctx, `SELECT `+seriesAdmissionColumns+` FROM series_adaptation_admissions WHERE invocation_id=$1`, id))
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
func (r *Repository) CreateSeriesAdaptationInvocation(ctx context.Context, scope Scope, in CreateSeriesAdaptationV1, g *gateway.Gateway) (SeriesAdaptationAdmissionV1, error) {
	var out SeriesAdaptationAdmissionV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPlanDigest) {
		return out, invocationError("SERIES_ADAPTATION_INVALID", "请先核对本次系列适配的完整方案")
	}
	canonical, hash, e := seriesCanonical(scope, in)
	if e != nil {
		return out, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	id := in.Request.InvocationID
	if e = seriesAdaptationLock(ctx, tx, id); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	old, e := scanSeriesAdmission(tx.QueryRow(ctx, `SELECT `+seriesAdmissionColumns+` FROM series_adaptation_admissions WHERE invocation_id=$1`, id))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("SERIES_ADAPTATION_ID_CONFLICT", "原制作身份必须保持同一范围与完整内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id=$1 UNION ALL SELECT 1 FROM runtime_runs WHERE id=$1)`, id).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("SERIES_ADAPTATION_ID_CONFLICT", "原身份已有其他制作或方法记录")
	}
	p, e := r.seriesAdaptationPreviewTx(ctx, tx, scope, in.Request, g)
	if e == nil && p.PlanDigest != in.ExpectedPlanDigest {
		e = invocationError("SERIES_ADAPTATION_SOURCE_CHANGED", "核对后的原件、安装或完整方案已经变化")
	}
	state, code, message := "accepted", "SERIES_ADAPTATION_ACCEPTED", "原系列适配方法已受理；逐版取舍、试样、人审与可编辑结果包仍待完成"
	if e != nil {
		var re *RuntimeError
		if !errors.As(e, &re) || !seriesDurableCode(re.Code) {
			return out, e
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = SeriesAdaptationAdmissionV1{SchemaVersion: 1, Kind: "series-adaptation-admission", State: state, InvocationID: id, Scope: invocationIdentity(scope), Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		out.Preview = &p
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, canonical, hash, state, raw, at); e != nil {
		return out, e
	}
	if state == "accepted" {
		if e = r.createSeriesAdaptationParentTx(ctx, tx, scope, p); e != nil {
			return SeriesAdaptationAdmissionV1{}, e
		}
	}
	// Read the actual stored typed receipt, normalizing PostgreSQL JSON values
	// and UTC timestamp representation before the first successful response.
	out, e = scanSeriesAdmission(tx.QueryRow(ctx, `SELECT `+seriesAdmissionColumns+` FROM series_adaptation_admissions WHERE invocation_id=$1`, id))
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return SeriesAdaptationAdmissionV1{}, e
	}
	return out, nil
}
func (r *Repository) createSeriesAdaptationParentTx(ctx context.Context, tx pgx.Tx, scope Scope, p SeriesAdaptationPreviewV1) error {
	id := p.Request.InvocationID
	parent := Run{ID: domain.SeriesAdaptationDerivedIDV1(id, "parent-run", "coordination"), SessionID: domain.SeriesAdaptationDerivedIDV1(id, "session", "coordination"), Scope: scope, Goal: "系列内容适配阶段协调", Modality: "coordination", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: p.Request.Input.Budget.WallTimeSeconds}}
	if e := insertProductionRun(ctx, tx, parent); e != nil {
		return e
	}
	spec := ProductionSpec{DomainProfile: &ProductionDomainProfileV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: id}, Goal: parent.Goal, MaxConcurrent: p.Request.MaxConcurrent, Budget: parent.Budget, Tasks: []ProductionTaskSpec{}}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, parent.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(spec)); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,1,$2,$3,'series-adaptation domain profile')`, id, marshal(spec), scope.ActorID); e != nil {
		return e
	}
	draft := SeriesAdaptationWorkspaceV1{SourceConfirmedDigest: "", MatrixConfirmedDigest: "", Protections: []domain.SeriesProtectionV1{}}
	if _, e := tx.Exec(ctx, `INSERT INTO series_adaptation_invocations(invocation_id,workspace_id,project_id,branch_id,actor_id,plan,definition,dependency_lock,draft) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(p.Plan), marshal(p.DependencyLock.Skill.DomainExecution.SeriesAdaptation), marshal(p.DependencyLock), marshal(draft)); e != nil {
		return e
	}
	for _, v := range p.Plan.Input.Variants {
		if _, e := tx.Exec(ctx, `INSERT INTO series_adaptation_variants(invocation_id,variant_key,spec) VALUES($1,$2,$3)`, id, v.Key, marshal(v)); e != nil {
			return e
		}
	}
	if _, e := tx.Exec(ctx, `INSERT INTO series_adaptation_revisions(invocation_id,revision,snapshot,actor_id) SELECT invocation_id,revision,to_jsonb(n),actor_id FROM series_adaptation_invocations n WHERE invocation_id=$1`, id); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind) VALUES($1,$2,'start')`, id, "orafo-plan-"+id)
	return e
}
