package domain

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func visualTestRow() Row { return DecodeRow(DefaultClipVisual()) }

func TestClipVisualStrictContract(t *testing.T) {
	for _, value := range []any{nil, (*ClipVisual)(nil)} {
		if got, e := ClipVisualFrom(value); e != nil || got != nil {
			t.Fatalf("legacy null: %v %+v", e, got)
		}
	}
	want := DefaultClipVisual()
	if got, e := ClipVisualFrom(want); e != nil || *got != want {
		t.Fatalf("neutral object: %v %+v", e, got)
	}
	cases := map[string]func(Row){
		"missing":          func(r Row) { delete(r, "opacityBP") },
		"unknown":          func(r Row) { r["rotation"] = 0 },
		"unknown-nested":   func(r Row) { r["crop"].(map[string]any)["rotation"] = 0 },
		"missing-zero":     func(r Row) { delete(r["position"].(map[string]any), "yBP") },
		"null-crop":        func(r Row) { r["crop"] = nil },
		"null-zero":        func(r Row) { r["crop"].(map[string]any)["leftBP"] = nil },
		"string":           func(r Row) { r["scaleBP"] = "10000" },
		"fraction":         func(r Row) { r["opacityBP"] = 9999.5 },
		"nan":              func(r Row) { r["opacityBP"] = math.NaN() },
		"infinite":         func(r Row) { r["scaleBP"] = math.Inf(1) },
		"version":          func(r Row) { r["version"] = 2 },
		"crop-negative":    func(r Row) { r["crop"].(map[string]any)["topBP"] = -1 },
		"crop-limit":       func(r Row) { r["crop"].(map[string]any)["topBP"] = 9901 },
		"empty-x":          func(r Row) { r["crop"] = Row{"leftBP": 5000, "rightBP": 5000, "topBP": 0, "bottomBP": 0} },
		"empty-y":          func(r Row) { r["crop"] = Row{"leftBP": 0, "rightBP": 0, "topBP": 5000, "bottomBP": 5000} },
		"position":         func(r Row) { r["position"] = Row{"xBP": 10001, "yBP": 0} },
		"small-scale":      func(r Row) { r["scaleBP"] = 2499 },
		"large-scale":      func(r Row) { r["scaleBP"] = 40001 },
		"negative-opacity": func(r Row) { r["opacityBP"] = -1 },
		"large-opacity":    func(r Row) { r["opacityBP"] = 10001 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := visualTestRow()
			change(r)
			if _, e := ClipVisualFrom(r); e == nil {
				t.Fatal("invalid visual accepted", r)
			}
		})
	}
	for _, value := range []any{true, 0, "", []any{}} {
		if _, e := ClipVisualFrom(value); e == nil {
			t.Fatal("non-object accepted")
		}
	}
	for _, opacity := range []int{0, 1, 10000} {
		v := want
		v.OpacityBP = opacity
		v.ScaleBP = 2500
		v.Position = ClipVisualPosition{-10000, 10000}
		v.Crop = ClipVisualCrop{LeftBP: 9900, RightBP: 99, TopBP: 9900, BottomBP: 99}
		if _, e := ClipVisualFrom(v); e != nil {
			t.Fatal(e)
		}
	}
}

