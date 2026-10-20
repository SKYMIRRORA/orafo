package data

import (
	"orafo/internal/domain"
	"strings"
)

func validateArchiveFilmImageReviews(v domain.Snapshot) error {
	takes, assets := map[string]domain.Row{}, map[string]domain.Row{}
	for _, take := range v.Takes {
		takes[domain.String(take, "id")] = take
	}
	for _, asset := range v.Assets {
		assets[domain.String(asset, "id")] = asset
	}
	for _, entity := range v.Entities {
		value, present := domain.DecodeRow(entity["properties"])["filmImageReviews"]
		if !present {
			continue
		}
		reviews, e := domain.ParseFilmImageReviews(value)
		if e != nil {
			return e
		}
		for _, review := range reviews {
			take, asset := takes[review.TakeID], assets[review.AssetID]
			proof := domain.DecodeRow(take["provenance"])
			if take == nil || asset == nil || domain.String(take, "entityId") != domain.String(entity, "id") || domain.String(take, "assetId") != review.AssetID || domain.String(asset, "sha256") != review.SHA256 || !strings.HasPrefix(domain.String(asset, "mimeType"), "image/") || domain.String(proof, "filmStageSourceDigest") != review.SourceDigest || review.Decision == "approved" && domain.Number(proof, "filmProjectionVersion") != 2 {
				return domain.E("invalid_archive", "图片审阅不属于包内同一对象、Take、原件与原生成约束摘要")
			}
		}
	}
	return nil
}

// Archive imports preserve immutable generation evidence and explicit review
// decisions. The original complete provenance stays historical; no Run/job
// identity is reactivated and no digest is recomputed or projection upgraded.
func archiveFilmTakeProvenance(take domain.Row, sourceProject, archiveHash string, ids map[string]string) domain.Row {
	original := domain.DecodeRow(take["provenance"])
	out := domain.Row{"source": "project_archive", "sourceProjectId": sourceProject, "sourceTakeId": take["id"], "sourceRevision": take["revision"], "archiveSha256": archiveHash, "original": take["provenance"]}
	for _, key := range []string{"filmProjectionVersion", "filmStagePolicy", "filmStageSourceDigest", "filmStageSource", "requestGoal", "referenceInputs", "referenceAssetIds", "submittedReferences", "imageCapabilityId", "imageCapabilityModel", "imageCapabilityConfigurationId", "sha256", "mimeType", "width", "height"} {
		if value, present := original[key]; present {
			if key == "filmStageSource" {
				out[key] = remapFilmStageSource(value, ids)
			} else {
				out[key] = remapArchive(value, ids)
			}
			if key == "referenceAssetIds" {
				if values, ok := value.([]any); ok {
					mapped := []any{}
					for _, item := range values {
						if id, ok := item.(string); ok && ids[id] != "" {
							mapped = append(mapped, ids[id])
						} else {
							mapped = append(mapped, item)
						}
					}
					out[key] = mapped
				}
			}
		}
	}
	return out
}

func remapFilmStageSource(value any, ids map[string]string) any {
	switch raw := value.(type) {
	case domain.Row:
		return remapFilmStageSource(map[string]any(raw), ids)
	case map[string]any:
		out := domain.Row{}
		for key, item := range raw {
			out[key] = remapFilmStageSource(item, ids)
			if key == "entityId" || key == "sceneId" || key == "actorId" || key == "id" && raw["kind"] == "actor" {
				if id, ok := item.(string); ok && ids[id] != "" {
					out[key] = ids[id]
				}
			}
		}
		return out
	case []any:
		out := []any{}
		for _, item := range raw {
			out = append(out, remapFilmStageSource(item, ids))
		}
		return out
	}
	return value
}
