package data

import (
	"orafo/internal/domain"
	"strings"
)

func (x *commandTx) filmImageReviewRefs(entityID string, value any) error {
	reviews, e := domain.ParseFilmImageReviews(value)
	if e != nil {
		return e
	}
	for _, review := range reviews {
		take, e := x.load("take", review.TakeID, false)
		if e != nil {
			return e
		}
		asset, e := x.load("asset", review.AssetID, false)
		if e != nil {
			return e
		}
		provenance := domain.DecodeRow(take["provenance"])
		if domain.String(take, "entity_id") != entityID || domain.String(take, "asset_id") != review.AssetID || domain.String(asset, "sha256") != review.SHA256 || !strings.HasPrefix(domain.String(asset, "mime_type"), "image/") || domain.String(provenance, "filmStageSourceDigest") != review.SourceDigest {
			return domain.E("scope_mismatch", "审阅必须绑定本对象真实图片 Take、原件 SHA 与原服务端生成约束摘要")
		}
		if review.Decision == "approved" && domain.Number(provenance, "filmProjectionVersion") != 2 {
			return domain.E("invalid_argument", "旧版图片可以明确退回，但需要新版约束生成并复审后才能通过")
		}
	}
	return nil
}
