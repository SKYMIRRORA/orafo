package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
)

type productVisualVerifierContext struct{}

func withProductVisualVerifier(ctx context.Context, verify data.ProductVisualAssetVerifier) context.Context {
	return context.WithValue(ctx, productVisualVerifierContext{}, verify)
}
func productVisualVerifier(ctx context.Context) data.ProductVisualAssetVerifier {
	v, _ := ctx.Value(productVisualVerifierContext{}).(data.ProductVisualAssetVerifier)
	return v
}

func productVisualMethodLiveTx(ctx context.Context, tx pgx.Tx, scope Scope, id string, g *gateway.Gateway) error {
	var raw []byte
	var enabled, within bool
	var control string
	e := tx.QueryRow(ctx, `SELECT i.dependency_lock,p.control,EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.workspace_id=$2 AND s.project_id=$3 AND s.status='enabled' AND s.dependency_lock_id=i.dependency_lock->>'id'),now()<i.created_at+make_interval(secs=>(i.input->'budget'->>'maxDurationSeconds')::integer) FROM product_visual_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1`, id, scope.WorkspaceID, scope.ProjectID).Scan(&raw, &control, &enabled, &within)
	if e != nil {
		return e
	}
	if control != "" {
		return invocationError("PRODUCT_VISUAL_CONTROL_PENDING", "原计划暂停或停止仍在生效")
	}
	if !enabled {
		return invocationError("METHOD_SELECTION_CONFLICT", "原安装不可执行")
	}
	if !within {
		return invocationError("PRODUCT_VISUAL_BUDGET_EXCEEDED", "原计划时限已到，保留原结果")
	}
	var pin MethodDependencyLock
	if e = json.Unmarshal(raw, &pin); e != nil {
		return e
	}
	original, e := methodLockTx(ctx, tx, scope, pin.ID)
	if e != nil {
		return e
	}
	skill, e := methodSkillTx(ctx, tx, scope, pin.SkillRef, true)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(original, pin) || skill.DomainExecution == nil || skill.DomainExecution.Kind != "product-visual" || skill.DomainExecution.ProductVisual == nil || methodSkillHash(skill) != pin.SkillHash {
		return invocationError("METHOD_LOCK_INVALID", "原商品方法内容无法核对")
	}
	if g != nil {
		live, issues := methodDependencies(skill, g)
		if len(issues) > 0 || live.Digest != pin.Digest {
			return invocationError("METHOD_CONFIGURATION_CONFLICT", "当前服务与原依赖不一致")
		}
	}
	return nil
}
func lockProductVisualBackground(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateProductVisualBackgroundRun(run); e != nil {
		return e
	}
	f := run.ProductVisualBackground
	p, e := lockProduction(ctx, tx, f.InvocationID)
	if e != nil {
		return e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.ProductVisualMethodProfileV1 || p.DomainProfile.InvocationID != p.ID || invocationIdentity(p.Scope) != invocationIdentity(run.Scope) {
		return invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原制作计划与背景范围不一致")
	}
	if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return e
	}
	if e = validateBranch(ctx, tx, run.Scope, true); e != nil {
		return e
	}
	if e = productVisualMethodLiveTx(ctx, tx, run.Scope, f.InvocationID, nil); e != nil {
		return e
	}
	var matches bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_backgrounds b JOIN product_visual_method_invocations i ON i.invocation_id=b.invocation_id WHERE b.invocation_id=$1 AND b.item_id=$2 AND b.generation=$3 AND b.operation_id=$4 AND b.run_id=$5 AND b.state IN('queued','running') AND b.request=$6::jsonb AND i.frozen_source=$7::jsonb AND i.frozen_plan=$8::jsonb AND NOT EXISTS(SELECT 1 FROM product_visual_method_backgrounds n WHERE n.invocation_id=b.invocation_id AND n.item_id=b.item_id AND n.generation>b.generation))`, f.InvocationID, f.DirectionID, f.Generation, f.OperationID, run.ID, marshal(f), marshal(f.Source), marshal(f.Plan)).Scan(&matches)
	if e != nil {
		return e
	}
	if !matches {
		return invocationError("PRODUCT_VISUAL_IMAGE_CONFLICT", "原方向、代次或来源已变化")
	}
	return runtimeDomainError(data.ValidateProductVisualSourceTx(ctx, tx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, f.Source, productVisualVerifier(ctx)))
}
func (a *Activities) checkProductVisualBackground(ctx context.Context, run Run) error {
	if e := validateProductVisualBackgroundRun(run); e != nil {
		return e
	}
	if a.Gateway == nil {
		return invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "图片服务暂不可用")
	}
	_, configuration, e := a.Gateway.MethodConfiguration("image.generate")
	if e != nil {
		return e
	}
	if configuration != run.ProductVisualBackground.ConfigurationID {
		return invocationError("METHOD_CONFIGURATION_CONFLICT", "当前服务与原背景固定配置不一致")
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	return lockProductVisualBackground(a.Repo.characterMethodSourceContext(ctx), tx, run)
}
func validateProductVisualBackgroundAttempt(run Run, a Attempt) error {
	if e := validateProductVisualBackgroundRun(run); e != nil {
		return e
	}
	render, request, e := compileProductVisualBackground(*run.ProductVisualBackground)
	if e != nil {
		return e
	}
	if a.Step != 1 || a.RunID != run.ID || a.OperationID != request.OperationID || a.MethodConfigurationID != run.ProductVisualBackground.ConfigurationID || !reflect.DeepEqual(a.Render, render) || string(marshal(a.Request)) != string(marshal(request)) {
		return invocationError("PRODUCT_VISUAL_IMAGE_INVALID", "实际派发必须与原背景完整画面请求相同；未附加原件或运行规则")
	}
	return nil
}
