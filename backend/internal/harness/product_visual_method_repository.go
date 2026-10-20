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

func productVisualMethodLock(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func (s *ProductVisualLocal) productVisualMethodPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in ProductVisualInvocationRequestV1, g *gateway.Gateway) (ProductVisualInvocationPreviewV1, error) {
	out := ProductVisualInvocationPreviewV1{SchemaVersion: 1, Kind: "product-visual-method-preview", Scope: invocationIdentity(scope), Request: in}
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
	if skill.Execution != nil || skill.DomainExecution == nil || skill.DomainExecution.Kind != "product-visual" || skill.DomainExecution.ProductVisual == nil {
		return out, invocationError("PRODUCT_VISUAL_METHOD_INVALID", "所选方法没有对应的商品视觉执行合同")
	}
	if e = skill.DomainExecution.Validate(); e != nil {
		return out, runtimeDomainError(e)
	}
	if lock.InstallID != install.ID || lock.SkillRef != in.SkillRef || lock.SkillHash != methodSkillHash(skill) || !reflect.DeepEqual(lock.Skill.DomainExecution, skill.DomainExecution) {
		return out, invocationError("METHOD_LOCK_INVALID", "原商品方法内容无法完整核对")
	}
	if g == nil {
		return out, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "制作服务核对暂不可用")
	}
	live, problems := methodDependencies(skill, g)
	if len(problems) > 0 || live.Digest != lock.Digest {
		return out, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际服务与原安装依赖不一致")
	}
	profile, e := s.ready(ctx)
	if e != nil {
		return out, invocationError("PRODUCT_VISUAL_METHOD_UNAVAILABLE", "实际固定画板环境暂不可用")
	}
	if profile.Digest != skill.DomainExecution.ProductVisual.RendererProfileDigest {
		return out, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际画板环境与所选方法固定版本不一致")
	}
	source, e := data.ResolveProductVisualSourceTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, in.Input.Source, s.Assets.VerifyProductVisualAsset)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	plan, e := domain.CompileProductVisualPlanV1(source, in.Input)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	out.Source = source
	out.RendererProfileDigest = profile.Digest
	out.DependencyLock = lock
	out.Plan = plan
	out.Digest = imageHash(marshal(out))
	return out, nil
}
func (s *ProductVisualLocal) PreviewProductVisualInvocation(ctx context.Context, scope Scope, in ProductVisualInvocationRequestV1, g *gateway.Gateway) (ProductVisualInvocationPreviewV1, error) {
	if e := in.validate(scope); e != nil {
		return ProductVisualInvocationPreviewV1{}, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return ProductVisualInvocationPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = productVisualMethodLock(ctx, tx, in.InvocationID); e != nil {
		return ProductVisualInvocationPreviewV1{}, e
	}
	return s.productVisualMethodPreviewTx(ctx, tx, scope, in, g)
}

const productVisualMethodAdmissionColumns = `invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at`

func scanProductVisualAdmission(row rowScanner) (ProductVisualInvocationReceiptV1, error) {
	var v ProductVisualInvocationReceiptV1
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
	if v.SchemaVersion != 1 || v.Kind != "product-visual-method-admission" || v.InvocationID != id || v.Scope != scope || v.State != state || v.Request == nil || v.Request.Request.InvocationID != id || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.CanonicalRequest != canonical || v.RequestHash != hash {
		return ProductVisualInvocationReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原商品方法受理身份不完整")
	}
	c, h := invocationCanonical(invocationScope(scope), *v.Request)
	if c != canonical || h != hash {
		return ProductVisualInvocationReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原受理请求内容无法核对")
	}
	if state == "accepted" {
		if v.Code != "PRODUCT_VISUAL_METHOD_ACCEPTED" || v.Preview == nil || v.Preview.Scope != scope || !reflect.DeepEqual(v.Preview.Request, v.Request.Request) || v.Preview.Digest != v.Request.ExpectedPreviewDigest {
			return ProductVisualInvocationReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原受理计划证明不完整")
		}
		cp := *v.Preview
		cp.Digest = ""
		if imageHash(marshal(cp)) != v.Preview.Digest {
			return ProductVisualInvocationReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原受理计划摘要不一致")
		}
	} else if state != "rejected" || v.Preview != nil || !productVisualMethodDurableCode(v.Code) {
		return ProductVisualInvocationReceiptV1{}, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原受理拒绝记录无效")
	}
	return v, nil
}

// Capability/DB/renderer I/O failures are never permanent semantic rejections.
func productVisualMethodDurableCode(code string) bool {
	switch code {
	case "PRODUCT_VISUAL_METHOD_INVALID", "PRODUCT_VISUAL_METHOD_SOURCE_CHANGED", "PRODUCT_VISUAL_SOURCE_CHANGED", "PRODUCT_VISUAL_SOURCE_INVALID", "PRODUCT_VISUAL_INVALID", "METHOD_SELECTION_CONFLICT", "METHOD_LOCK_INVALID":
		return true
	}
	return false
}
func (s *ProductVisualLocal) ProductVisualAdmission(ctx context.Context, scope Scope, id string) (ProductVisualInvocationReceiptV1, error) {
	out := ProductVisualInvocationReceiptV1{SchemaVersion: 1, Kind: "product-visual-method-admission", State: "not_found", InvocationID: id, Scope: invocationIdentity(scope), Code: "PRODUCT_VISUAL_METHOD_RECORD_UNAVAILABLE", Message: "当前可见快照没有原受理记录；保留原请求，仅在明确重试时使用原身份"}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("PRODUCT_VISUAL_METHOD_INVALID", "原方法身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	v, e := scanProductVisualAdmission(tx.QueryRow(ctx, `SELECT `+productVisualMethodAdmissionColumns+` FROM product_visual_method_admissions WHERE invocation_id=$1`, id))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if v.Scope != invocationIdentity(scope) {
			return out, pgx.ErrNoRows
		}
		out = v
	}
	if e = readStoryOutlineAuthority(ctx, s.Repo.Pool, scope, false); e != nil {
		return ProductVisualInvocationReceiptV1{}, e
	}
	return out, nil
}
func (s *ProductVisualLocal) CreateProductVisualInvocation(ctx context.Context, scope Scope, in CreateProductVisualInvocationV1, g *gateway.Gateway) (ProductVisualInvocationReceiptV1, error) {
	var out ProductVisualInvocationReceiptV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("PRODUCT_VISUAL_METHOD_INVALID", "请先核对本次完整来源、视图与预算计划")
	}
	canonical, hash := invocationCanonical(scope, in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	id := in.Request.InvocationID
	if e = productVisualMethodLock(ctx, tx, id); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	old, e := scanProductVisualAdmission(tx.QueryRow(ctx, `SELECT `+productVisualMethodAdmissionColumns+` FROM product_visual_method_admissions WHERE invocation_id=$1`, id))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("PRODUCT_VISUAL_METHOD_ID_CONFLICT", "同一方法身份必须保留原范围与完整请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1)`, id).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("PRODUCT_VISUAL_METHOD_ID_CONFLICT", "原身份已经有其他方法或制作计划")
	}
	preview, e := s.productVisualMethodPreviewTx(ctx, tx, scope, in.Request, g)
	if e == nil && preview.Digest != in.ExpectedPreviewDigest {
		e = invocationError("PRODUCT_VISUAL_METHOD_SOURCE_CHANGED", "核对后的来源、安装或完整预算计划已经变化")
	}
	state, code, message := "accepted", "PRODUCT_VISUAL_METHOD_ACCEPTED", "商品视觉方法已受理；各阶段仍需实际制作和人工检查"
	if e != nil {
		var re *RuntimeError
		if !errors.As(e, &re) || !productVisualMethodDurableCode(re.Code) {
			return out, e
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	out = ProductVisualInvocationReceiptV1{SchemaVersion: 1, Kind: "product-visual-method-admission", State: state, InvocationID: id, Scope: invocationIdentity(scope), Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		out.Preview = &preview
	}
	if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, canonical, hash, state, marshal(out), at); e != nil {
		return ProductVisualInvocationReceiptV1{}, e
	}
	if state == "accepted" {
		if e = s.createProductVisualMethodParentTx(ctx, tx, scope, preview); e != nil {
			return ProductVisualInvocationReceiptV1{}, e
		}
	}
	// Return the exact durable projection, including JSON and timestamp forms,
	// so POST and an original GET cannot disagree across runtime platforms.
	out, e = scanProductVisualAdmission(tx.QueryRow(ctx, `SELECT `+productVisualMethodAdmissionColumns+` FROM product_visual_method_admissions WHERE invocation_id=$1`, id))
	if e != nil {
		return ProductVisualInvocationReceiptV1{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return ProductVisualInvocationReceiptV1{}, e
	}
	return out, nil
}
func (s *ProductVisualLocal) createProductVisualMethodParentTx(ctx context.Context, tx pgx.Tx, scope Scope, p ProductVisualInvocationPreviewV1) error {
	id := p.Request.InvocationID
	parent := Run{ID: domain.ProductVisualDerivedID(id, "parent-run", "coordination"), SessionID: domain.ProductVisualDerivedID(id, "session", "coordination"), Scope: scope, Goal: "商品视觉阶段协调", Modality: "coordination", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: p.Request.Input.Budget.MaxDurationSeconds}}
	if e := insertProductionRun(ctx, tx, parent); e != nil {
		return e
	}
	spec := ProductionSpec{DomainProfile: &ProductionDomainProfileV1{SchemaVersion: 1, Kind: domain.ProductVisualMethodProfileV1, InvocationID: id}, Goal: parent.Goal, MaxConcurrent: 1, Budget: parent.Budget, Tasks: []ProductionTaskSpec{}}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, parent.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(spec)); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,1,$2,$3,'product-visual domain profile')`, id, marshal(spec), scope.ActorID); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO product_visual_method_invocations(invocation_id,workspace_id,project_id,branch_id,actor_id,input,frozen_source,frozen_plan,dependency_lock,renderer_profile_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(p.Request.Input), marshal(p.Source), marshal(p.Plan), marshal(p.DependencyLock), p.RendererProfileDigest); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind) VALUES($1,$2,'start')`, id, "orafo-plan-"+id)
	return e
}
