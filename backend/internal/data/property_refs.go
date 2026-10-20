package data

import "orafo/internal/domain"

func (x *commandTx) propertyRefs(entityID string, v any) error {
	properties := domain.DecodeRow(v)
	if reviews, present := properties["filmImageReviews"]; present {
		if e := x.filmImageReviewRefs(entityID, reviews); e != nil {
			return e
		}
	}
	if continuity, present := properties["filmContinuity"]; present {
		if e := x.filmContinuityRefs(continuity); e != nil {
			return e
		}
	}
	if speaker, present := properties["dialogueSpeakerId"]; present && speaker != nil {
		role, e := x.load("entity", domain.String(properties, "dialogueSpeakerId"), false)
		if e != nil {
			return e
		}
		if domain.String(role, "type") != "character" {
			return domain.E("scope_mismatch", "台词说话人必须为当前项目方案中的角色对象")
		}
	}
	if raw, ok := properties["editRecipe"]; ok {
		recipe := domain.DecodeRow(raw)
		take, e := x.load("take", domain.String(recipe, "sourceTakeId"), false)
		if e != nil {
			return e
		}
		if domain.String(take, "entity_id") != entityID || domain.String(take, "asset_id") != domain.String(recipe, "sourceAssetId") {
			return domain.E("scope_mismatch", "编辑配方的源素材和 Take 必须属于当前对象")
		}
		asset, e := x.load("asset", domain.String(take, "asset_id"), false)
		if e != nil {
			return e
		}
		if raw, ok := recipe["crop"]; ok {
			crop := domain.DecodeRow(raw)
			if domain.Number(crop, "x")+domain.Number(crop, "width") > domain.Number(asset, "width") || domain.Number(crop, "y")+domain.Number(crop, "height") > domain.Number(asset, "height") {
				return domain.E("invalid_argument", "裁剪范围超出已验证原件尺寸")
			}
		}
		if raw, ok := recipe["mask"]; ok {
			mask := domain.DecodeRow(raw)
			if domain.String(mask, "sourceAssetId") != domain.String(recipe, "sourceAssetId") || domain.String(mask, "sourceTakeId") != domain.String(recipe, "sourceTakeId") {
				return domain.E("scope_mismatch", "蒙版与配方必须引用相同源版本")
			}
			if domain.Number(mask, "width") != domain.Number(asset, "width") || domain.Number(mask, "height") != domain.Number(asset, "height") {
				return domain.E("invalid_argument", "蒙版尺寸必须与原件尺寸一致")
			}
		}
	}
	if aa, ok := properties["elements"].([]any); ok {
		for _, raw := range aa {
			element := domain.DecodeRow(raw)
			if element["type"] != "image" {
				continue
			}
			id := domain.String(element, "assetId")
			if _, e := x.load("asset", id, false); e != nil {
				return e
			}
			if url := domain.String(element, "url"); url != "" && url != "/api/v1/assets/"+id+"/file" {
				return domain.E("invalid_argument", "图层图片只引用当前项目已验证的资产")
			}
		}
	}
	return nil
}
