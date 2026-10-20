package domain

import (
	"encoding/json"
	"math"
	"math/big"
	"reflect"
	"strings"
)

type SeriesSourceRegionV1 struct {
	Rect  ClipVisualRect    `json:"rect"`
	Range SeriesTimeRangeV1 `json:"range"`
}
type SeriesLayerProtectionV1 struct {
	LayerID string `json:"layerId"`
	// Bounds are output pixel coordinates. Moving a layer remains allowed only
	// inside the explicitly approved box; its content and appearance stay fixed.
	Bounds ClipVisualRect `json:"bounds"`
}
type SeriesProtectionV1 struct {
	ID          string                     `json:"id"`
	Kind        string                     `json:"kind"`
	VariantKeys []string                   `json:"variantKeys"`
	Reason      string                     `json:"reason"`
	Literal     *SeriesLiteralProtectionV1 `json:"literal,omitempty"`
	Interval    *SeriesTimeRangeV1         `json:"interval,omitempty"`
	Region      *SeriesSourceRegionV1      `json:"region,omitempty"`
	Layer       *SeriesLayerProtectionV1   `json:"layer,omitempty"`
}

func (v *SeriesProtectionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesProtectionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"id", "kind", "variantKeys", "reason"}, []string{"literal", "interval", "region", "layer"}); e != nil {
		return e
	}
	n := 0
	for _, ok := range []bool{p.Literal != nil, p.Interval != nil, p.Region != nil, p.Layer != nil} {
		if ok {
			n++
		}
	}
	if n != 1 {
		return seriesInvalid("每项保护只能明确一种规则")
	}
	switch p.Kind {
	case "literal-text":
		if p.Literal == nil {
			return seriesInvalid("文字保护缺少原文")
		}
	case "source-interval":
		if p.Interval == nil {
			return seriesInvalid("时间保护缺少原范围")
		}
	case "source-region":
		if p.Region == nil {
			return seriesInvalid("区域保护缺少实际坐标")
		}
	case "editable-layer":
		if p.Layer == nil {
			return seriesInvalid("图层保护缺少原图层")
		}
	default:
		return seriesInvalid("不支持的内容保护")
	}
	*v = SeriesProtectionV1(p)
	return nil
}
func (v *SeriesSourceRegionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesSourceRegionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"rect", "range"}, nil); e != nil {
		return e
	}
	if e := seriesProtectionRectJSON(raw, "rect"); e != nil {
		return e
	}
	*v = SeriesSourceRegionV1(p)
	return nil
}
func (v *SeriesLayerProtectionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesLayerProtectionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"layerId", "bounds"}, nil); e != nil {
		return e
	}
	if e := seriesProtectionRectJSON(raw, "bounds"); e != nil {
		return e
	}
	*v = SeriesLayerProtectionV1(p)
	return nil
}
func seriesProtectionRectJSON(raw []byte, key string) error {
	var values map[string]json.RawMessage
	if e := json.Unmarshal(raw, &values); e != nil {
		return e
	}
	var rect ClipVisualRect
	return seriesJSON(values[key], &rect, []string{"x", "y", "width", "height"}, nil)
}
func seriesRectIn(r ClipVisualRect, width, height int) bool {
	return r.X >= 0 && r.Y >= 0 && r.Width > 0 && r.Height > 0 && r.X <= width-r.Width && r.Y <= height-r.Height
}
func SeriesMasterVisualV1(m SeriesFrozenMasterV1) (int, int, SeriesTimeRangeV1, error) {
	if _, e := SeriesMasterDigestV1(m); e != nil {
		return 0, 0, SeriesTimeRangeV1{}, e
	}
	if m.Design != nil {
		return m.Design.Properties.Width, m.Design.Properties.Height, SeriesTimeRangeV1{}, nil
	}
	var id string
	var source SeriesTimeRangeV1
	if m.Program != nil {
		id = m.Program.AssetID
		source = m.Selection.Program.Range
	} else {
		id = m.Selection.Media.AssetID
		source = m.Selection.Media.Range
	}
	for _, a := range m.Assets {
		if a.Pin.AssetID == id {
			for _, s := range a.Proof.Streams {
				if s.Type == "video" && SeriesStreamCoversRangeV1(s, source) {
					return s.Width, s.Height, source, nil
				}
			}
		}
	}
	return 0, 0, source, seriesInvalid("原画面实际尺寸或范围缺失")
}
func ValidateSeriesProtectionsV1(p SeriesAdaptationInitialPlanV1, rules []SeriesProtectionV1) error {
	if len(rules) > 480 {
		return seriesInvalid("保护项过多，请明确实际需要保留的内容")
	}
	width, height, master, e := SeriesMasterVisualV1(p.Master)
	if e != nil {
		return e
	}
	variants := map[string]SeriesVariantSpecV1{}
	for _, v := range p.Input.Variants {
		variants[v.Key] = v
	}
	units := map[string]SeriesTextUnitV1{}
	for _, v := range p.TextUnits {
		units[v.Unit.ID] = v.Unit
	}
	seen := map[string]bool{}
	for _, r := range rules {
		raw, e := json.Marshal(r)
		var strict SeriesProtectionV1
		if e != nil || json.Unmarshal(raw, &strict) != nil || !ValidProjectRecipeID(r.ID) || seen[r.ID] || !seriesText(r.Reason, 1, 1000) || len(r.VariantKeys) < 1 || len(r.VariantKeys) > len(variants) {
			return seriesInvalid("保护身份、说明或适用版本不完整")
		}
		seen[r.ID] = true
		keys := map[string]bool{}
		for _, key := range r.VariantKeys {
			v, ok := variants[key]
			if !ok || keys[key] {
				return seriesInvalid("保护引用了未纳入或重复的版本")
			}
			keys[key] = true
			switch r.Kind {
			case "literal-text":
				l := r.Literal
				u, ok := units[l.SourceUnitID]
				if !ok || l.ID != r.ID || !seriesText(l.Literal, 1, 8000) || !strings.Contains(u.Text, l.Literal) {
					return seriesInvalid("禁改词必须来自明确原文单元")
				}
			case "source-interval":
				if v.Kind != "video" || seriesSourceRange(*r.Interval) != nil || r.Interval.StartTick < master.StartTick || r.Interval.EndTick > master.EndTick {
					return seriesInvalid("必须保留的时间范围不属于此视频版")
				}
			case "source-region":
				g := r.Region
				if p.Master.Design != nil || seriesSourceRange(g.Range) != nil || g.Range.StartTick < master.StartTick || g.Range.EndTick > master.EndTick || !seriesRectIn(g.Rect, width, height) {
					return seriesInvalid("区域保护不属于实际原画面与固定区间")
				}
			case "editable-layer":
				if p.Master.Design == nil || v.Kind == "video" || !seriesRectIn(r.Layer.Bounds, v.Width, v.Height) {
					return seriesInvalid("图层保护需要原可编辑画板和本版有效区域")
				}
				found := false
				for _, l := range p.Master.Design.Properties.Elements {
					found = found || l.ID == r.Layer.LayerID && !l.Hidden && l.Opacity > 0
				}
				if !found {
					return seriesInvalid("受保护的原图层不存在或不可见")
				}
			}
		}
	}
	return nil
}

