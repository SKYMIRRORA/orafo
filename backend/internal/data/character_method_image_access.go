package data

import (
	"context"
	"orafo/internal/domain"
)

// Byte services call this as well as authorizing Asset.Resolve: an asset that
// the actor can read in another project is not an image of this fixed plan.
func (s *Store) VerifyCharacterMethodImagePin(ctx context.Context, p Principal, scope domain.CharacterMethodScopeV1, pin domain.CharacterMethodImagePinV1) error {
	if p.UserID != scope.ActorID || p.WorkspaceID != scope.WorkspaceID {
		return domain.E("forbidden", "角色图片与原作者范围不一致")
	}
	if e := characterMethodSourceAccess(ctx, s.Pool, p, scope.ProjectID, scope.BranchID); e != nil {
		return e
	}
	actual, e := characterMethodImagePin(ctx, s.Pool, scope.ProjectID, scope.BranchID, pin.EntityID, pin.TakeID)
	if e != nil {
		return e
	}
	if actual != pin {
		return domain.E("character_method_source_changed", "原图片候选、版本或固定素材已经变化")
	}
	return nil
}

func (s *Store) CharacterMethodPackageAuthoringAccess(ctx context.Context, p Principal, scope domain.CharacterMethodScopeV1) error {
	if p.UserID != scope.ActorID || p.WorkspaceID != scope.WorkspaceID {
		return domain.E("forbidden", "角色包与原作者范围不一致")
	}
	if _, e := collaborationAccess(ctx, s.Pool, p, scope.ProjectID, true, false); e != nil {
		return e
	}
	_, e := branchRow(ctx, s.Pool, scope.ProjectID, scope.BranchID)
	return e
}
