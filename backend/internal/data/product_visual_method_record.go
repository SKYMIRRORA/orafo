package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type ProductVisualMethodRecordV1 struct {
	InvocationID          string                             `json:"invocationId"`
	Revision              int64                              `json:"revision"`
	Source                domain.FrozenProductVisualSourceV1 `json:"source"`
	Plan                  domain.ProductVisualPlanV1         `json:"plan"`
	RendererProfileDigest string                             `json:"rendererProfileDigest"`
	SelectedBackground    *domain.ProductVisualCandidateV1   `json:"selectedBackground,omitempty"`
}

func productVisualMethodConflict(message string) error {
	return domain.E("product_visual_method_conflict", message)
}
func productVisualMethodUnverifiable(message string) error {
	return domain.E("product_visual_method_unverifiable", message)
}
func lockProductVisualMethod(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}

// Callers take the Production parent first. Current authoring authority and the
// original project lock follow it; no path obtains a Run before these locks.
func ProductVisualMethodAuthorityTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, write bool) error {
	if p.TokenScope == "read" && write {
		return domain.E("forbidden", "此身份只有读取权限")
	}
	var role, status string
	query := `SELECT p.status FROM projects p JOIN branches b ON b.project_id=p.id WHERE p.id=$1 AND p.workspace_id=$2 AND b.id=$3`
	if write {
		query += ` FOR UPDATE OF p`
	}
	if e := tx.QueryRow(ctx, query, project, p.WorkspaceID, branch).Scan(&status); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return domain.E("not_found", "项目或分支不可读取")
		}
		return e
	}
	query = `SELECT role FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL`
	if write {
		query += ` FOR SHARE`
	}
	if e := tx.QueryRow(ctx, query, p.UserID, p.WorkspaceID).Scan(&role); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return domain.E("forbidden", "原成员权限已撤销")
		}
		return e
	}
	if write && (!editRole(role) || status == "archived") {
		return domain.E("forbidden", "当前身份不能修改此项目")
	}
	return nil
}

// Reads immutable source/plan from the method record, and verifies their exact
// typed digest and parent scope. This alone grants neither execution nor writing.
func ProductVisualMethodRecordTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string) (ProductVisualMethodRecordV1, error) {
	var v ProductVisualMethodRecordV1
	var source, plan, input, selected, spec []byte
	var workspace, actualProject, actualBranch, actor string
	e := tx.QueryRow(ctx, `SELECT i.invocation_id,i.revision,i.frozen_source,i.frozen_plan,i.input,i.renderer_profile_digest,i.selected_background,p.workspace_id::text,p.project_id::text,p.branch_id::text,p.actor_id::text,p.spec FROM product_visual_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1 AND i.workspace_id::text=p.workspace_id AND i.project_id::text=p.project_id AND i.branch_id::text=p.branch_id AND i.actor_id::text=p.actor_id`, id).Scan(&v.InvocationID, &v.Revision, &source, &plan, &input, &v.RendererProfileDigest, &selected, &workspace, &actualProject, &actualBranch, &actor, &spec)
	if e != nil {
		return v, e
	}
	if workspace != p.WorkspaceID || actualProject != project || actualBranch != branch || actor != p.UserID {
		return ProductVisualMethodRecordV1{}, domain.E("not_found", "原方法不属于当前身份范围")
	}
	var originalInput domain.ProductVisualInputV1
	if json.Unmarshal(source, &v.Source) != nil || json.Unmarshal(plan, &v.Plan) != nil || json.Unmarshal(input, &originalInput) != nil {
		return v, productVisualMethodUnverifiable("原方法来源或计划不可读取")
	}
	if len(selected) > 0 && string(selected) != "null" {
		if json.Unmarshal(selected, &v.SelectedBackground) != nil {
			return v, productVisualMethodUnverifiable("原背景选择不可读取")
		}
	}
	var parent struct {
		DomainProfile *struct {
			SchemaVersion int    `json:"schemaVersion"`
			Kind          string `json:"kind"`
			InvocationID  string `json:"invocationId"`
		} `json:"domainProfile"`
	}
	if json.Unmarshal(spec, &parent) != nil || parent.DomainProfile == nil || parent.DomainProfile.SchemaVersion != 1 || parent.DomainProfile.Kind != domain.ProductVisualMethodProfileV1 || parent.DomainProfile.InvocationID != id {
		return v, productVisualMethodUnverifiable("原制作计划没有商品方法绑定")
	}
	if v.Revision < 1 || v.Source.Scope != (domain.ProductVisualScopeV1{WorkspaceID: workspace, ProjectID: project, BranchID: branch, ActorID: actor}) || !domain.ValidSHA256(v.RendererProfileDigest) || !reflect.DeepEqual(originalInput, v.Plan.Input) {
		return v, productVisualMethodUnverifiable("原方法身份或输入不一致")
	}
	compiled, e := domain.CompileProductVisualPlanV1(v.Source, v.Plan.Input)
	if e != nil || !reflect.DeepEqual(compiled, v.Plan) {
		return v, productVisualMethodUnverifiable("原冻结计划摘要不一致")
	}
	if v.SelectedBackground != nil {
		if e = v.SelectedBackground.Validate(); e != nil {
			return v, e
		}
	}
	return v, nil
}

