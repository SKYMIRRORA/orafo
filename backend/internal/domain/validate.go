package domain

import (
	"encoding/json"
	"math"
	"unicode/utf8"
)

func ValidateEntityProperties(kind string, v any) error {
	if p, ok, e := ComicPropertiesFrom(v); ok {
		if e != nil {
			return e
		}
		return p.Validate(kind)
	}
	if e := ValidateProperties(v); e != nil {
		return e
	}
	r := DecodeRow(v)
	groups := map[string][]string{"design": {"width", "height", "background", "elements", "layouts"}, "text": {"richText"}, "script": {"richText", "scriptBlocks"}, "note": {"richText"}, "image": {"editRecipe", "width", "height"}, "shot": {"durationSeconds", "scene", "shotNumber", "movement"}, "audio": {"durationSeconds", "language"}, "video": {"durationSeconds", "editRecipe"}, "panel": {"width", "height", "background", "elements", "durationSeconds"}, "character": {"richText"}, "location": {"richText"}, "reference": {"richText"}, "sequence": {"durationSeconds"}, "product": {"richText"}, "prop": {"richText"}}
	specific, ok := groups[kind]
	if !ok {
		return E("invalid_argument", "未知创作实体类型")
	}
	switch kind {
	case "image", "shot", "character", "location", "product", "prop", "panel", "reference":
		specific = append(specific, "editRecipe")
	}
	switch kind {
	case "shot", "sequence", "panel", "reference", "character", "location", "product":
		specific = append(specific, "richText")
	}
	allowed := map[string]bool{}
	for _, k := range []string{"schemaVersion", "description", "notes", "style", "prompt", "aspectRatio", "color", "tags"} {
		allowed[k] = true
	}
	for _, k := range specific {
		allowed[k] = true
	}
	if kind == "shot" {
		allowed["dialogueSpeakerId"] = true
	}
	if kind == "prop" {
		allowed["novelCanonSources"] = true
	}
	if kind == "character" || kind == "location" || kind == "shot" {
		allowed["filmContinuity"] = true
		allowed["filmImageReviews"] = true
	}
	for k := range r {
		if !allowed[k] {
			return E("invalid_argument", kind+" 不接受属性 "+k)
		}
	}
	if raw, present := r["filmContinuity"]; present {
		if e := ValidateFilmContinuity(kind, raw); e != nil {
			return e
		}
	}
	if raw, present := r["filmImageReviews"]; present {
		if e := ValidateFilmImageReviews(raw); e != nil {
			return e
		}
	}
	if raw, ok := r["editRecipe"]; ok {
		recipe, ok := raw.(map[string]any)
		if !ok {
			return E("invalid_argument", "editRecipe 必须为对象")
		}
		if Number(recipe, "schemaVersion") != 1 {
			return E("unsupported_schema", "editRecipe 需要 schemaVersion 1")
		}
		if e := validateRecipe(recipe); e != nil {
			return e
		}
		for _, k := range []string{"sourceAssetId", "sourceTakeId"} {
			if !ValidID(String(recipe, k)) {
				return E("invalid_argument", "编辑配方需要有效的原始素材和 Take ID")
			}
		}
		if raw, ok := recipe["crop"]; ok {
			crop, ok := raw.(map[string]any)
			if !ok || Number(crop, "x") < 0 || Number(crop, "y") < 0 || Number(crop, "width") <= 0 || Number(crop, "height") <= 0 {
				return E("invalid_argument", "裁切区域无效")
			}
		}
	}
	return nil
}

// ValidateProperties keeps editable document components versioned and bounded.
// Specialized renderers additionally validate media-specific references and coordinates.
func ValidateProperties(v any) error {
	if p, ok, e := ComicPropertiesFrom(v); ok {
		if e != nil {
			return e
		}
		return p.Validate(map[string]string{"book": "sequence", "page": "design", "panel": "panel"}[p.Comic.Role])
	}
	r, ok := v.(map[string]any)
	if !ok {
		if rr, yes := v.(Row); yes {
			r = rr
		} else {
			return E("invalid_argument", "properties 必须为对象")
		}
	}
	allowed := map[string]bool{}
	for _, k := range []string{"schemaVersion", "width", "height", "background", "elements", "layouts", "richText", "editRecipe", "durationSeconds", "prompt", "scene", "shotNumber", "movement", "description", "notes", "style", "aspectRatio", "scriptBlocks", "language", "color", "tags", "dialogueSpeakerId", "filmContinuity", "filmImageReviews", "novelCanonSources"} {
		allowed[k] = true
	}
	for k := range r {
		if !allowed[k] {
			return E("invalid_argument", "未知创作属性 "+k)
		}
	}
	if raw, present := r["novelCanonSources"]; present {
		if _, err := ParseNovelPropSources(raw); err != nil {
			return err
		}
	}
	if speaker, ok := r["dialogueSpeakerId"]; ok && speaker != nil {
		id, valid := speaker.(string)
		if !valid || !ValidID(id) {
			return E("invalid_argument", "台词说话人必须为当前方案角色 UUID，明确旁白使用 null")
		}
	}
	if v, ok := r["movement"]; ok {
		s, yes := v.(string)
		if n := utf8.RuneCountInString(s); !yes || n < 1 || n > 40 {
			return E("invalid_argument", "运镜需要 1–40 个字符的文本")
		}
	}
	if e := validateBoardSize(r); e != nil {
		return e
	}
	if e, ok := r["elements"]; ok {
		if err := validateElements(e); err != nil {
			return err
		}
	}
	if raw, ok := r["layouts"]; ok {
		if e := validateLayouts(raw); e != nil {
			return e
		}
	}
	b, e := json.Marshal(r)
	if e != nil || len(b) > 1024*1024 {
		return E("invalid_argument", "创作文档属性超出 1 MB 或格式无效")
	}
	return nil
}

