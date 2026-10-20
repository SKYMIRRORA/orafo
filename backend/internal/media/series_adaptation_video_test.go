package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func seriesActualVideoFixture(t *testing.T) (context.Context, domain.SeriesAdaptationInitialPlanV1, domain.SeriesVariantDraftV1, *PlanCompiler, PlanResolver, string) {
	t.Helper()
	ctx, done := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(done)
	root := t.TempDir()
	source := filepath.Join(root, "own-red-blue-master.mp4")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color=red:s=160x120:r=25:d=1", "-f", "lavfi", "-i", "color=blue:s=160x120:r=25:d=1", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1", "-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=1", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v];[2:a][3:a]concat=n=2:v=0:a=1[a]", "-map", "[v]", "-map", "[a]", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", source)
	h, size, e := objectstore.HashFileContext(ctx, source)
	if e != nil {
		t.Fatal(e)
	}
	c := NewPlanCompiler()
	streams, img, e := c.ProbeSource(ctx, h, source, "video/mp4")
	if e != nil {
		t.Fatal(e)
	}
	scope := domain.SeriesScopeV1{WorkspaceID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), ActorID: domain.ID()}
	asset := domain.SeriesAssetPinV1{AssetID: domain.ID(), ProjectID: scope.ProjectID, SHA256: h, Size: size, MIMEType: "video/mp4", Name: "自制红蓝与双音测试原件"}
	selection := domain.SeriesMasterSelectionV1{Kind: "media", Media: &domain.SeriesMediaSelectionV1{EntityID: domain.ID(), EntityRevision: 1, TakeID: domain.ID(), TakeRevision: 1, AssetID: asset.AssetID, SHA256: h, Range: domain.SeriesTimeRangeV1{EndTick: 2000, Timebase: 1000}}}
	master := domain.SeriesFrozenMasterV1{SchemaVersion: 1, Kind: "series-adaptation-master", Scope: scope, Selection: selection, Assets: []domain.SeriesFrozenAssetV1{{Pin: asset, Proof: domain.SeriesAssetProofV1{AssetSHA256: h, Size: size, Streams: streams, Image: img}}}, Fonts: []domain.SeriesFontProofV1{}}
	spec := domain.SeriesVariantSpecV1{Key: domain.ID(), Title: "明确倒序的竖版", Kind: "video", Width: 160, Height: 240, DurationMS: 2000, TextLanguage: "zh", AudioPolicy: "preserve", Format: "mp4", SafeArea: domain.SeriesSafeAreaV1{MinFontPixels: 13}, Specification: domain.SeriesSpecificationV1{Kind: "project-custom", Label: "测试作者明确规格", Revision: "1"}}
	input := domain.SeriesAdaptationInputV1{SchemaVersion: 1, Goal: "明确把后半段放在前面，完整保留原声与画面比例", SourceLanguage: "zh", Source: selection, Variants: []domain.SeriesVariantSpecV1{spec}, Budget: domain.SeriesAdaptationBudgetV1{MaxVideoMilliseconds: 6000, MaxCommands: 20, MaxRedosPerVariant: 2, WallTimeSeconds: 600}}
	p, e := domain.CompileSeriesAdaptationInitialPlanV1(domain.ID(), input, master, 1)
	if e != nil {
		t.Fatal(e)
	}
	d := domain.SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: spec.Key, MasterDigest: p.MasterDigest, TargetText: []domain.SeriesTextUnitV1{}, Alignment: []domain.SeriesAlignmentLinkV1{}, Omitted: []domain.SeriesOmittedUnitV1{}, Pieces: []domain.SeriesTimePieceV1{{ID: domain.ID(), Source: domain.SeriesTimeRangeV1{StartTick: 1000, EndTick: 2000, Timebase: 1000}, Target: domain.SeriesTimeRangeV1{EndTick: 1000, Timebase: 1000}}, {ID: domain.ID(), Source: domain.SeriesTimeRangeV1{EndTick: 1000, Timebase: 1000}, Target: domain.SeriesTimeRangeV1{StartTick: 1000, EndTick: 2000, Timebase: 1000}}}, Visuals: []domain.SeriesPieceVisualV1{}, Captions: []domain.SeriesCaptionPlacementV1{}, EmbeddedText: "none-observed", EmbeddedTextConfirmed: true}
	for _, piece := range d.Pieces {
		d.Visuals = append(d.Visuals, domain.SeriesPieceVisualV1{PieceID: piece.ID, Visual: domain.DefaultClipVisual()})
	}
	resolve := func(_ context.Context, s domain.RenderSource) (string, error) {
		if s.AssetID != asset.AssetID || s.SHA256 != h || s.Size != size {
			return "", errors.New("different frozen source")
		}
		return source, nil
	}
	return ctx, p, d, c, resolve, root
}