func ValidateProductVisualMethodActionTx(ctx context.Context, tx pgx.Tx, p Principal, record ProductVisualMethodRecordV1, a domain.ProductVisualActionV1, verify ProductVisualAssetVerifier) error {
	if e := a.Validate(); e != nil {
		return e
	}
	if a.InvocationID != record.InvocationID || a.BranchID != record.Source.Scope.BranchID || a.ExpectedRevision != record.Revision || a.SourceDigest != record.Source.Digest || a.PlanDigest != record.Plan.Digest {
		return productVisualMethodConflict("原方法修订或所依据来源已变化，请保留旧动作重新核对")
	}
	var ready bool
	e := tx.QueryRow(ctx, `SELECT p.control='' AND r.state NOT IN('succeeded','failed','cancelled') AND NOT EXISTS(SELECT 1 FROM product_visual_method_packages k WHERE k.invocation_id=i.invocation_id AND k.registered_at IS NOT NULL) AND now()<i.created_at+make_interval(secs=>(i.input->'budget'->>'maxDurationSeconds')::integer) AND EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.workspace_id=i.workspace_id::text AND s.project_id=i.project_id::text AND s.status='enabled' AND s.dependency_lock_id=i.dependency_lock->>'id') FROM product_visual_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN runtime_runs r ON r.id=p.run_id WHERE i.invocation_id=$1`, a.InvocationID).Scan(&ready)
	if e != nil {
		return e
	}
	if !ready {
		return productVisualMethodConflict("原计划已暂停、结束、逾期或安装授权已变化")
	}
	return ValidateProductVisualSourceTx(ctx, tx, p, record.Source, verify)
}

// Candidate identities are resolved against actual Take/Asset records and the
// original stable Sink operation. The verifier decodes and hashes actual files.
func VerifyProductVisualCandidateTx(ctx context.Context, tx pgx.Tx, p Principal, scope domain.ProductVisualScopeV1, pin domain.ProductVisualCandidateV1, entity, sinkOperation string, verify ProductVisualAssetVerifier) error {
	if e := pin.Validate(); e != nil {
		return e
	}
	if verify == nil {
		return domain.E("capability_unavailable", "实际图像校验暂不可用")
	}
	if scope.WorkspaceID != p.WorkspaceID || scope.ActorID != p.UserID {
		return domain.E("forbidden", "候选不属于原身份")
	}
	var raw []byte
	var provenance string
	e := tx.QueryRow(ctx, `SELECT to_jsonb(a),coalesce(t.provenance->>'operationId','') FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.asset_id=$2 AND t.entity_id=$3 AND t.workspace_id=$4 AND t.project_id=$5 AND t.branch_id=$6 AND a.workspace_id=t.workspace_id AND a.project_id=t.project_id`, pin.TakeID, pin.AssetID, entity, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&raw, &provenance)
	if errors.Is(e, pgx.ErrNoRows) {
		return productVisualMethodConflict("原图候选或来源对象已经变化")
	}
	if e != nil {
		return e
	}
	var row domain.Row
	if json.Unmarshal(raw, &row) != nil {
		return productVisualMethodUnverifiable("实际原图记录不可读取")
	}
	actual := productVisualAsset(row)
	if provenance != sinkOperation || actual.SHA256 != pin.SHA256 || actual.Bytes != pin.Bytes || actual.Width != pin.Width || actual.Height != pin.Height {
		return productVisualMethodConflict("原图实际字节身份或登记操作不一致")
	}
	proof, e := verify(ctx, p, actual)
	if e != nil {
		return e
	}
	if proof.Asset != actual || proof.Image == nil || proof.Image.AssetID != pin.AssetID || proof.Image.SHA256 != pin.SHA256 || proof.Image.Bytes != pin.Bytes || proof.Image.DisplayWidth != pin.Width || proof.Image.DisplayHeight != pin.Height {
		return productVisualMethodConflict("原图完整解码或实际尺寸不一致")
	}
	return nil
}