func TestClipVisualGeometryKnownPixels(t *testing.T) {
	v := DefaultClipVisual()
	g, e := ResolveClipVisualGeometry(v, 160, 90, 1280, 720)
	want := ClipVisualGeometry{160, 90, ClipVisualRect{0, 0, 160, 90}, ClipVisualSize{1280, 720}, ClipVisualPoint{0, 0}}
	if e != nil || g != want {
		t.Fatalf("full source: %+v %v", g, e)
	}
	v.Crop = ClipVisualCrop{LeftBP: 2500, RightBP: 2500}
	v.ScaleBP, v.OpacityBP = 5000, 0
	v.Position = ClipVisualPosition{2500, -2500}
	g, e = ResolveClipVisualGeometry(v, 400, 200, 1000, 1000)
	want = ClipVisualGeometry{400, 200, ClipVisualRect{100, 0, 200, 200}, ClipVisualSize{500, 500}, ClipVisualPoint{500, 0}}
	if e != nil || g != want {
		t.Fatalf("crop/contain/scale/position: %+v %v", g, e)
	}
	v = DefaultClipVisual()
	v.Crop = ClipVisualCrop{LeftBP: 3333, RightBP: 3333, TopBP: 9900, BottomBP: 99}
	g, e = ResolveClipVisualGeometry(v, 7, 3, 9, 9)
	if e != nil || g.CropPixels != (ClipVisualRect{2, 2, 3, 1}) || g.ScaledPixels != (ClipVisualSize{9, 3}) || g.OverlayPixels != (ClipVisualPoint{0, 3}) {
		t.Fatalf("odd edge rounding: %+v %v", g, e)
	}
	v = DefaultClipVisual()
	v.ScaleBP = 40000
	v.Position = ClipVisualPosition{-10000, 10000}
	g, e = ResolveClipVisualGeometry(v, 1, 1, 3, 3)
	if e != nil || g.ScaledPixels != (ClipVisualSize{12, 12}) || g.OverlayPixels != (ClipVisualPoint{-7, -1}) {
		t.Fatalf("negative half ties: %+v %v", g, e)
	}
}

func TestClipVisualGeometrySafeLimitsAndRoundtrip(t *testing.T) {
	v := DefaultClipVisual()
	for _, dims := range [][4]int{{0, 1, 1, 1}, {1, 16385, 1, 1}, {1, 1, -1, 1}, {1, 1, 1, 16385}} {
		if _, e := ResolveClipVisualGeometry(v, dims[0], dims[1], dims[2], dims[3]); e == nil {
			t.Fatal("unsafe dimensions accepted")
		}
	}
	for _, w := range []int{1, 3, 101, 16384} {
		for _, h := range []int{1, 7, 16384} {
			for _, scale := range []int{2500, 10000, 40000} {
				v.ScaleBP = scale
				v.Crop = ClipVisualCrop{LeftBP: 9900, RightBP: 99, TopBP: 3333, BottomBP: 6666}
				g, e := ResolveClipVisualGeometry(v, w, h, 3840, 2160)
				if e != nil || g.CropPixels.Width < 1 || g.CropPixels.Height < 1 || g.CropPixels.X+g.CropPixels.Width > w || g.CropPixels.Y+g.CropPixels.Height > h || g.ScaledPixels.Width > 15360 || g.ScaledPixels.Height > 8640 {
					t.Fatalf("geometry bounds %+v %v", g, e)
				}
				b, _ := json.Marshal(v)
				var row Row
				_ = json.Unmarshal(b, &row)
				copy, e := ClipVisualFrom(row)
				if e != nil || !reflect.DeepEqual(v, *copy) {
					t.Fatal("JSON identity changed")
				}
			}
		}
	}
}

func TestClipVisualUseRestrictions(t *testing.T) {
	v := DefaultClipVisual()
	for _, item := range [][3]string{{"placeholder", "video", ""}, {"media", "audio", "video/mp4"}, {"media", "video", "audio/wav"}, {"media", "caption", "image/png"}} {
		if ValidateClipVisualUse(&v, item[0], item[1], item[2]) == nil {
			t.Fatal("unsupported use accepted", item)
		}
		if e := ValidateClipVisualUse(nil, item[0], item[1], item[2]); e != nil {
			t.Fatal("legacy use changed", e)
		}
	}
	for _, item := range [][3]string{{"media", "video", "video/mp4"}, {"media", "video", "image/png"}, {"media", "image", "image/jpeg"}} {
		if e := ValidateClipVisualUse(&v, item[0], item[1], item[2]); e != nil {
			t.Fatal(e)
		}
	}
}
