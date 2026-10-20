package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"reflect"
)

type ImageEditRequest struct {
	SourceAssetID string `json:"sourceAssetId"`
	MaskAssetID   string `json:"maskAssetId"`
	SourceTakeID  string `json:"sourceTakeId,omitempty"`
}
type ImageEditSpec struct {
	ImageEditRequest
	MaskMeaning        string                           `json:"maskMeaning"`
	SourceSHA256       string                           `json:"sourceSha256"`
	MaskSHA256         string                           `json:"maskSha256"`
	Width              int                              `json:"width"`
	Height             int                              `json:"height"`
	SourceTakeRevision int64                            `json:"sourceTakeRevision,omitempty"`
	ProviderPlan       *gateway.ImageEditProviderPlanV1 `json:"providerPlan,omitempty"`
}

func (r *Repository) PinImageEdit(ctx context.Context, scope Scope, in ImageEditRequest) (*ImageEditSpec, error) {
	return pinImageEdit(ctx, r.Pool, scope, in, false)
}

func pinImageEdit(ctx context.Context, query branchQuery, scope Scope, in ImageEditRequest, lock bool) (*ImageEditSpec, error) {
	if err := validateBranch(ctx, query, scope, lock); err != nil {
		return nil, err
	}
	if len(scope.ObjectIDs) != 1 {
		return nil, &RuntimeError{"EDIT_TARGET_REQUIRED", "Image editing requires exactly one target object"}
	}
	for _, id := range []string{in.SourceAssetID, in.MaskAssetID} {
		if _, err := uuid.Parse(id); err != nil {
			return nil, &RuntimeError{"EDIT_ASSET_ID_INVALID", "Source and mask must be authorized asset UUIDs; URLs are not accepted"}
		}
	}
	if in.SourceTakeID != "" {
		if _, err := uuid.Parse(in.SourceTakeID); err != nil {
			return nil, &RuntimeError{"EDIT_TAKE_ID_INVALID", "Source take must be a UUID"}
		}
	}
	suffix := ""
	if lock {
		suffix = " FOR SHARE"
	}
	out := &ImageEditSpec{ImageEditRequest: in, MaskMeaning: gateway.MaskMeaning}
	var sourceMIME, maskMIME string
	var sw, sh, mw, mh int
	var sourceSize, maskSize int64
	var raw []byte
	err := query.QueryRow(ctx, `SELECT sha256,width,height,mime_type,size FROM assets WHERE id=$1 AND workspace_id::text=$2 AND project_id::text=$3`+suffix, in.SourceAssetID, scope.WorkspaceID, scope.ProjectID).Scan(&out.SourceSHA256, &sw, &sh, &sourceMIME, &sourceSize)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, &RuntimeError{"EDIT_SOURCE_UNAVAILABLE", "Source asset is not accessible in this project"}
	}
	if err != nil {
		return nil, err
	}
	err = query.QueryRow(ctx, `SELECT sha256,width,height,mime_type,size,metadata FROM assets WHERE id=$1 AND workspace_id::text=$2 AND project_id::text=$3`+suffix, in.MaskAssetID, scope.WorkspaceID, scope.ProjectID).Scan(&out.MaskSHA256, &mw, &mh, &maskMIME, &maskSize, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, &RuntimeError{"EDIT_MASK_UNAVAILABLE", "Mask asset is not accessible in this project"}
	}
	if err != nil {
		return nil, err
	}
	if (sourceMIME != "image/png" && sourceMIME != "image/jpeg") || maskMIME != "image/png" || sourceSize > 48<<20 || maskSize > 48<<20 {
		return nil, &RuntimeError{"EDIT_FORMAT_UNSUPPORTED", "Use a PNG/JPEG source and PNG mask, each at most 48 MiB"}
	}
	if sw < 1 || sh < 1 || sw != mw || sh != mh || int64(sw)*int64(sh) > 16777216 {
		return nil, &RuntimeError{"MASK_SIZE_MISMATCH", "Mask must match the original source dimensions, at most 16 megapixels"}
	}
	var metadata map[string]any
	if json.Unmarshal(raw, &metadata) != nil {
		return nil, &RuntimeError{"EDIT_MASK_INVALID", "Mask metadata is invalid"}
	}
	if lock && (metadata["purpose"] != "mask" || metadata["sourceAssetId"] != in.SourceAssetID) {
		return nil, &RuntimeError{"EDIT_MASK_INVALID", "蒙版必须明确绑定本次固定原图"}
	}
	if linked, ok := metadata["sourceAssetId"]; ok && linked != in.SourceAssetID {
		return nil, &RuntimeError{"MASK_SOURCE_MISMATCH", "Mask was saved for a different immutable source asset"}
	}
	var related bool
	err = query.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes WHERE entity_id::text=$1 AND asset_id::text=$2 AND workspace_id::text=$3 AND project_id::text=$4)`, scope.ObjectIDs[0], in.SourceAssetID, scope.WorkspaceID, scope.ProjectID).Scan(&related)
	if err != nil {
		return nil, err
	}
	if !related {
		return nil, &RuntimeError{"EDIT_TARGET_MISMATCH", "Source asset does not belong to a take of the target object"}
	}
	if in.SourceTakeID != "" {
		err = query.QueryRow(ctx, `SELECT revision FROM takes WHERE id::text=$1 AND entity_id::text=$2 AND asset_id::text=$3 AND workspace_id::text=$4 AND project_id::text=$5`+suffix, in.SourceTakeID, scope.ObjectIDs[0], in.SourceAssetID, scope.WorkspaceID, scope.ProjectID).Scan(&out.SourceTakeRevision)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &RuntimeError{"EDIT_TAKE_MISMATCH", "Pinned source take must refer to the exact source asset and target object"}
		}
		if err != nil {
			return nil, err
		}
	}
	out.Width, out.Height = sw, sh
	return out, nil
}
func imageHash(data []byte) string { hash := sha256.Sum256(data); return hex.EncodeToString(hash[:]) }
func loadPinnedEdit(ctx context.Context, repo *Repository, load AssetLoader, run Run, checkRevision bool) ([]byte, []byte, *ImageEditSpec, error) {
	if run.ImageEdit == nil || load == nil {
		return nil, nil, nil, &RuntimeError{"EDIT_RESOLVER_UNAVAILABLE", "Authorized image asset resolver is unavailable"}
	}
	current, err := repo.PinImageEdit(ctx, run.Scope, run.ImageEdit.ImageEditRequest)
	if err != nil {
		return nil, nil, nil, err
	}
	pinned := run.ImageEdit
	if current.SourceSHA256 != pinned.SourceSHA256 || current.MaskSHA256 != pinned.MaskSHA256 || current.Width != pinned.Width || current.Height != pinned.Height || (checkRevision && current.SourceTakeRevision != pinned.SourceTakeRevision) {
		return nil, nil, nil, &RuntimeError{"EDIT_SOURCE_SUPERSEDED", "Pinned image inputs changed; start a new run from the intended source version"}
	}
	source, err := load(ctx, run.Scope, pinned.SourceAssetID)
	if err != nil {
		return nil, nil, nil, err
	}
	mask, err := load(ctx, run.Scope, pinned.MaskAssetID)
	if err != nil {
		return nil, nil, nil, err
	}
	if imageHash(source) != pinned.SourceSHA256 || imageHash(mask) != pinned.MaskSHA256 {
		return nil, nil, nil, &RuntimeError{"EDIT_SOURCE_CORRUPT", "Loaded image bytes do not match immutable asset hashes"}
	}
	return source, mask, current, nil
}
func (a *Activities) prepareImageEdit(ctx context.Context, run Run) (*gateway.ImageEditInput, error) {
	source, mask, _, err := loadPinnedEdit(ctx, a.Repo, a.LoadAsset, run, true)
	if err != nil {
		return nil, err
	}
	prepared, err := gateway.PrepareImageEdit(source, mask)
	if err != nil {
		return nil, err
	}
	if prepared.Width != run.ImageEdit.Width || prepared.Height != run.ImageEdit.Height {
		return nil, &RuntimeError{"EDIT_SOURCE_CORRUPT", "Decoded dimensions differ from asset metadata"}
	}
	prepared.SourceSHA256, prepared.MaskSHA256 = run.ImageEdit.SourceSHA256, run.ImageEdit.MaskSHA256
	if a.Gateway != nil {
		if err = a.Gateway.BindImageEditProvider(prepared); err != nil {
			return nil, err
		}
	}
	if !reflect.DeepEqual(prepared.ProviderPlan, run.ImageEdit.ProviderPlan) {
		return nil, &RuntimeError{"IMAGE_EDIT_CONFIGURATION_CHANGED", "原编辑通道与当前配置不同，请明确新建任务；未更换供应商。"}
	}
	return prepared, nil
}
func (a *Activities) protectImageOutput(ctx context.Context, run Run, artifact gateway.Artifact) (gateway.Artifact, error) {
	source, mask, current, err := loadPinnedEdit(ctx, a.Repo, a.LoadAsset, run, false)
	if err != nil {
		return artifact, err
	}
	encoded, report, err := gateway.CompositeProtected(source, mask, artifact.Data)
	if err != nil {
		return artifact, err
	}
	rawSHA, rawBytes := imageHash(artifact.Data), len(artifact.Data)
	providerProvenance := artifact.Provenance
	if run.ImageEdit.ProviderPlan != nil {
		if !run.ImageEdit.ProviderPlan.Valid() || providerProvenance["providerRawSHA256"] != rawSHA {
			return artifact, &RuntimeError{"EDIT_OUTPUT_HELD", "原供应商图片校验不一致；未覆盖原结果。"}
		}
		// Spool JSON restores metadata objects as maps. Compare their typed meaning,
		// not map-key order against the original struct serialization.
		var receivedPlan gateway.ImageEditProviderPlanV1
		if json.Unmarshal(marshal(providerProvenance["providerPlan"]), &receivedPlan) != nil || !receivedPlan.Valid() || !reflect.DeepEqual(&receivedPlan, run.ImageEdit.ProviderPlan) {
			return artifact, &RuntimeError{"EDIT_OUTPUT_HELD", "原供应商返回与固定通道计划不一致。"}
		}
	}
	artifact.Data = encoded
	artifact.MIME = "image/png"
	artifact.Name = "edit-" + run.ID + ".png"
	artifact.Provenance = map[string]any{"kind": "image_edit", "sourceAssetId": run.ImageEdit.SourceAssetID, "maskAssetId": run.ImageEdit.MaskAssetID, "sourceSha256": run.ImageEdit.SourceSHA256, "maskSha256": run.ImageEdit.MaskSHA256, "sourceTakeId": run.ImageEdit.SourceTakeID, "sourceTakeRevision": run.ImageEdit.SourceTakeRevision, "sourceTakeRevisionChanged": current.SourceTakeRevision != run.ImageEdit.SourceTakeRevision, "recipe": gateway.ImageEditRecipe, "strictPixelProtection": report, "adoption": "candidate_only"}
	if run.ImageEdit.ProviderPlan != nil {
		artifact.Provenance["providerPlan"] = run.ImageEdit.ProviderPlan
		artifact.Provenance["providerRawSHA256"] = rawSHA
		artifact.Provenance["providerRawBytes"] = rawBytes
		artifact.Provenance["submittedSourceSHA256"] = providerProvenance["submittedSourceSHA256"]
		artifact.Provenance["providerUsage"] = providerProvenance["providerUsage"]
		artifact.Provenance["editableBounds"] = providerProvenance["editableBounds"]
		artifact.Provenance["providerMaskSupported"] = false
		artifact.Provenance["localComposite"] = true
		artifact.Provenance["compositeSHA256"] = imageHash(encoded)
		artifact.Provenance["providerRawStorage"] = "original-operation-spool"
	}
	return artifact, nil
}
func editImageSize(spec *ImageEditSpec) string { return fmt.Sprintf("%dx%d", spec.Width, spec.Height) }
