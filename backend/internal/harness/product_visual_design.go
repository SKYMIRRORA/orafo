package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// Called only after Data locks and validates the actual parent, source and
// selected candidate. File verification is repeated here; no rendering occurs.
func (s *ProductVisualLocal) verifyMethodDesign(ctx context.Context, tx pgx.Tx, r data.ProductVisualMethodRecordV1, size, design string, properties domain.ProductVisualDesignPropertiesV1, productLayer, backgroundLayer string) error {
	profile, e := s.ready(ctx)
	if e != nil {
		return e
	}
	if profile.Digest != r.RendererProfileDigest || r.SelectedBackground == nil {
		return productVisualLocalError("固定渲染环境或原背景不可核对")
	}
	p := data.Principal{WorkspaceID: r.Source.Scope.WorkspaceID, UserID: r.Source.Scope.ActorID}
	pin := r.SelectedBackground
	var mime string
	if e = tx.QueryRow(ctx, `SELECT mime_type FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, pin.AssetID, p.WorkspaceID, r.Source.Scope.ProjectID).Scan(&mime); e != nil {
		return e
	}
	proof, e := s.Assets.VerifyProductVisualAsset(ctx, p, domain.ProductVisualAssetV1{AssetID: pin.AssetID, SHA256: pin.SHA256, Bytes: pin.Bytes, MIMEType: mime, Width: pin.Width, Height: pin.Height})
	if e != nil {
		return e
	}
	if proof.Image == nil {
		return productVisualLocalError("背景必须是实际可解码图像")
	}
	admission := ProductVisualRenderAdmissionV1{PlanID: domain.ProductVisualDerivedID(r.InvocationID, "validation", size), Design: domain.ProductVisualEntityV1{EntityID: design, Revision: 1}, Input: r.Plan.Input, ExpectedSourceDigest: r.Source.Digest, ExpectedPlanDigest: r.Plan.Digest, OutputSize: size, ProductLayerID: productLayer, ProfileDigest: profile.Digest}
	saved := ProductionFrozen{ObjectID: design, ObjectRevision: 1, Type: "design", Properties: properties.Row()}
	_, _, e = s.compileSavedDesignWithBackground(ctx, admission, r.Source, r.Plan, saved, profile, proof.Image, backgroundLayer)
	return e
}
func (s *ProductVisualLocal) PreviewProductVisualDesign(ctx context.Context, scope Scope, r domain.ProductVisualDesignRequestV1) (domain.ProductVisualDesignPlanV1, error) {
	if scope.BranchID != r.Action.BranchID {
		return domain.ProductVisualDesignPlanV1{}, productVisualLocalError("构图分支与当前身份不一致")
	}
	return s.Store.PreviewProductVisualDesign(ctx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, r, s.Assets.VerifyProductVisualAsset, s.verifyMethodDesign)
}
func (s *ProductVisualLocal) ExecuteProductVisualDesign(ctx context.Context, scope Scope, in data.ExecuteProductVisualDesignV1) (data.ProductVisualDesignReceiptV1, error) {
	if scope.BranchID != in.Plan.Request.Action.BranchID {
		return data.ProductVisualDesignReceiptV1{}, productVisualLocalError("构图分支与当前身份不一致")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	// Obtain the real current role; Store.execute rechecks membership again
	// under its project lock. This is not a caller-supplied authority label.
	if e := s.Repo.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, scope.WorkspaceID, scope.ActorID).Scan(&p.Role); e != nil {
		return data.ProductVisualDesignReceiptV1{}, e
	}
	return s.Store.ExecuteProductVisualDesign(ctx, p, scope.ProjectID, in, s.Assets.VerifyProductVisualAsset, s.verifyMethodDesign)
}