// This checks actual integer crop/scale/placement geometry. It deliberately
// does not claim pixel identity, optical readability or human recognition.
func CheckSeriesRegionGeometryV1(region ClipVisualRect, visual ClipVisual, width, height, outWidth, outHeight int) error {
	if !seriesRectIn(region, width, height) || visual.OpacityBP != 10000 {
		return E("series_protection_conflict", "受保护画面不能透明或越出原件")
	}
	g, e := ResolveClipVisualGeometry(visual, width, height, outWidth, outHeight)
	if e != nil {
		return e
	}
	c := g.CropPixels
	if region.X < c.X || region.Y < c.Y || region.X+region.Width > c.X+c.Width || region.Y+region.Height > c.Y+c.Height {
		return E("series_protection_conflict", "当前裁切移除了必须保留的原画面区域")
	}
	inside := func(start, size, cropStart, cropSize, scaled, offset, limit int) bool {
		a := new(big.Int).Add(new(big.Int).Mul(big.NewInt(int64(start-cropStart)), big.NewInt(int64(scaled))), new(big.Int).Mul(big.NewInt(int64(offset)), big.NewInt(int64(cropSize))))
		b := new(big.Int).Add(new(big.Int).Mul(big.NewInt(int64(start+size-cropStart)), big.NewInt(int64(scaled))), new(big.Int).Mul(big.NewInt(int64(offset)), big.NewInt(int64(cropSize))))
		max := new(big.Int).Mul(big.NewInt(int64(limit)), big.NewInt(int64(cropSize)))
		return a.Sign() >= 0 && b.Cmp(max) <= 0
	}
	if !inside(region.X, region.Width, c.X, c.Width, g.ScaledPixels.Width, g.OverlayPixels.X, outWidth) || !inside(region.Y, region.Height, c.Y, c.Height, g.ScaledPixels.Height, g.OverlayPixels.Y, outHeight) {
		return E("series_protection_conflict", "必须保留的原画面区域被移出本版画幅")
	}
	return nil
}
func CheckSeriesProtectedLayerV1(original, actual SeriesDesignLayerV1, bounds ClipVisualRect) error {
	if original.ID != actual.ID || actual.Hidden || actual.Opacity != original.Opacity {
		return E("series_protection_conflict", "受保护图层不可隐藏或改变透明度")
	}
	a, b := original, actual
	a.X, a.Y, a.Width, a.Height = 0, 0, 0, 0
	b.X, b.Y, b.Width, b.Height = 0, 0, 0, 0
	if !reflect.DeepEqual(a, b) {
		return E("series_protection_conflict", "受保护图层的原文、图片、字体或外观已变化")
	}
	if original.Type == "image" && math.Abs(actual.Width/actual.Height-original.Width/original.Height) > 1e-9 {
		return E("series_protection_conflict", "受保护图片必须保持原比例，不能拉伸变形")
	}
	x, y, width, height := seriesLayerBounds(actual)
	if x < float64(bounds.X) || y < float64(bounds.Y) || x+width > float64(bounds.X+bounds.Width) || y+height > float64(bounds.Y+bounds.Height) {
		return E("series_protection_conflict", "受保护图层越出明确允许的位置范围")
	}
	return nil
}