func TestSeriesAdaptationVideoActualPiecesContainEditableRoundtrip(t *testing.T) {
	ctx, p, d, c, resolve, root := seriesActualVideoFixture(t)
	compiled, snap, audit, e := CompileSeriesVideoV1(ctx, p, []domain.SeriesProtectionV1{}, d, c, resolve)
	if e != nil {
		t.Fatal(e)
	}
	before, _ := json.Marshal(p)
	out := filepath.Join(root, "variant.mp4")
	report, e := RenderFromPlanV3(ctx, compiled.Plan, resolve, out, c)
	if e != nil {
		t.Fatal(e)
	}
	decoded := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", out, "-map", "0:v:0", "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1")
	frameBytes := 160 * 240 * 3
	if len(decoded) != 50*frameBytes {
		t.Fatal("actual duration/frame count", len(decoded))
	}
	for i := 0; i < 50; i++ {
		frame := decoded[i*frameBytes : (i+1)*frameBytes]
		center := (120*160 + 80) * 3
		edge := (10*160 + 80) * 3
		red, blue := frame[center], frame[center+2]
		if i < 25 && (blue < 220 || red > 20) || i >= 25 && (red < 220 || blue > 20) {
			t.Fatal("multi-piece source time mapping wrong", i, red, blue)
		}
		for channel, want := range []int{17, 21, 27} {
			got := int(frame[edge+channel])
			if got < want-5 || got > want+5 {
				t.Fatal("contain/letterbox was distorted or cropped", i, channel, got)
			}
		}
	}
	// Strict editable snapshot round-trip is compiled and rendered through the
	// original engine, then an ordinary clip edit changes the actual output.
	raw, _ := json.Marshal(snap)
	var restored domain.Snapshot
	if json.Unmarshal(raw, &restored) != nil {
		t.Fatal("source project decode")
	}
	p2, e := c.CompileV3(ctx, restored, Options{Mode: "final", Width: 160, Height: 240}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	out2 := filepath.Join(root, "roundtrip.mp4")
	if _, e = RenderFromPlanV3(ctx, p2, resolve, out2, c); e != nil {
		t.Fatal(e)
	}
	rgb2 := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", out2, "-map", "0:v:0", "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1")
	if !bytes.Equal(decoded, rgb2) {
		t.Fatal("editable snapshot changed actual frames")
	}
	restored.Clips[0]["sourceInTick"] = int64(0)
	p3, e := c.CompileV3(ctx, restored, Options{Mode: "final", Width: 160, Height: 240}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	out3 := filepath.Join(root, "edited.mp4")
	if _, e = RenderFromPlanV3(ctx, p3, resolve, out3, c); e != nil {
		t.Fatal(e)
	}
	rgb3 := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", out3, "-map", "0:v:0", "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1")
	if bytes.Equal(decoded, rgb3) {
		t.Fatal("actual source-project edit did not change frames")
	}
	after, _ := json.Marshal(p)
	if !bytes.Equal(before, after) {
		t.Fatal("derivative changed fixed master")
	}
	if output := os.Getenv("ORAFO_SERIES_TEST_EVIDENCE_DIR"); output != "" {
		dir := filepath.Join(output, "video-roundtrip")
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, v := range map[string]any{"compilation.json": compiled, "source-project.json": snap, "source-audit.json": audit, "report.json": report, "proof.json": domain.Row{"decodedFrames": 50, "allFramesTimeMapAndLetterboxChecked": true, "roundtripRGBExact": true, "editedRGBChanged": true, "originalPlanUnchanged": true}} {
			parityWriteJSON(t, filepath.Join(dir, name), v)
		}
		for name, file := range map[string]string{"variant.mp4": out, "roundtrip.mp4": out2, "edited.mp4": out3} {
			b, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}
