package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"io"
	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

func productVisualRenderCanonical(scope Scope, in ProductVisualRenderAdmissionV1) string {
	return string(marshal(struct {
		Scope   domain.ProductVisualScopeV1    `json:"scope"`
		Request ProductVisualRenderAdmissionV1 `json:"request"`
	}{domain.ProductVisualScopeV1{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID}, in}))
}
func readProductVisualRenderBinding(ctx context.Context, q branchQuery, scope Scope, planID string) (productVisualRenderBinding, string, error) {
	var out productVisualRenderBinding
	var raw []byte
	var canonical, requestHash, bindingHash, workspace, project, branch, actor, task, run string
	var generation int
	e := q.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,branch_id::text,actor_id::text,task_id,run_id,generation,canonical_request,request_hash,binding,binding_hash FROM product_visual_render_bindings WHERE plan_id=$1`, planID).Scan(&workspace, &project, &branch, &actor, &task, &run, &generation, &canonical, &requestHash, &raw, &bindingHash)
	if e != nil {
		return out, "", e
	}
	if workspace != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID || actor != scope.ActorID {
		return out, "", pgx.ErrNoRows
	}
	if json.Unmarshal(raw, &out) != nil {
		return out, "", productVisualLocalError("原固定渲染记录不可核验")
	}
	pin := out.Digest
	out.Digest = ""
	actual := domain.ProductVisualHash(out)
	out.Digest = pin
	if out.SchemaVersion != 1 || pin != actual || pin != bindingHash || imageHash([]byte(canonical)) != requestHash || canonical != productVisualRenderCanonical(scope, out.Admission) || out.Admission.PlanID != planID || out.TaskID != task || out.RunID != run || out.Generation != generation || generation != 1 || out.Scope != (domain.ProductVisualScopeV1{WorkspaceID: workspace, ProjectID: project, BranchID: branch, ActorID: actor}) || out.Source.Scope != out.Scope {
		return out, "", productVisualLocalError("原固定渲染绑定身份或摘要不一致")
	}
	return out, canonical, nil
}

// Admit creates a single local-only task from actual stored design/source. This
// server capability has no HTTP registration and is not a generic recipe grant.
func (s *ProductVisualLocal) Admit(ctx context.Context, scope Scope, in ProductVisualRenderAdmissionV1) (ProductionPlan, error) {
	var out ProductionPlan
	if !domain.ValidID(in.PlanID) || !domain.ValidID(in.Design.EntityID) || in.Design.Revision < 1 || !domain.ValidID(in.ProductLayerID) || !domain.ValidSHA256(in.ExpectedSourceDigest) || !domain.ValidSHA256(in.ExpectedPlanDigest) || !domain.ValidSHA256(in.ProfileDigest) || in.Input.Source.BranchID != scope.BranchID {
		return out, productVisualLocalError("固定渲染准入身份或摘要无效")
	}
	profile, e := s.ready(ctx)
	if e != nil {
		return out, e
	}
	if profile.Digest != in.ProfileDigest {
		return out, productVisualLocalError("固定渲染环境已变化")
	}
	canonical := productVisualRenderCanonical(scope, in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+in.PlanID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	prior, old, e := readProductVisualRenderBinding(ctx, tx, scope, in.PlanID)
	if e == nil {
		if old != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原渲染身份已绑定另一份请求")
		}
		if e = tx.Rollback(ctx); e != nil {
			return out, e
		}
		return s.Repo.Production(ctx, prior.Admission.PlanID)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_plans WHERE id=$1)`, in.PlanID).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, productVisualLocalError("原计划身份已被其他制作使用")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	// Same transaction gate as future dispatch. The initial preview is only a
	// proposal; source content is re-read while original authoring locks are held.
	source, e := s.Store.PreviewProductVisualSource(ctx, p, scope.ProjectID, in.Input.Source, s.Assets.VerifyProductVisualAsset)
	if e != nil {
		return out, e
	}
	if source.Digest != in.ExpectedSourceDigest {
		return out, productVisualLocalError("商品来源已变化")
	}
	if e = data.ValidateProductVisualSourceTx(ctx, tx, p, source, s.Assets.VerifyProductVisualAsset); e != nil {
		return out, e
	}
	plan, e := domain.CompileProductVisualPlanV1(source, in.Input)
	if e != nil {
		return out, e
	}
	if plan.Digest != in.ExpectedPlanDigest {
		return out, productVisualLocalError("原商品计划已变化")
	}
	out, e = s.admitProductVisualRenderTx(ctx, tx, scope, in, source, plan, profile, nil, nil, "")
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return s.Repo.Production(ctx, out.ID)
}

