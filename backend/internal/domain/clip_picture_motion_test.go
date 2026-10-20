package domain

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
)

func pictureMotionFixture() ClipPictureMotionSampleInput {
	return ClipPictureMotionSampleInput{
		Visual:      ClipVisual{Version: 1, Crop: ClipVisualCrop{LeftBP: 1234, TopBP: 901, RightBP: 777, BottomBP: 1313}, Position: ClipVisualPosition{XBP: -1733, YBP: 733}, ScaleBP: 8500, OpacityBP: 6500},
		Motion:      ClipPictureMotion{Version: 1, Timebase: 1000, Interpolation: PictureMotionInterpolation, BasisDurationTick: 1001, End: ClipPictureMotionEnd{Position: ClipVisualPosition{XBP: 2467, YBP: -967}, ScaleBP: 13250}},
		SourceWidth: 257, SourceHeight: 131, OutputWidth: 320, OutputHeight: 180, StartTick: 17, DurationTick: 1001,
	}
}

func assertPictureMotionCode(t *testing.T, err error, code string) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
}

func TestPictureMotionParseStrictVersionedIntent(t *testing.T) {
	fixture := pictureMotionFixture()
	good, err := ClipPictureMotionFrom(fixture.Motion)
	if err != nil || good == nil || *good != fixture.Motion {
		t.Fatalf("round trip: %+v %v", good, err)
	}
	for _, v := range []any{nil, (*ClipPictureMotion)(nil), json.RawMessage("null")} {
		if got, err := ClipPictureMotionFrom(v); err != nil || got != nil {
			t.Fatalf("null: %+v %v", got, err)
		}
	}
	for _, item := range []struct {
		name string
		edit func(Row)
	}{
		{"missing-zero-offset", func(r Row) { delete(r, "offsetTick") }},
		{"unknown-top-field", func(r Row) { r["keyframes"] = []any{} }},
		{"nested-null", func(r Row) { r["end"] = nil }},
		{"nested-unknown", func(r Row) { r["end"].(map[string]any)["rotation"] = 0 }},
		{"missing-axis", func(r Row) { delete(r["end"].(map[string]any)["position"].(map[string]any), "xBP") }},
		{"null-axis", func(r Row) { r["end"].(map[string]any)["position"].(map[string]any)["xBP"] = nil }},
		{"string-number", func(r Row) { r["offsetTick"] = "0" }},
		{"fraction", func(r Row) { r["offsetTick"] = 0.5 }},
		{"NaN", func(r Row) { r["offsetTick"] = math.NaN() }},
		{"overflow", func(r Row) { r["offsetTick"] = json.Number("9223372036854775808") }},
		{"version", func(r Row) { r["version"] = 2 }},
		{"timebase", func(r Row) { r["timebase"] = 48000 }},
		{"easing", func(r Row) { r["interpolation"] = "ease-in" }},
		{"zero-basis", func(r Row) { r["basisDurationTick"] = 0 }},
		{"long-basis", func(r Row) { r["basisDurationTick"] = 3600001 }},
		{"negative-offset", func(r Row) { r["offsetTick"] = -1 }},
		{"empty-window", func(r Row) { r["offsetTick"] = 1001 }},
		{"end-x-range", func(r Row) { r["end"].(map[string]any)["position"].(map[string]any)["xBP"] = -10001 }},
		{"end-y-range", func(r Row) { r["end"].(map[string]any)["position"].(map[string]any)["yBP"] = 10001 }},
		{"scale-range", func(r Row) { r["end"].(map[string]any)["scaleBP"] = 40001 }},
	} {
		t.Run(item.name, func(t *testing.T) {
			r := DecodeRow(fixture.Motion)
			item.edit(r)
			_, err := ClipPictureMotionFrom(r)
			assertPictureMotionCode(t, err, "picture_motion_invalid")
		})
	}
	fixture.Motion.End = ClipPictureMotionEnd{Position: fixture.Visual.Position, ScaleBP: fixture.Visual.ScaleBP}
	if got, err := ClipPictureMotionFrom(fixture.Motion); err != nil || got == nil {
		t.Fatalf("equal endpoints retain explicit motion: %+v %v", got, err)
	}
}

