package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Same-transaction initial resolution for the original domain admission bridge.
// Caller holds project/member authority; verify is an internal server capability.
func ResolveProductVisualSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project string, selection domain.ProductVisualSourceSelectionV1, verify ProductVisualAssetVerifier) (domain.FrozenProductVisualSourceV1, error) {
	if verify == nil {
		return domain.FrozenProductVisualSourceV1{}, domain.E("capability_unavailable", "商品原件校验服务不可用")
	}
	if e := domain.ValidateProductVisualSelection(selection); e != nil {
		return domain.FrozenProductVisualSourceV1{}, e
	}
	return resolveProductVisualSourceTx(ctx, tx, p, project, selection, verify, false)
}

// ValidateProductVisualSourceTx is for a server-owned execution gate holding
// the existing project/member authority locks. It creates no execution grant.
func ValidateProductVisualSourceTx(ctx context.Context, tx pgx.Tx, p Principal, frozen domain.FrozenProductVisualSourceV1, verify ProductVisualAssetVerifier) error {
	if e := domain.ValidateFrozenProductVisualSource(frozen); e != nil {
		return e
	}
	if verify == nil || frozen.Scope.ActorID != p.UserID || frozen.Scope.WorkspaceID != p.WorkspaceID {
		return domain.E("forbidden", "来源身份或原件校验能力不完整")
	}
	current, e := resolveProductVisualSourceTx(ctx, tx, p, frozen.Scope.ProjectID, frozen.Selection, verify, true)
	if e != nil {
		return e
	}
	if current.Digest != frozen.Digest {
		return productVisualChanged("固定资料或依赖已变化，旧渲染记录保留")
	}
	return nil
}