func validateBoardSize(r Row) error {
	for _, k := range []string{"width", "height"} {
		if _, ok := r[k]; ok {
			n := Number(r, k)
			if n < 1 || n > 30000 || math.Trunc(n) != n {
				return E("invalid_argument", "画板尺寸需要为 1–30000 的整数")
			}
		}
	}
	return nil
}

func validateElements(raw any) error {
	aa, ok := raw.([]any)
	if !ok || len(aa) > 10000 {
		return E("invalid_argument", "elements 必须为最多 10000 个图层的数组")
	}
	for _, v := range aa {
		el, ok := v.(map[string]any)
		if !ok {
			return E("invalid_argument", "图层必须为对象")
		}
		if e := Required(el, "id", "type", "x", "y", "width", "height"); e != nil {
			return e
		}
		kind := String(el, "type")
		if kind != "text" && kind != "rect" && kind != "image" {
			return E("invalid_argument", "未知图层类型")
		}
		if Number(el, "width") <= 0 || Number(el, "height") <= 0 {
			return E("invalid_argument", "图层尺寸需要大于零")
		}
		if e := validateLayer(el); e != nil {
			return e
		}
	}
	return nil
}

func validateLayouts(raw any) error {
	layouts, ok := raw.(map[string]any)
	if !ok {
		return E("invalid_argument", "layouts 必须为对象")
	}
	if len(layouts) > 7 {
		return E("invalid_argument", "layouts 超出画面比例数量")
	}
	allowed := map[string]bool{"16:9": true, "9:16": true, "1:1": true, "3:4": true, "4:5": true, "4:3": true, "2.35:1": true}
	for key, value := range layouts {
		if !allowed[key] {
			return E("invalid_argument", "未知画面比例")
		}
		board, ok := value.(map[string]any)
		if !ok {
			return E("invalid_argument", "layouts 中的画板必须为对象")
		}
		for k := range board {
			switch k {
			case "width", "height", "background", "elements":
			default:
				return E("invalid_argument", "layouts 不接受属性 "+k)
			}
		}
		if bg, ok := board["background"]; ok {
			if _, yes := bg.(string); !yes {
				return E("invalid_argument", "background 必须为文本")
			}
		}
		if e := validateBoardSize(board); e != nil {
			return e
		}
		if elements, ok := board["elements"]; ok {
			if e := validateElements(elements); e != nil {
				return e
			}
		}
	}
	return nil
}