func TestPictureMotionIndependentFirstMiddleLastAndDigest(t *testing.T) {
	in := pictureMotionFixture()
	for _, want := range []struct {
		k, q          int64
		xBP, yBP, sBP int
		w, h, x, y    int
	}{{1, 23, -1636, 694, 8609, 275, 137, -30, 34}, {13, 503, 377, -121, 10887, 348, 173, -2, 1}, {25, 983, 2391, -936, 13165, 421, 210, 26, -32}} {
		got, err := ResolveClipPictureMotionSample(in, want.k)
		if err != nil {
			t.Fatal(err)
		}
		if got.FrameIndex != want.k || got.OffsetTick != want.q || got.Visual.Position != (ClipVisualPosition{XBP: want.xBP, YBP: want.yBP}) || got.Visual.ScaleBP != want.sBP || got.Visual.OpacityBP != 6500 || got.Geometry.CropPixels != (ClipVisualRect{X: 31, Y: 11, Width: 207, Height: 103}) || got.Geometry.ScaledPixels != (ClipVisualSize{Width: want.w, Height: want.h}) || got.Geometry.OverlayPixels != (ClipVisualPoint{X: want.x, Y: want.y}) {
			t.Fatalf("k=%d: %+v", want.k, got)
		}
	}
	meta, err := WalkClipPictureMotionSamples(in, nil)
	if err != nil || meta.Policy != PictureMotionSamplingPolicy || meta.SampleCount != 25 || meta.SampleDigest != "079e012664f8cf975a804f1d29079a7515bc9d332cfe8874d76a182019c6d461" {
		t.Fatalf("independent Node digest: %+v %v", meta, err)
	}
	end, err := ResolveClipPictureMotionVisual(in.Visual, in.Motion, 1001)
	if err != nil || end.Position != in.Motion.End.Position || end.ScaleBP != in.Motion.End.ScaleBP {
		t.Fatalf("authored endpoint: %+v %v", end, err)
	}
	for _, k := range []int64{-1, 0, 26, math.MaxInt64} {
		_, err := ResolveClipPictureMotionSample(in, k)
		assertPictureMotionCode(t, err, "picture_motion_window_invalid")
	}
}

func TestPictureMotionSignedHalfTiesAndLargeBounds(t *testing.T) {
	in := pictureMotionFixture()
	in.Motion.BasisDurationTick = 2
	for _, item := range []struct{ a, b, want int }{{-1, 0, 0}, {-2, -1, -1}, {0, 1, 1}, {-10000, 10000, 0}} {
		in.Visual.Position.XBP, in.Motion.End.Position.XBP = item.a, item.b
		v, err := ResolveClipPictureMotionVisual(in.Visual, in.Motion, 1)
		if err != nil || v.Position.XBP != item.want {
			t.Fatalf("half %+v: %+v %v", item, v, err)
		}
	}
	in.Motion.BasisDurationTick = MaxPictureMotionDurationTick
	in.Visual.Position = ClipVisualPosition{XBP: -10000, YBP: 10000}
	in.Visual.ScaleBP = 40000
	in.Motion.End = ClipPictureMotionEnd{Position: ClipVisualPosition{XBP: 10000, YBP: -10000}, ScaleBP: 2500}
	v, err := ResolveClipPictureMotionVisual(in.Visual, in.Motion, 1800000)
	if err != nil || v.Position != (ClipVisualPosition{}) || v.ScaleBP != 21250 {
		t.Fatalf("large exact products: %+v %v", v, err)
	}
}

