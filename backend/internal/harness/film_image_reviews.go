package harness

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type filmReviewedImageV1 struct {
	EntityID     string `json:"entityId"`
	TakeID       string `json:"takeId"`
	AssetID      string `json:"assetId"`
	SHA256       string `json:"sha256"`
	SourceDigest string `json:"sourceDigest"`
}

// Last appended decision for this take wins. A later rejection/mismatched
// identity cannot be bypassed by selecting an earlier approved entry.
func filmImageApproved(reviews []domain.Row, image filmReviewedImageV1) bool {
	for i := len(reviews) - 1; i >= 0; i-- {
		review := reviews[i]
		if domain.String(review, "takeId") != image.TakeID {
			continue
		}
		return domain.Number(review, "schemaVersion") == 1 && domain.String(review, "assetId") == image.AssetID && domain.String(review, "sha256") == image.SHA256 && domain.String(review, "sourceDigest") == image.SourceDigest && domain.String(review, "decision") == "approved"
	}
	return false
}

func reviewedFilmImageTx(ctx context.Context, tx pgx.Tx, scope Scope, entity filmContinuityEntity, takeID, digest string) (filmReviewedImageV1, error) {
	image := filmReviewedImageV1{EntityID: entity.ID, TakeID: takeID, SourceDigest: digest}
	var mime, status string
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT t.asset_id::text,a.sha256,a.mime_type,t.status,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 AND a.workspace_id=$3 AND a.project_id=$4 FOR SHARE OF t,a`, takeID, entity.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&image.AssetID, &image.SHA256, &mime, &status, &raw)
	if err != nil || status == "rejected" || (mime != "image/png" && mime != "image/jpeg") {
		return image, filmContinuityError("实际参考不是本实体同方案的有效图片")
	}
	var proof domain.Row
	if json.Unmarshal(raw, &proof) != nil || domain.Number(proof, "filmProjectionVersion") != 2 || domain.String(proof, "filmStageSourceDigest") != digest {
		return image, filmContinuityError("已采用参考的固定设计或图像投影已过期，请重新制作并审阅")
	}
	if !filmImageApproved(entity.ImageReviews, image) {
		return image, filmContinuityError("角色、场景或固定首帧尚未明确过审，或最近审阅已拒绝/过期")
	}
	return image, nil
}

func reviewedFilmSubjectsTx(ctx context.Context, tx pgx.Tx, scope Scope, subjects []filmContinuityEntity) ([]filmReviewedImageV1, error) {
	images := make([]filmReviewedImageV1, 0, len(subjects))
	for _, entity := range subjects {
		var take string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM takes WHERE entity_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND selected AND status<>'rejected' FOR SHARE`, entity.ID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&take); err != nil {
			return nil, filmContinuityError("本镜尚缺已采用且过审的角色/场景图片")
		}
		material, _, err := filmStageMaterial(entity, nil, "image")
		if err != nil {
			return nil, err
		}
		image, err := reviewedFilmImageTx(ctx, tx, scope, entity, take, filmStageDigest(material))
		if err != nil {
			return nil, err
		}
		images = append(images, image)
	}
	return images, nil
}

// Only immutable semantic evidence enters the image fingerprint. Physical
// Take/Asset IDs stay in the Run but do not break a legitimate archive remap.
func addFilmReferenceMaterial(material domain.Row, images []filmReviewedImageV1) {
	rows := make([]domain.Row, 0, len(images))
	for _, image := range images {
		rows = append(rows, domain.Row{"entityId": image.EntityID, "sha256": image.SHA256, "sourceDigest": image.SourceDigest})
	}
	material["referenceImages"] = rows
}
