package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSeriesAdaptationProtectedRegionUsesActualCropAndOutputGeometry(t *testing.T) {
	region := ClipVisualRect{X: 100, Y: 100, Width: 500, Height: 300}
	visual := DefaultClipVisual()
	if e := CheckSeriesRegionGeometryV1(region, visual, 1280, 720, 720, 1280); e != nil {
		t.Fatal("complete contain with letterbox lost protected region", e)
	}
	cropped := visual
	cropped.Crop.LeftBP = 2000
	if e := CheckSeriesRegionGeometryV1(region, cropped, 1280, 720, 720, 1280); e == nil {
		t.Fatal("portrait crop erased protected content")
	}
	moved := visual
	moved.Position.XBP = 10000
	if e := CheckSeriesRegionGeometryV1(region, moved, 1280, 720, 720, 1280); e == nil {
		t.Fatal("uncropped but offscreen region accepted")
	}
	faded := visual
	faded.OpacityBP = 0
	if e := CheckSeriesRegionGeometryV1(region, faded, 1280, 720, 720, 1280); e == nil {
		t.Fatal("invisible region accepted")
	}
}
func TestSeriesAdaptationProtectionMustBelongToIncludedVersionAndActualOriginal(t *testing.T) {
	input, master := seriesPlanFixture(t)
	plan, e := CompileSeriesAdaptationInitialPlanV1(ID(), input, master, 1)
	if e != nil {
		t.Fatal(e)
	}
	rule := SeriesProtectionV1{ID: ID(), Kind: "source-region", VariantKeys: []string{input.Variants[0].Key}, Reason: "原招牌完整保留", Region: &SeriesSourceRegionV1{Rect: ClipVisualRect{X: 10, Y: 20, Width: 600, Height: 200}, Range: SeriesTimeRangeV1{StartTick: 0, EndTick: 30000, Timebase: 1000}}}
	if e = ValidateSeriesProtectionsV1(plan, []SeriesProtectionV1{rule}); e != nil {
		t.Fatal(e)
	}
	rule.VariantKeys = []string{ID()}
	if e = ValidateSeriesProtectionsV1(plan, []SeriesProtectionV1{rule}); e == nil {
		t.Fatal("unselected version protected instead of actual output")
	}
	rule.VariantKeys = []string{input.Variants[0].Key}
	rule.Region.Rect.Width = 2000
	if e = ValidateSeriesProtectionsV1(plan, []SeriesProtectionV1{rule}); e == nil {
		t.Fatal("fabricated source region")
	}
	raw, _ := json.Marshal(rule)
	raw = []byte(strings.Replace(string(raw), `"rect":{`, `"rect":{"claimChecked":true,`, 1))
	var decoded SeriesProtectionV1
	if json.Unmarshal(raw, &decoded) == nil {
		t.Fatal("unknown protected geometry property")
	}
	rule.Region.Rect.Width = 600
	rule.Layer = &SeriesLayerProtectionV1{LayerID: ID(), Bounds: ClipVisualRect{Width: 200, Height: 200}}
	raw, _ = json.Marshal(rule)
	if json.Unmarshal(raw, &decoded) == nil {
		t.Fatal("multiple protection union branches")
	}
}
func TestSeriesAdaptationProtectedLayerAllowsBoundedRepositionNotTextOrAssetSubstitution(t *testing.T) {
	original := SeriesDesignLayerV1{ID: ID(), Type: "text", X: 10, Y: 10, Width: 400, Height: 100, Opacity: 1, Text: "ORAFO 原作者事实", FontFamily: "noto-sans-sc-v1", FontSize: 24, FontWeight: 400, LineHeight: 1.2, Color: "#111111"}
	moved := original
	moved.X = 20
	moved.Y = 30
	bounds := ClipVisualRect{Width: 640, Height: 480}
	if e := CheckSeriesProtectedLayerV1(original, moved, bounds); e != nil {
		t.Fatal(e)
	}
	changed := moved
	changed.Text = "虚构新事实"
	if e := CheckSeriesProtectedLayerV1(original, changed, bounds); e == nil {
		t.Fatal("new text reused old protection")
	}
	changed = moved
	changed.FontSize = 8
	if e := CheckSeriesProtectedLayerV1(original, changed, bounds); e == nil {
		t.Fatal("automatic shrink of protected text")
	}
	changed = moved
	changed.X = 500
	if e := CheckSeriesProtectedLayerV1(original, changed, bounds); e == nil {
		t.Fatal("out of bounds protected layer")
	}
	image := SeriesDesignLayerV1{ID: ID(), Type: "image", Width: 200, Height: 100, Opacity: 1, AssetID: ID()}
	changed = image
	changed.Width = 300
	if e := CheckSeriesProtectedLayerV1(image, changed, bounds); e == nil {
		t.Fatal("distorted protected original")
	}
	changed.Height = 150
	if e := CheckSeriesProtectedLayerV1(image, changed, bounds); e != nil {
		t.Fatal(e)
	}
	changed.AssetID = ID()
	if e := CheckSeriesProtectedLayerV1(image, changed, bounds); e == nil {
		t.Fatal("different original asset")
	}
}