func pictureMotionRows(t *testing.T, in ClipPictureMotionSampleInput) []ClipPictureMotionSample {
	t.Helper()
	rows := []ClipPictureMotionSample{}
	if _, err := WalkClipPictureMotionSamples(in, func(v ClipPictureMotionSample) error { rows = append(rows, v); return nil }); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestPictureMotionTrimSplitMovePreserveWindow(t *testing.T) {
	in := pictureMotionFixture()
	before := in.Motion
	original := pictureMotionRows(t, in)
	left, right := in, in
	l, err := TrimClipPictureMotion(&in.Motion, in.DurationTick, 0, 509)
	if err != nil {
		t.Fatal(err)
	}
	r, err := TrimClipPictureMotion(&in.Motion, in.DurationTick, 509, 492)
	if err != nil {
		t.Fatal(err)
	}
	left.Motion, left.DurationTick = *l, 509
	right.Motion, right.StartTick, right.DurationTick = *r, 526, 492
	if got := append(pictureMotionRows(t, left), pictureMotionRows(t, right)...); !reflect.DeepEqual(got, original) {
		t.Fatal("split restarted or re-quantized original motion")
	}
	trim, err := TrimClipPictureMotion(&in.Motion, in.DurationTick, 203, 600)
	if err != nil {
		t.Fatal(err)
	}
	crop := in
	crop.Motion, crop.StartTick, crop.DurationTick = *trim, 220, 600
	want := []ClipPictureMotionSample{}
	for _, row := range original {
		if row.FrameIndex >= 6 && row.FrameIndex < 21 {
			want = append(want, row)
		}
	}
	if !reflect.DeepEqual(pictureMotionRows(t, crop), want) || in.Motion != before {
		t.Fatal("trim must preserve original anchors and each overlapping sample")
	}
	_, err = TrimClipPictureMotion(trim, 600, 0, 601)
	assertPictureMotionCode(t, err, "picture_motion_extend_required")
	aligned, unaligned := in, in
	aligned.StartTick, unaligned.StartTick = 57, 28
	for i, row := range pictureMotionRows(t, aligned) {
		row.FrameIndex--
		if row != original[i] {
			t.Fatal("40ms move changed motion")
		}
	}
	phase := pictureMotionRows(t, unaligned)
	if phase[0].OffsetTick != 12 || phase[0].Visual == original[0].Visual {
		t.Fatal("non-frame move must sample new phase without rewriting anchors")
	}
}

func TestPictureMotionZeroOneFrameAndCancellation(t *testing.T) {
	in := pictureMotionFixture()
	in.Motion.BasisDurationTick, in.DurationTick, in.StartTick = 1, 1, 1
	meta, err := WalkClipPictureMotionSamples(in, func(ClipPictureMotionSample) error { t.Fatal("zero-frame visitor called"); return nil })
	if err != nil || meta.SampleCount != 0 || meta.SampleDigest != "b4a52079ca5925a1a451c7032999df08800b45b8573995af2563be8658b8fd1b" {
		t.Fatalf("empty digest: %+v %v", meta, err)
	}
	in.StartTick = 0
	rows := pictureMotionRows(t, in)
	if len(rows) != 1 || rows[0].Visual != in.Visual {
		t.Fatal("one frame must use original start, not end")
	}
	in = pictureMotionFixture()
	stop := errors.New("cancelled visitor")
	calls := 0
	meta, err = WalkClipPictureMotionSamples(in, func(ClipPictureMotionSample) error { calls++; return stop })
	if !errors.Is(err, stop) || calls != 1 || meta != (PictureMotionSamplingV1{}) {
		t.Fatalf("cancelled digest must not look complete: %+v calls=%d %v", meta, calls, err)
	}
}

func TestPictureMotionBudgetsAndWindowFailClosed(t *testing.T) {
	for _, item := range []struct {
		name string
		edit func(*ClipPictureMotionSampleInput)
		code string
	}{
		{"no-visual", func(v *ClipPictureMotionSampleInput) { v.Visual.Version = 0 }, "invalid_clip_visual"},
		{"bad-window", func(v *ClipPictureMotionSampleInput) { v.Motion.OffsetTick = 1 }, "picture_motion_window_invalid"},
		{"negative-start", func(v *ClipPictureMotionSampleInput) { v.StartTick = -1 }, "picture_motion_window_invalid"},
		{"end-overflow", func(v *ClipPictureMotionSampleInput) { v.StartTick = math.MaxInt64 }, "picture_motion_window_invalid"},
		{"source-zero", func(v *ClipPictureMotionSampleInput) { v.SourceWidth = 0 }, "picture_motion_budget_exceeded"},
		{"source-area", func(v *ClipPictureMotionSampleInput) { v.SourceWidth, v.SourceHeight = 8192, 8192 }, "picture_motion_budget_exceeded"},
		{"source-width", func(v *ClipPictureMotionSampleInput) { v.SourceWidth = 16385 }, "picture_motion_budget_exceeded"},
		{"output-area", func(v *ClipPictureMotionSampleInput) { v.OutputWidth, v.OutputHeight = 8192, 8192 }, "picture_motion_budget_exceeded"},
		{"transformed-area", func(v *ClipPictureMotionSampleInput) {
			v.OutputWidth, v.OutputHeight = 4096, 4096
			v.Visual.ScaleBP, v.Motion.End.ScaleBP = 40000, 40000
		}, "picture_motion_budget_exceeded"},
		{"empty-window-source-still-checked", func(v *ClipPictureMotionSampleInput) {
			v.StartTick, v.DurationTick, v.Motion.BasisDurationTick, v.SourceHeight = 1, 1, 1, 0
		}, "picture_motion_budget_exceeded"},
	} {
		t.Run(item.name, func(t *testing.T) {
			in := pictureMotionFixture()
			item.edit(&in)
			_, err := WalkClipPictureMotionSamples(in, nil)
			assertPictureMotionCode(t, err, item.code)
		})
	}
	in := pictureMotionFixture()
	assertPictureMotionCode(t, ValidateClipPictureMotion(&in.Motion, nil, in.DurationTick), "picture_motion_visual_required")
	if err := ValidateClipPictureMotion(nil, nil, -1); err != nil {
		t.Fatalf("legacy nil motion must leave legacy validators in charge: %v", err)
	}
}

func TestPictureMotionSnapshotRelationshipAndExactTiming(t *testing.T) {
	in := pictureMotionFixture()
	clip := Row{"id": "clip", "entityId": "entity", "trackId": "track", "takeId": "take", "kind": "media", "visual": in.Visual, "pictureMotion": in.Motion, "startTick": int64(17), "durationTick": int64(1001), "timebase": 1000, "sourceTimebase": 1000, "playbackRate": Row{"numerator": 1, "denominator": 1}}
	snap := Snapshot{Clips: []Row{clip}, Tracks: []Row{{"id": "track", "kind": "video"}}, Takes: []Row{{"id": "take", "entityId": "entity", "assetId": "asset"}}, Assets: []Row{{"id": "asset", "mimeType": "image/png"}}}
	if err := ValidateClipPictureMotionForClip(snap, clip); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name string
		edit func(*Snapshot, Row)
		code string
	}{
		{"missing-track", func(s *Snapshot, r Row) { r["trackId"] = "missing" }, "picture_motion_source_unsupported"},
		{"wrong-take-entity", func(s *Snapshot, r Row) { r["entityId"] = "other" }, "picture_motion_source_unsupported"},
		{"missing-asset", func(s *Snapshot, r Row) { s.Assets = nil }, "picture_motion_source_unsupported"},
		{"duplicate-asset", func(s *Snapshot, r Row) { s.Assets = append(s.Assets, s.Assets[0]) }, "picture_motion_source_unsupported"},
		{"video", func(s *Snapshot, r Row) { s.Assets[0]["mimeType"] = "video/mp4" }, "picture_motion_source_unsupported"},
		{"gif", func(s *Snapshot, r Row) { s.Assets[0]["mimeType"] = "image/gif" }, "picture_motion_source_unsupported"},
		{"audio-track", func(s *Snapshot, r Row) { s.Tracks[0]["kind"] = "audio" }, "picture_motion_source_unsupported"},
		{"rate", func(s *Snapshot, r Row) { r["playbackRate"] = 2 }, "picture_motion_source_unsupported"},
		{"scalar-unit-rate", func(s *Snapshot, r Row) { r["playbackRate"] = 1 }, "picture_motion_source_unsupported"},
		{"rate-numerator", func(s *Snapshot, r Row) { r["playbackRate"] = Row{"numerator": 2, "denominator": 1} }, "picture_motion_source_unsupported"},
		{"rate-denominator", func(s *Snapshot, r Row) { r["playbackRate"] = Row{"numerator": 1, "denominator": 2} }, "picture_motion_source_unsupported"},
		{"rate-unreduced", func(s *Snapshot, r Row) { r["playbackRate"] = Row{"numerator": 2, "denominator": 2} }, "picture_motion_source_unsupported"},
		{"rate-extra-field", func(s *Snapshot, r Row) { r["playbackRate"] = Row{"numerator": 1, "denominator": 1, "extra": 0} }, "picture_motion_source_unsupported"},
		{"rate-fraction", func(s *Snapshot, r Row) {
			r["playbackRate"] = Row{"numerator": json.Number("1.00000000000000001"), "denominator": 1}
		}, "picture_motion_source_unsupported"},
		{"rate-string-numerator", func(s *Snapshot, r Row) { r["playbackRate"] = Row{"numerator": "1", "denominator": 1} }, "picture_motion_source_unsupported"},
		{"string-rate", func(s *Snapshot, r Row) { r["playbackRate"] = "1" }, "picture_motion_source_unsupported"},
		{"wrong-timebase", func(s *Snapshot, r Row) { r["timebase"] = 25 }, "picture_motion_source_unsupported"},
		{"string-start", func(s *Snapshot, r Row) { r["startTick"] = "17" }, "picture_motion_window_invalid"},
		{"nil-start", func(s *Snapshot, r Row) { r["startTick"] = nil }, "picture_motion_window_invalid"},
		{"missing-start", func(s *Snapshot, r Row) { delete(r, "startTick") }, "picture_motion_window_invalid"},
		{"fractional-time", func(s *Snapshot, r Row) { r["durationTick"] = 1000.5 }, "picture_motion_window_invalid"},
		{"invalid-json-number", func(s *Snapshot, r Row) { r["startTick"] = json.Number("bad") }, "picture_motion_window_invalid"},
		{"sub-float-fraction", func(s *Snapshot, r Row) { r["durationTick"] = json.Number("1001.00000000000001") }, "picture_motion_window_invalid"},
		{"max-int-time", func(s *Snapshot, r Row) { r["startTick"] = int64(math.MaxInt64) }, "picture_motion_window_invalid"},
	} {
		t.Run(item.name, func(t *testing.T) {
			b, _ := json.Marshal(snap)
			var s Snapshot
			if err := json.Unmarshal(b, &s); err != nil {
				t.Fatal(err)
			}
			r := s.Clips[0]
			item.edit(&s, r)
			assertPictureMotionCode(t, ValidateClipPictureMotionForClip(s, r), item.code)
		})
	}
}

func TestPictureMotionAggregateBudgetBoundaryAndDetails(t *testing.T) {
	if err := ValidatePictureMotionBudget(100000, 32*1024*1024); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name                               string
		samples, graphBytes, actual, limit int64
	}{{"motionSamples", 100001, 0, 100001, 100000}, {"filterGraphBytes", 100000, 32*1024*1024 + 1, 32*1024*1024 + 1, 32 * 1024 * 1024}, {"motionSamples", 150 * 90000, 0, 13500000, 100000}} {
		err := ValidatePictureMotionBudget(item.samples, item.graphBytes)
		assertPictureMotionCode(t, err, "picture_motion_budget_exceeded")
		var e *Error
		if !errors.As(err, &e) || !reflect.DeepEqual(e.Details, Row{"budget": item.name, "actual": item.actual, "limit": item.limit}) {
			t.Fatalf("budget details: %+v", e)
		}
	}
	for _, pair := range [][2]int64{{-1, 0}, {0, -1}} {
		assertPictureMotionCode(t, ValidatePictureMotionBudget(pair[0], pair[1]), "picture_motion_invalid")
	}
}