func seriesLayerBounds(v SeriesDesignLayerV1) (float64, float64, float64, float64) {
	a := v.Rotation * math.Pi / 180
	w := math.Abs(math.Cos(a))*v.Width + math.Abs(math.Sin(a))*v.Height
	h := math.Abs(math.Sin(a))*v.Width + math.Abs(math.Cos(a))*v.Height
	return v.X + (v.Width-w)/2, v.Y + (v.Height-h)/2, w, h
}

// An unchanged layer could otherwise be covered by a newly added rectangle or
// text. The conservative rotated bounds forbid such overlap. This proves graph
// visibility, not pixel identity or human readability; those remain real render
// and human-review checks.
func CheckSeriesProtectedLayerVisibilityV1(board SeriesDesignDocumentV1, id string) error {
	index := -1
	for i, l := range board.Elements {
		if l.ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return E("series_protection_conflict", "受保护图层不存在")
	}
	x, y, w, h := seriesLayerBounds(board.Elements[index])
	for _, later := range board.Elements[index+1:] {
		if later.Hidden || later.Opacity == 0 {
			continue
		}
		a, b, c, d := seriesLayerBounds(later)
		if a < x+w && a+c > x && b < y+h && b+d > y {
			return E("series_protection_conflict", "其他图层遮住了受保护原件，请调整位置或顺序")
		}
	}
	return nil
}
