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

func (r *Repository) comicPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in ComicMethodInvocationRequestV1, g *gateway.Gateway) (Run, ComicMethodPreviewV1, error) {
	var run Run
	out := ComicMethodPreviewV1{SchemaVersion: 1, Kind: "comic-structure-preview", Scope: invocationIdentity(scope), Request: in, ProviderOperations: 1}
	if e := in.validate(scope); e != nil {
		return run, out, e
	}
	sel := in.MethodSelection
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, sel.InstallID, scope.WorkspaceID, scope.ProjectID))
	if e != nil {
		return run, out, e
	}
	if install.Status != "enabled" || install.Revision != sel.ExpectedRevision || install.DependencyLockID != sel.DependencyLockID || install.SkillID+"@"+install.SelectedVersion != in.SkillRef {
		return run, out, invocationError("METHOD_SELECTION_CONFLICT", "原漫画方法安装或固定版本已变化")
	}
	lock, e := methodLockTx(ctx, tx, scope, sel.DependencyLockID)
	if e != nil {
		return run, out, e
	}
	skill, e := methodSkillTx(ctx, tx, scope, in.SkillRef, true)
	if e != nil {
		return run, out, e
	}
	if skill.Execution != nil || skill.DomainExecution == nil || skill.DomainExecution.Kind != "comic-structure" || skill.DomainExecution.Validate() != nil || lock.InstallID != install.ID || lock.SkillRef != in.SkillRef || lock.SkillHash != methodSkillHash(skill) || !reflect.DeepEqual(lock.Skill.DomainExecution, skill.DomainExecution) {
		return run, out, invocationError("METHOD_LOCK_INVALID", "原漫画专用合同与安装依赖无法核对")
	}
	if g == nil {
		return run, out, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "文字服务尚不可核对")
	}
	live, issues := methodDependencies(skill, g)
	if len(issues) > 0 || live.Digest != lock.Digest {
		return run, out, invocationError("METHOD_CONFIGURATION_CONFLICT", "文字服务与原安装不同")
	}
	_, config, e := g.DomainMethodConfiguration("text.generate")
	if e != nil {
		return run, out, e
	}
	source, e := data.ResolveComicMethodSourceTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, in.Input.Source)
	if e != nil {
		return run, out, runtimeDomainError(e)
	}
	run = comicChildRun(ComicMethodSelectionV1{SchemaVersion: 1, Scope: invocationIdentity(scope), Request: in, Source: source, DependencyLock: lock, ConfigurationID: config})
	if e = validateComicMethodRun(run); e != nil {
		return run, out, e
	}
	render, e := compileComicMethodPrompt(*run.ComicMethodStructure)
	if e != nil {
		return run, out, e
	}
	out.RunID = run.ID
	out.ParentRunID = domain.ComicMethodID(in.InvocationID, "parent-run")
	out.Selection = *run.ComicMethodStructure
	out.Render = render
	out.Digest = textRevisionHash(out)
	return run, out, nil
}
func (r *Repository) PreviewComicMethodInvocation(ctx context.Context, scope Scope, in ComicMethodInvocationRequestV1, g *gateway.Gateway) (ComicMethodPreviewV1, error) {
	var out ComicMethodPreviewV1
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
	_, out, e = r.comicPreviewTx(ctx, tx, scope, in, g)
	return out, e
}

const comicAdmissionColumns = `invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at`

