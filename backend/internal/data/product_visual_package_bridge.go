package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type productVisualPackageBridge struct {
	request  domain.PublishProductVisualPackageV1
	verify   ProductVisualPackageVerifier
	prepared PreparedProductVisualPackageV1
	command  domain.Command
}

func (b *productVisualPackageBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var parent, actor, workspace, project, branch string
	e := tx.QueryRow(ctx, `SELECT o.invocation_id,o.actor_id::text,p.workspace_id::text,p.project_id::text,p.branch_id::text FROM product_visual_method_package_operations o JOIN production_plans p ON p.id=o.invocation_id WHERE o.command_id=$1 AND p.actor_id=o.actor_id::text`, c.CommandID).Scan(&parent, &actor, &workspace, &project, &branch)
	if e != nil {
		return e
	}
	if parent != b.request.Request.Action.InvocationID || actor != p.UserID || workspace != p.WorkspaceID || project != c.ProjectID || branch != c.BranchID {
		return domain.E("forbidden", "原包操作不属于此方法范围")
	}
	return lockProductVisualMethod(ctx, tx, parent)
}
func (b *productVisualPackageBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	receipt, e := scanProductPackageReceipt(tx.QueryRow(ctx, `SELECT `+productPackageColumns+` FROM product_visual_method_package_operations WHERE command_id=$1`, c.CommandID))
	if e != nil {
		return e
	}
	if receipt.State != "received" || receipt.CanonicalRequest != productPackageCanonical(receipt.Scope, b.request) {
		return productVisualMethodConflict("原包操作已改变")
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT prepared FROM product_visual_method_package_operations WHERE command_id=$1`, c.CommandID).Scan(&raw); e != nil {
		return e
	}
	if json.Unmarshal(raw, &b.prepared) != nil {
		return productVisualMethodUnverifiable("原固定包材料不可读取")
	}
	actual := c
	actual.EditLeases = nil
	expected := productPackageCommand(receipt.Scope, b.prepared)
	if !sameTextRevisionJSON(marshalJSON(actual), marshalJSON(expected)) || !sameTextRevisionJSON(marshalJSON(receipt.Preview), marshalJSON(b.prepared.Preview)) {
		return productVisualMethodConflict("原完整包命令或材料已改变")
	}
	if b.verify == nil {
		return domain.E("capability_unavailable", "实际成包核验暂不可用")
	}
	if e = b.verify(ctx, tx, p, c.ProjectID, b.prepared); e != nil {
		return e
	}
	b.command = expected
	return nil
}
func (b *productVisualPackageBridge) prepare(x *commandTx) {}
func (b *productVisualPackageBridge) verifyChanges(x *commandTx) error {
	asset := domain.ProductVisualDerivedID(b.command.CommandID, "asset", "zip")
	take := domain.ProductVisualDerivedID(b.command.CommandID, "take", "zip")
	gotAsset, gotTake := false, false
	for _, c := range x.changes {
		if c.Before != nil {
			return productVisualMethodConflict("成包不得覆盖原有资产")
		}
		switch {
		case c.ResourceType == "asset" && c.ResourceID == asset:
			gotAsset = true
		case c.ResourceType == "take" && c.ResourceID == take && domain.String(c.After, "entity_id") == b.command.Scope.EntityIDs[0] && domain.String(c.After, "asset_id") == asset && c.After["selected"] == false:
			gotTake = true
		case c.ResourceType == "assetMetadata" && domain.String(c.After, "asset_id") == asset:
		default:
			return productVisualMethodConflict("成包命令改动了包范围以外对象")
		}
	}
	if !gotAsset || !gotTake {
		return productVisualMethodConflict("原成包缺少实际资产或候选登记")
	}
	return nil
}
func (b *productVisualPackageBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	a := b.request.Request.Action
	v := b.prepared
	receipt, e := scanProductPackageReceipt(tx.QueryRow(ctx, `SELECT `+productPackageColumns+` FROM product_visual_method_package_operations WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return e
	}
	var originalHash string
	if e = tx.QueryRow(ctx, `SELECT request_hash FROM commands WHERE id=$1`, c.CommandID).Scan(&originalHash); e != nil {
		return e
	}
	if originalHash != Hash(string(canonical)) {
		return productVisualMethodUnverifiable("原完整命令摘要不一致")
	}
	var revision int64
	if e = tx.QueryRow(ctx, `UPDATE product_visual_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2 RETURNING revision`, a.InvocationID, a.ExpectedRevision).Scan(&revision); e != nil {
		return e
	}
	asset := domain.ProductVisualDerivedID(c.CommandID, "asset", "zip")
	take := domain.ProductVisualDerivedID(c.CommandID, "take", "zip")
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO product_visual_method_packages(package_id,invocation_id,name,version,prepared_snapshot,manifest,manifest_hash,asset_id,asset_sha256,asset_bytes,registered_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, v.Preview.Manifest.ID, a.InvocationID, v.Preview.Request.Name, v.Preview.Request.Version, marshalJSON(v.Snapshot), marshalJSON(v.Preview.Manifest), v.Preview.Manifest.Digest, asset, v.Preview.ArchiveSHA256, v.Preview.ArchiveBytes, at); e != nil {
		return e
	}
	receipt.State = "applied"
	receipt.AssetID = asset
	receipt.TakeID = take
	receipt.Result = &result
	receipt.Revision = revision
	receipt.AppliedAt = &at
	receipt.Code = "PRODUCT_VISUAL_PACKAGE_REGISTERED"
	receipt.Message = "真实PNG与固定源工程包已登记，原候选与人工检查保留"
	if _, e = tx.Exec(ctx, `UPDATE product_visual_method_package_operations SET state='applied',receipt=$2,applied_at=$3 WHERE message_id=$1 AND state='received'`, a.MessageID, marshalJSON(receipt), at); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID)
	return e
}
func (s *Store) ExecuteProductVisualPackage(ctx context.Context, p Principal, project string, in domain.PublishProductVisualPackageV1, v PreparedProductVisualPackageV1, leases []domain.EditLeaseProof, verify ProductVisualPackageVerifier) (ProductVisualPackageReceiptV1, error) {
	receipt, e := s.ReserveProductVisualPackage(ctx, p, project, in, v, verify)
	if e != nil || receipt.State != "received" {
		return receipt, e
	}
	var raw []byte
	if e = s.Pool.QueryRow(ctx, `SELECT command FROM product_visual_method_package_operations WHERE command_id=$1`, receipt.CommandID).Scan(&raw); e != nil {
		return receipt, e
	}
	var c domain.Command
	if json.Unmarshal(raw, &c) != nil {
		return receipt, productVisualMethodUnverifiable("原包命令不可读取")
	}
	c.EditLeases = leases
	if _, e = s.execute(ctx, p, c, &productVisualPackageBridge{request: in, verify: verify}); e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || de.Retryable || !permanentProductVisualPackageCode(de.Code) {
			return receipt, e
		}
		return s.rejectProductVisualPackage(ctx, p, project, in, de)
	}
	a := in.Request.Action
	return s.ProductVisualPackageReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}
