package domain

import (
	"encoding/json"
	"math"
)

// These are editable image/text/rect layers from the existing design domain.
// There is no URL, HTML, script, arbitrary resource or provider payload field.
type ProductVisualDesignLayerV1 struct {
	ID            string         `json:"id"`
	Type          string         `json:"type"`
	X             float64        `json:"x"`
	Y             float64        `json:"y"`
	Width         float64        `json:"width"`
	Height        float64        `json:"height"`
	Opacity       float64        `json:"opacity"`
	Rotation      float64        `json:"rotation"`
	AssetID       string         `json:"assetId,omitempty"`
	Text          string         `json:"text,omitempty"`
	FontFamily    string         `json:"fontFamily,omitempty"`
	FontSize      float64        `json:"fontSize,omitempty"`
	FontWeight    int            `json:"fontWeight,omitempty"`
	LetterSpacing float64        `json:"letterSpacing,omitempty"`
	LineHeight    float64        `json:"lineHeight,omitempty"`
	Color         string         `json:"color,omitempty"`
	BrandRef      *BrandLayerRef `json:"brandRef,omitempty"`
}
type ProductVisualDesignPropertiesV1 struct {
	Width      int                          `json:"width"`
	Height     int                          `json:"height"`
	Background string                       `json:"background"`
	Elements   []ProductVisualDesignLayerV1 `json:"elements"`
}
type ProductVisualDesignRequestV1 struct {
	Action                 ProductVisualActionV1            `json:"action"`
	Kind                   string                           `json:"kind"`
	OutputSize             string                           `json:"outputSize"`
	ExpectedDesignRevision int64                            `json:"expectedDesignRevision"`
	Properties             *ProductVisualDesignPropertiesV1 `json:"properties,omitempty"`
	OriginalCommandID      string                           `json:"originalCommandId,omitempty"`
	Reason                 string                           `json:"reason"`
}

func (v ProductVisualDesignRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if (v.OutputSize != "square" && v.OutputSize != "portrait" && v.OutputSize != "landscape") || !productVisualText(v.Reason, 1, 400) {
		return E("product_visual_design_invalid", "明确输出尺寸与本次图层修改理由")
	}
	switch v.Kind {
	case "design.create":
		if v.Properties == nil || v.ExpectedDesignRevision != 0 || v.OriginalCommandID != "" {
			return E("product_visual_design_invalid", "首次构图必须提交完整图层")
		}
	case "design.update":
		if v.Properties == nil || v.ExpectedDesignRevision < 1 || v.OriginalCommandID != "" {
			return E("product_visual_design_invalid", "修改必须固定原设计版本与完整图层")
		}
	case "design.undo":
		if v.Properties != nil || v.ExpectedDesignRevision < 1 || !ValidProjectRecipeID(v.OriginalCommandID) {
			return E("product_visual_design_invalid", "撤回必须固定原命令与当前设计版本")
		}
	default:
		return E("product_visual_design_invalid", "未知商品构图操作")
	}
	if v.Properties != nil {
		return v.Properties.Validate()
	}
	return nil
}
func (v ProductVisualDesignPropertiesV1) Validate() error {
	if v.Width < 1 || v.Height < 1 || v.Width > 4320 || v.Height > 4320 || len(v.Elements) < 2 || len(v.Elements) > 64 || len(v.Background) != 7 || v.Background[0] != '#' {
		return E("product_visual_design_invalid", "画板尺寸、背景与图层不完整")
	}
	seen := map[string]bool{}
	for _, l := range v.Elements {
		if !ValidProjectRecipeID(l.ID) || seen[l.ID] || l.Width <= 0 || l.Height <= 0 || l.Opacity < 0 || l.Opacity > 1 || l.Rotation != 0 {
			return E("product_visual_design_invalid", "图层身份、尺寸或方向不支持")
		}
		seen[l.ID] = true
		for _, n := range []float64{l.X, l.Y, l.Width, l.Height, l.Opacity, l.FontSize, l.LetterSpacing, l.LineHeight} {
			if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 100000 {
				return E("product_visual_design_invalid", "图层数值无效")
			}
		}
		switch l.Type {
		case "image":
			if !ValidProjectRecipeID(l.AssetID) || l.Text != "" || l.FontFamily != "" || l.Color != "" || l.FontSize != 0 || l.FontWeight != 0 || l.LetterSpacing != 0 || l.LineHeight != 0 {
				return E("product_visual_design_invalid", "图片层只能固定原资产")
			}
		case "text":
			if l.AssetID != "" || !productVisualText(l.Text, 1, 120) || l.FontFamily == "" || l.FontSize < 1 || l.FontSize > 300 || l.BrandRef != nil {
				return E("product_visual_design_invalid", "文字层需要明确文字与字体")
			}
		case "rect":
			if l.AssetID != "" || l.Text != "" || l.FontFamily != "" || l.FontSize != 0 || l.FontWeight != 0 || l.LetterSpacing != 0 || l.LineHeight != 0 || l.BrandRef != nil {
				return E("product_visual_design_invalid", "矩形层不能携带其他资源")
			}
		default:
			return E("product_visual_design_invalid", "只允许图片、文字和矩形层")
		}
	}
	return nil
}
func (v ProductVisualDesignPropertiesV1) Row() Row {
	var out Row
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &out)
	// The request has no URL field. Existing Brand geometry requires its exact
	// local asset route, so only this deterministic cache value is materialized.
	for _, raw := range out["elements"].([]any) {
		layer := DecodeRow(raw)
		if layer["brandRef"] != nil {
			layer["url"] = "/api/v1/assets/" + String(layer, "assetId") + "/file"
			for k, v := range layer {
				raw.(map[string]any)[k] = v
			}
		}
	}
	return out
}

type ProductVisualDesignPlanV1 struct {
	SchemaVersion      int                          `json:"schemaVersion"`
	Kind               string                       `json:"kind"`
	Request            ProductVisualDesignRequestV1 `json:"request"`
	DesignID           string                       `json:"designId"`
	ProductLayerID     string                       `json:"productLayerId"`
	BackgroundLayerID  string                       `json:"backgroundLayerId"`
	Background         ProductVisualCandidateV1     `json:"background"`
	Command            Command                      `json:"command"`
	Changes            []Change                     `json:"changes"`
	ReadResources      []FilmResourceVersionV1      `json:"readResources"`
	RequiredEditLeases []LeaseResource              `json:"requiredEditLeases"`
	Digest             string                       `json:"digest"`
}

func (v *ProductVisualDesignLayerV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualDesignLayerV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"id", "type", "x", "y", "width", "height", "opacity", "rotation"}); e != nil {
		return e
	}
	*v = ProductVisualDesignLayerV1(p)
	return nil
}
func (v *ProductVisualDesignPropertiesV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualDesignPropertiesV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"width", "height", "background", "elements"}); e != nil {
		return e
	}
	*v = ProductVisualDesignPropertiesV1(p)
	return nil
}
func (v *ProductVisualDesignRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualDesignRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"action", "kind", "outputSize", "expectedDesignRevision", "reason"}); e != nil {
		return e
	}
	*v = ProductVisualDesignRequestV1(p)
	return nil
}
