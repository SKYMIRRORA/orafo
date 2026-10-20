package domain

import (
	"encoding/hex"
	"encoding/json"
	"math"
)

// The same editable image/text/rect vocabulary as the existing design editor.
// Unsupported layers are rejected, never flattened or silently discarded.
type SeriesDesignLayerV1 struct {
	ID            string  `json:"id"`
	Type          string  `json:"type"`
	X             float64 `json:"x"`
	Y             float64 `json:"y"`
	Width         float64 `json:"width"`
	Height        float64 `json:"height"`
	Opacity       float64 `json:"opacity"`
	Rotation      float64 `json:"rotation"`
	Hidden        bool    `json:"hidden,omitempty"`
	AssetID       string  `json:"assetId,omitempty"`
	Text          string  `json:"text,omitempty"`
	FontFamily    string  `json:"fontFamily,omitempty"`
	FontSize      float64 `json:"fontSize,omitempty"`
	FontWeight    int     `json:"fontWeight,omitempty"`
	LetterSpacing float64 `json:"letterSpacing,omitempty"`
	LineHeight    float64 `json:"lineHeight,omitempty"`
	Color         string  `json:"color,omitempty"`
}
type SeriesDesignDocumentV1 struct {
	Width      int                   `json:"width"`
	Height     int                   `json:"height"`
	Background string                `json:"background"`
	Elements   []SeriesDesignLayerV1 `json:"elements"`
}

func seriesColor(v string) bool {
	if len(v) != 7 && len(v) != 9 {
		return false
	}
	if v[0] != '#' {
		return false
	}
	_, e := hex.DecodeString(v[1:])
	return e == nil
}
func (v SeriesDesignDocumentV1) Validate() error {
	if v.Width < 16 || v.Height < 16 || v.Width > 4320 || v.Height > 4320 || v.Width*v.Height > 16777216 || !seriesColor(v.Background) || len(v.Elements) < 1 || len(v.Elements) > 64 {
		return seriesInvalid("可编辑画板尺寸、背景或图层不受支持")
	}
	seen := map[string]bool{}
	for _, l := range v.Elements {
		if !ValidProjectRecipeID(l.ID) || seen[l.ID] || l.Width <= 0 || l.Height <= 0 || l.Opacity < 0 || l.Opacity > 1 || l.Rotation != 0 {
			return seriesInvalid("原图层身份或几何无法完整保存")
		}
		seen[l.ID] = true
		for _, n := range []float64{l.X, l.Y, l.Width, l.Height, l.Opacity, l.FontSize, l.LetterSpacing, l.LineHeight} {
			if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 100000 {
				return seriesInvalid("图层数值无效")
			}
		}
		switch l.Type {
		case "image":
			if !ValidProjectRecipeID(l.AssetID) || l.Text != "" || l.FontFamily != "" || l.FontSize != 0 || l.Color != "" || l.FontWeight != 0 || l.LineHeight != 0 || l.LetterSpacing != 0 {
				return seriesInvalid("图片层只能引用原资产")
			}
		case "text":
			if l.AssetID != "" || !seriesText(l.Text, 1, 8000) || l.FontFamily == "" || l.FontSize < 1 || l.FontSize > 300 || l.LineHeight <= 0 || !seriesColor(l.Color) || (l.FontWeight != 400 && l.FontWeight != 700) {
				return seriesInvalid("文字层需要明确原文、字体与排版")
			}
		case "rect":
			if l.AssetID != "" || l.Text != "" || l.FontFamily != "" || l.FontSize != 0 || l.FontWeight != 0 || l.LineHeight != 0 || l.LetterSpacing != 0 || !seriesColor(l.Color) {
				return seriesInvalid("矩形图层含不支持的内容")
			}
		default:
			return seriesInvalid("原件含当前无法往返编辑的图层，请保留原件并明确补齐")
		}
	}
	return nil
}
func (v *SeriesDesignDocumentV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesDesignDocumentV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"width", "height", "background", "elements"}, nil); e != nil {
		return e
	}
	*v = SeriesDesignDocumentV1(p)
	return v.Validate()
}
func (v *SeriesDesignLayerV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesDesignLayerV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"id", "type", "x", "y", "width", "height", "opacity", "rotation"}, []string{"hidden", "assetId", "text", "fontFamily", "fontSize", "fontWeight", "letterSpacing", "lineHeight", "color"}); e != nil {
		return e
	}
	*v = SeriesDesignLayerV1(p)
	return nil
}
func SeriesDesignDocumentDigestV1(v SeriesDesignDocumentV1) (string, error) {
	if e := v.Validate(); e != nil {
		return "", e
	}
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return ScriptHash(string(b)), nil
}