func permanentProductVisualPackageCode(code string) bool {
	switch code {
	case "product_visual_method_conflict", "product_visual_source_changed", "product_visual_output_changed", "product_visual_package_changed", "product_visual_package_incomplete", "revision_conflict", "constraint_violation":
		return true
	}
	return false
}
func (s *Store) rejectProductVisualPackage(ctx context.Context, p Principal, project string, in domain.PublishProductVisualPackageV1, cause *domain.Error) (ProductVisualPackageReceiptV1, error) {
	var out ProductVisualPackageReceiptV1
	a := in.Request.Action
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockProductVisualMethod(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = ProductVisualMethodAuthorityTx(ctx, tx, p, project, a.BranchID, true); e != nil {
		return out, e
	}
	out, e = scanProductPackageReceipt(tx.QueryRow(ctx, `SELECT `+productPackageColumns+` FROM product_visual_method_package_operations WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	scope := domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, ActorID: p.UserID}
	if out.Scope != scope || out.CanonicalRequest != productPackageCanonical(scope, in) {
		return out, domain.E("idempotency_conflict", "原包操作不可改写")
	}
	if out.State != "received" {
		return out, nil
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, out.CommandID).Scan(&exists); e != nil {
		return out, e
	}
	if exists {
		return out, productVisualMethodConflict("原命令已有写入，不能改记拒绝")
	}
	out.State = "rejected"
	out.Code = cause.Code
	out.Message = cause.Message
	if _, e = tx.Exec(ctx, `UPDATE product_visual_method_package_operations SET state='rejected',receipt=$2 WHERE message_id=$1 AND state='received'`, a.MessageID, marshalJSON(out)); e != nil {
		return out, e
	}
	out, e = scanProductPackageReceipt(tx.QueryRow(ctx, `SELECT `+productPackageColumns+` FROM product_visual_method_package_operations WHERE message_id=$1`, a.MessageID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