func scanComicAdmission(row rowScanner) (ComicMethodAdmissionV1, error) {
	var out ComicMethodAdmissionV1
	var id, c, h, state string
	var scope SkillInvocationScopeV1
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &c, &h, &state, &raw, &at); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "comic-structure-admission" || out.State != state || out.Scope != scope || out.InvocationID != id || out.Request == nil || out.Request.Request.InvocationID != id || out.CanonicalRequest != c || out.RequestHash != h || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, invocationError("COMIC_RECORD_UNVERIFIABLE", "原漫画受理回执身份无效")
	}
	canonical, hash := invocationCanonical(invocationScope(scope), *out.Request)
	if canonical != c || hash != h {
		return out, invocationError("COMIC_RECORD_UNVERIFIABLE", "原受理完整请求不能核对")
	}
	if state == "accepted" {
		if out.Preview == nil || out.Preview.Digest != out.Request.ExpectedPreviewDigest || out.Preview.Scope != scope || !reflect.DeepEqual(out.Preview.Request, out.Request.Request) {
			return out, invocationError("COMIC_RECORD_UNVERIFIABLE", "原预览证明缺失")
		}
		copy := *out.Preview
		copy.Digest = ""
		if textRevisionHash(copy) != out.Preview.Digest {
			return out, invocationError("COMIC_RECORD_UNVERIFIABLE", "原完整预览摘要不同")
		}
	} else if state != "rejected" || out.Preview != nil {
		return out, invocationError("COMIC_RECORD_UNVERIFIABLE", "原拒绝回执不完整")
	}
	return out, nil
}
func comicAdmissionDurable(code string) bool {
	switch code {
	case "METHOD_SELECTION_CONFLICT", "METHOD_LOCK_INVALID", "METHOD_CONFIGURATION_CONFLICT", "METHOD_VERSION_REVOKED", "COMIC_SOURCE_CHANGED", "COMIC_SOURCE_INVALID", "COMIC_METHOD_CHANGED", "COMIC_METHOD_INVALID":
		return true
	}
	return false
}
func (r *Repository) CreateComicMethodInvocation(ctx context.Context, scope Scope, in CreateComicMethodInvocationV1, g *gateway.Gateway) (ComicMethodAdmissionV1, error) {
	var out ComicMethodAdmissionV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("COMIC_METHOD_INVALID", "需要先核对完整来源、目标与一次预算预览")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	id := in.Request.InvocationID
	c, h := invocationCanonical(scope, in)
	if e = researchAdmissionLock(ctx, tx, scope, id); e != nil {
		return out, e
	}
	old, e := scanComicAdmission(tx.QueryRow(ctx, `SELECT `+comicAdmissionColumns+` FROM comic_method_admissions WHERE invocation_id=$1`, id))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != c || old.RequestHash != h {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原漫画身份不能替换完整请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id::text=$1)`, id).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("IDEMPOTENCY_CONFLICT", "原身份已属其他方法")
	}
	run, preview, cause := r.comicPreviewTx(ctx, tx, scope, in.Request, g)
	if cause == nil && preview.Digest != in.ExpectedPreviewDigest {
		cause = invocationError("COMIC_METHOD_CHANGED", "原来源、安装或预算预览已变化")
	}
	state, code, msg := "accepted", "COMIC_METHOD_ACCEPTED", "原六格结构提案已受理；候选等待作者改稿与独立核对，画面尚待制作"
	if cause != nil {
		var re *RuntimeError
		if !errors.As(runtimeDomainError(cause), &re) || !comicAdmissionDurable(re.Code) {
			return out, cause
		}
		state, code, msg = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = ComicMethodAdmissionV1{SchemaVersion: 1, Kind: "comic-structure-admission", State: state, Scope: invocationIdentity(scope), InvocationID: id, Request: &in, CanonicalRequest: c, RequestHash: h, Code: code, Message: msg, RecordedAt: &at}
	if state == "accepted" {
		out.Preview = &preview
	}
	if _, e = tx.Exec(ctx, `INSERT INTO comic_method_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, c, h, state, marshal(out), at); e != nil {
		return out, e
	}
	if state == "accepted" {
		parent := Run{ID: preview.ParentRunID, SessionID: domain.ComicMethodID(id, "parent-session"), Scope: scope, Goal: "六格结构提案与作者核对；未绘制", Modality: "coordination", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: in.Request.Input.MaxDurationSeconds}}
		if e = insertProductionRun(ctx, tx, parent); e != nil {
			return out, e
		}
		if e = insertProductionRun(ctx, tx, run); e != nil {
			return out, e
		}
		spec := ProductionSpec{DomainProfile: &ProductionDomainProfileV1{SchemaVersion: 1, Kind: domain.ComicMethodProfileV1, InvocationID: id}, Goal: parent.Goal, MaxConcurrent: 1, Budget: parent.Budget, Tasks: []ProductionTaskSpec{}}
		if _, e = tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec)VALUES($1,$2,$3,$4,$5,$6,$7)`, id, parent.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(spec)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason)VALUES($1,1,$2,$3,'comic-structure domain profile')`, id, marshal(spec), scope.ActorID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO comic_method_invocations(invocation_id,run_id,frozen,command_id)VALUES($1,$2,$3,$4)`, id, run.ID, marshal(preview.Selection), domain.ComicMethodID(id, "adopt-command")); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind)VALUES($1,$2,'start')`, id, "orafo-plan-"+id); e != nil {
			return out, e
		}
	}
	out, e = scanComicAdmission(tx.QueryRow(ctx, `SELECT `+comicAdmissionColumns+` FROM comic_method_admissions WHERE invocation_id=$1`, id))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) ComicMethodAdmission(ctx context.Context, scope Scope, id string) (ComicMethodAdmissionV1, error) {
	out := ComicMethodAdmissionV1{SchemaVersion: 1, Kind: "comic-structure-admission", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, Code: "COMIC_RECORD_UNAVAILABLE", Message: "当前未读到原受理；不能据此变更身份或自动重发"}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("COMIC_METHOD_INVALID", "原身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	v, e := scanComicAdmission(tx.QueryRow(ctx, `SELECT `+comicAdmissionColumns+` FROM comic_method_admissions WHERE invocation_id=$1`, id))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if v.Scope != invocationIdentity(scope) {
			return out, pgx.ErrNoRows
		}
		out = v
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return ComicMethodAdmissionV1{}, e
	}
	return out, nil
}
func lockComicMethodAttempt(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateComicMethodRun(run); e != nil {
		return e
	}
	s := run.ComicMethodStructure
	id := s.Request.InvocationID
	p, e := lockProduction(ctx, tx, id)
	if e != nil {
		return e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.ComicMethodProfileV1 || p.ID != p.DomainProfile.InvocationID || invocationIdentity(p.Scope) != s.Scope || p.Control != "" {
		return invocationError("COMIC_MODEL_STOPPED", "原漫画父计划范围或控制已变化")
	}
	if e = researchAdmissionLock(ctx, tx, run.Scope, id); e != nil {
		return e
	}
	var frozen []byte
	var allowed bool
	if e = tx.QueryRow(ctx, `SELECT frozen,control='' AND adopted_result IS NULL AND now()<created_at+make_interval(secs=>(frozen#>>'{request,input,maxDurationSeconds}')::integer) FROM comic_method_invocations WHERE invocation_id=$1 AND run_id=$2`, id, run.ID).Scan(&frozen, &allowed); e != nil {
		return e
	}
	if !allowed || !reflect.DeepEqual(marshalJSONNormalized(frozen), marshalJSONNormalized(marshal(s))) {
		return invocationError("COMIC_MODEL_STOPPED", "原固定输入、期限或作者控制不同")
	}
	source, e := data.ResolveComicMethodSourceTx(ctx, tx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, run.Scope.ProjectID, run.Scope.BranchID, s.Request.Input.Source)
	if e != nil {
		return runtimeDomainError(e)
	}
	if !reflect.DeepEqual(source, s.Source) {
		return invocationError("COMIC_SOURCE_CHANGED", "原故事已变化")
	}
	lock, e := methodLockTx(ctx, tx, run.Scope, s.DependencyLock.ID)
	if e != nil {
		return e
	}
	skill, e := methodSkillTx(ctx, tx, run.Scope, s.Request.SkillRef, true)
	if e != nil {
		return e
	}
	var enabled bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND status='enabled' AND revision=$4 AND dependency_lock_id=$5)`, s.Request.MethodSelection.InstallID, s.Scope.WorkspaceID, s.Scope.ProjectID, s.Request.MethodSelection.ExpectedRevision, s.DependencyLock.ID).Scan(&enabled); e != nil {
		return e
	}
	if !enabled || !reflect.DeepEqual(lock, s.DependencyLock) || methodSkillHash(skill) != s.DependencyLock.SkillHash {
		return invocationError("METHOD_SELECTION_CONFLICT", "原方法安装、版本或依赖锁变化")
	}
	return nil
}
func marshalJSONNormalized(b []byte) any { var v any; _ = json.Unmarshal(b, &v); return v }
func (a *Activities) checkComicMethodConfiguration(run Run) error {
	if e := validateComicMethodRun(run); e != nil {
		return e
	}
	if a.Gateway == nil {
		return invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "文字服务尚不可核对")
	}
	_, c, e := a.Gateway.DomainMethodConfiguration("text.generate")
	if e != nil {
		return e
	}
	if c != run.ComicMethodStructure.ConfigurationID {
		return invocationError("METHOD_CONFIGURATION_CONFLICT", "实际文字服务与原提案配置不同")
	}
	return nil
}