// Internal shared factory: no HTTP caller can provide method or asset proofs.
// The caller holds the actual method parent (if any), child plan and authority.
func (s *ProductVisualLocal) admitProductVisualRenderTx(ctx context.Context, tx pgx.Tx, scope Scope, in ProductVisualRenderAdmissionV1, source domain.FrozenProductVisualSourceV1, plan domain.ProductVisualPlanV1, profile artboard.Profile, method *productVisualMethodRenderParent, background *domain.ProductVisualImageV1, backgroundLayer string) (ProductionPlan, error) {
	var out ProductionPlan
	canonical := productVisualRenderCanonical(scope, in)
	budget := Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: in.Input.Budget.MaxDurationSeconds}
	if e := budget.Validate(); e != nil {
		return out, e
	}
	spec := ProductionTaskSpec{LocalID: "fixed-artboard", RoleID: "product_visual_renderer", RoleRevision: 1, Recipe: productVisualRenderRecipe, TargetObjectID: in.Design.EntityID, Goal: "按已保存图层和固定商品原件生成本地PNG候选；不采用、不完成审看", DependsOn: []string{}, RequiresReview: true, Budget: budget}
	saved, e := s.Repo.freezeProduction(ctx, tx, scope, spec)
	if e != nil {
		return out, e
	}
	req, images, e := s.compileSavedDesignWithBackground(ctx, in, source, plan, saved, profile, background, backgroundLayer)
	if e != nil {
		return out, e
	}
	// This private factory constructs the complete bounded spec. Public
	// ProductionSpec.Validate still rejects this role/recipe.
	scope.ObjectIDs = []string{in.Design.EntityID}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = false
	out, e = s.Repo.createProductionTx(ctx, tx, in.PlanID, scope, ProductionSpec{Goal: spec.Goal, MaxConcurrent: 1, Budget: budget, Tasks: []ProductionTaskSpec{spec}})
	if e != nil {
		return out, e
	}
	task := out.Tasks[0]
	bound := productVisualRenderBinding{SchemaVersion: 1, Scope: source.Scope, Admission: in, Method: method, Source: source, Plan: plan, TaskID: task.ID, RunID: task.RunID, Generation: task.Generation, SavedDesignSHA256: domain.ProductVisualHash(saved.Properties), RequestJSON: string(marshal(req)), Images: images}
	bound.Digest = domain.ProductVisualHash(bound)
	_, e = tx.Exec(ctx, `INSERT INTO product_visual_render_bindings(plan_id,task_id,run_id,generation,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,binding,binding_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, in.PlanID, task.ID, task.RunID, task.Generation, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, canonical, imageHash([]byte(canonical)), marshal(bound), bound.Digest)
	if e != nil {
		return out, e
	}
	return out, nil
}

func (s *ProductVisualLocal) validateBindingTx(ctx context.Context, tx pgx.Tx, scope Scope, b productVisualRenderBinding) error {
	if e := s.validateMethodRenderBindingTx(ctx, tx, scope, b); e != nil {
		return e
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	if e := data.ValidateProductVisualSourceTx(ctx, tx, p, b.Source, s.Assets.VerifyProductVisualAsset); e != nil {
		return e
	}
	spec := ProductionTaskSpec{TargetObjectID: b.Admission.Design.EntityID}
	saved, e := s.Repo.freezeProduction(ctx, tx, scope, spec)
	if e != nil {
		return e
	}
	if saved.ObjectRevision != b.Admission.Design.Revision || saved.Type != "design" || domain.ProductVisualHash(saved.Properties) != b.SavedDesignSHA256 {
		return productVisualLocalError("已保存的设计版本已变化")
	}
	return nil
}

func (s *ProductVisualLocal) loadRequest(ctx context.Context, scope Scope, b productVisualRenderBinding) (artboard.Request, error) {
	var out artboard.Request
	if json.Unmarshal([]byte(b.RequestJSON), &out) != nil {
		return out, productVisualLocalError("原渲染输入不可核验")
	}
	if out.RenderID != b.Admission.PlanID || out.ProfileDigest != b.Admission.ProfileDigest || len(out.Images) != 0 {
		return out, productVisualLocalError("原渲染输入身份不一致")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	for _, item := range b.Images {
		a := item.Original
		file, e := s.Assets.Resolve(ctx, p, a.AssetID)
		if e != nil {
			return out, e
		}
		if a.Bytes < 1 || a.Bytes > 100*1024*1024 {
			return out, productVisualLocalError("原件大小超出固定渲染范围")
		}
		input, e := os.Open(file)
		if e != nil {
			return out, e
		}
		info, e := input.Stat()
		if e != nil || !info.Mode().IsRegular() || info.Size() != a.Bytes {
			input.Close()
			return out, productVisualLocalError("原件文件大小或类型已变化")
		}
		raw, e := io.ReadAll(io.LimitReader(input, a.Bytes+1))
		input.Close()
		if e != nil {
			return out, e
		}
		if int64(len(raw)) != a.Bytes || imageHash(raw) != a.SHA256 {
			return out, productVisualLocalError("原件字节已变化")
		}
		out.Images = append(out.Images, artboard.Image{AssetID: a.AssetID, SHA256: a.SHA256, MIMEType: a.MIMEType, Width: a.Width, Height: a.Height, Orientation: a.Orientation, Bytes: raw})
	}
	return out, ctx.Err()
}