func boundedNumber(r Row, k string, min, max float64, integer bool) error {
	value, exists := r[k]
	if !exists {
		return nil
	}
	switch value.(type) {
	case float64, int, int64, json.Number:
	default:
		return E("invalid_argument", k+" 必须为数值")
	}
	n := Number(r, k)
	if math.IsNaN(n) || math.IsInf(n, 0) || n < min || n > max || (integer && math.Trunc(n) != n) {
		return E("invalid_argument", k+" 超出有效范围")
	}
	return nil
}
func knownFields(r Row, fields ...string) error {
	allowed := map[string]bool{}
	for _, k := range fields {
		allowed[k] = true
	}
	for k := range r {
		if !allowed[k] {
			return E("invalid_argument", "未知文档字段 "+k)
		}
	}
	return nil
}
func optionalBool(r Row, k string) error {
	if v, ok := r[k]; ok {
		if _, yes := v.(bool); !yes {
			return E("invalid_argument", k+" 必须为布尔值")
		}
	}
	return nil
}
func optionalTextAlign(r Row) error {
	v, ok := r["textAlign"]
	if !ok {
		return nil
	}
	s, yes := v.(string)
	if !yes || (s != "left" && s != "center" && s != "right") {
		return E("invalid_argument", "textAlign 必须为 left、center 或 right")
	}
	return nil
}
func optionalString(r Row, k string, limit int) error {
	if v, ok := r[k]; ok {
		s, yes := v.(string)
		if !yes || len(s) > limit {
			return E("invalid_argument", k+" 必须为有效文本")
		}
	}
	return nil
}
func validateLayer(el Row) error {
	if e := knownFields(el, "id", "type", "x", "y", "width", "height", "opacity", "rotation", "text", "fontSize", "fontFamily", "fontWeight", "letterSpacing", "lineHeight", "color", "assetId", "url", "hidden", "brandRef", "textAlign"); e != nil {
		return e
	}
	for _, v := range []struct {
		k        string
		min, max float64
	}{{"x", -1e7, 1e7}, {"y", -1e7, 1e7}, {"width", 0.001, 1e6}, {"height", 0.001, 1e6}, {"rotation", -360000, 360000}, {"opacity", 0, 1}, {"fontSize", 1, 30000}, {"fontWeight", 100, 900}, {"letterSpacing", -20, 200}, {"lineHeight", 0.5, 4}} {
		if e := boundedNumber(el, v.k, v.min, v.max, false); e != nil {
			return e
		}
	}
	for _, k := range []string{"id", "fontFamily", "color", "url", "assetId"} {
		if e := optionalString(el, k, 1000); e != nil {
			return e
		}
	}
	if e := optionalString(el, "text", 1024*1024); e != nil {
		return e
	}
	if e := optionalBool(el, "hidden"); e != nil {
		return e
	}
	if e := optionalTextAlign(el); e != nil {
		return e
	}
	if el["type"] == "image" && !ValidID(String(el, "assetId")) {
		return E("invalid_argument", "图片图层需要有效的 assetId")
	}
	return nil
}
func validateRecipe(recipe Row) error {
	if e := knownFields(recipe, "schemaVersion", "sourceTakeId", "sourceAssetId", "sourceRevision", "crop", "rotation", "brightness", "contrast", "saturation", "flipX", "flipY", "mask"); e != nil {
		return e
	}
	for _, k := range []string{"brightness", "contrast", "saturation"} {
		if e := boundedNumber(recipe, k, 0, 3, false); e != nil {
			return e
		}
	}
	if e := boundedNumber(recipe, "rotation", -360000, 360000, false); e != nil {
		return e
	}
	if e := boundedNumber(recipe, "sourceRevision", 1, 9007199254740991, true); e != nil {
		return e
	}
	for _, k := range []string{"flipX", "flipY"} {
		if e := optionalBool(recipe, k); e != nil {
			return e
		}
	}
	if raw, ok := recipe["crop"]; ok {
		r, yes := raw.(map[string]any)
		if !yes {
			return E("invalid_argument", "crop 必须是对象")
		}
		if e := knownFields(r, "x", "y", "width", "height"); e != nil {
			return e
		}
		if e := Required(r, "x", "y", "width", "height"); e != nil {
			return e
		}
		for _, k := range []string{"x", "y", "width", "height"} {
			if e := boundedNumber(r, k, 0, 30000, false); e != nil {
				return e
			}
		}
	}
	if raw, ok := recipe["mask"]; ok {
		r, yes := raw.(map[string]any)
		if !yes {
			return E("invalid_argument", "mask 必须是对象")
		}
		if e := knownFields(r, "coordinateSpace", "sourceTakeId", "sourceAssetId", "width", "height", "strokes"); e != nil {
			return e
		}
		if e := Required(r, "coordinateSpace", "sourceTakeId", "sourceAssetId", "width", "height", "strokes"); e != nil {
			return e
		}
		if r["coordinateSpace"] != "source-pixels" {
			return E("invalid_argument", "蒙版坐标必须为原件像素")
		}
		for _, k := range []string{"width", "height"} {
			if e := boundedNumber(r, k, 1, 30000, true); e != nil {
				return e
			}
		}
		strokes, yes := r["strokes"].([]any)
		if !yes || len(strokes) > 10000 {
			return E("invalid_argument", "蒙版笔画数组无效")
		}
		for _, raw := range strokes {
			stroke, yes := raw.(map[string]any)
			if !yes {
				return E("invalid_argument", "蒙版笔画无效")
			}
			if e := knownFields(stroke, "mode", "radius", "points"); e != nil {
				return e
			}
			if e := Required(stroke, "mode", "radius", "points"); e != nil {
				return e
			}
			if stroke["mode"] != "paint" && stroke["mode"] != "erase" {
				return E("invalid_argument", "蒙版笔画模式无效")
			}
			if e := boundedNumber(stroke, "radius", 0.001, 30000, false); e != nil {
				return e
			}
			points, yes := stroke["points"].([]any)
			if !yes || len(points) > 250000 {
				return E("invalid_argument", "蒙版点阵无效")
			}
			for _, raw := range points {
				point, yes := raw.(map[string]any)
				if !yes {
					return E("invalid_argument", "蒙版点无效")
				}
				if e := knownFields(point, "x", "y"); e != nil {
					return e
				}
				if e := Required(point, "x", "y"); e != nil {
					return e
				}
				if e := boundedNumber(point, "x", 0, Number(r, "width"), false); e != nil {
					return e
				}
				if e := boundedNumber(point, "y", 0, Number(r, "height"), false); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
