package media

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func TestSeriesAdaptationActualVideoFrameContainIdentityAndTamper(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "own-red-blue.mp4")
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color=red:s=160x120:r=25:d=1", "-f", "lavfi", "-i", "color=blue:s=160x120:r=25:d=1", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]", "-map", "[v]", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", file)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	hash, n, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		t.Fatal(e)
	}
	project := domain.ID()
	pin := domain.SeriesAssetPinV1{AssetID: domain.ID(), ProjectID: project, SHA256: hash, Size: n, MIMEType: "video/mp4", Name: "自制原片.mp4"}
	compiler := NewPlanCompiler()
	proof, e := compiler.VerifySeriesAssetFileV1(ctx, pin, file)
	if e != nil {
		t.Fatal(e)
	}
	m := domain.SeriesFrozenMasterV1{SchemaVersion: 1, Kind: "series-adaptation-master", Scope: domain.SeriesScopeV1{WorkspaceID: domain.ID(), ProjectID: project, BranchID: domain.ID(), ActorID: domain.ID()}, Selection: domain.SeriesMasterSelectionV1{Kind: "media", Media: &domain.SeriesMediaSelectionV1{EntityID: domain.ID(), EntityRevision: 1, TakeID: domain.ID(), TakeRevision: 1, AssetID: pin.AssetID, SHA256: hash, Range: domain.SeriesTimeRangeV1{EndTick: 2000, Timebase: 1000}}}, Assets: []domain.SeriesFrozenAssetV1{{Pin: pin, Proof: proof}}, Fonts: []domain.SeriesFontProofV1{}}
	masterHash, e := domain.SeriesMasterDigestV1(m)
	if e != nil {
		t.Fatal(e)
	}
	plan := domain.SeriesAdaptationInitialPlanV1{InvocationID: domain.ID(), Master: m, MasterDigest: masterHash}
	spec := domain.SeriesVariantSpecV1{Key: domain.ID(), Kind: "cover", Width: 160, Height: 240}
	tick := int64(500)
	visual := domain.DefaultClipVisual()
	draft := domain.SeriesVariantDraftV1{VariantKey: spec.Key, MasterDigest: masterHash, FrameTick: &tick, FrameVisual: &visual}
	resolve := func(context.Context, domain.RenderSource) (string, error) { return file, nil }
	first, raw, e := ExtractSeriesFrameV1(ctx, plan, draft, spec, compiler, resolve)
	if e != nil {
		t.Fatal(e)
	}
	img, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	if dir := os.Getenv("ORAFO_SERIES_TEST_EVIDENCE_DIR"); dir != "" {
		dir = filepath.Join(dir, "actual-frame-pixels")
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "red-500ms.png"), raw, 0600); e != nil {
			t.Fatal(e)
		}
		original, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "own-red-blue.mp4"), original, 0600); e != nil {
			t.Fatal(e)
		}
	}
	r, g, b, _ := img.At(80, 120).RGBA()
	if r < 60000 || g > 2000 || b > 2000 {
		t.Fatal("did not extract actual red interval", r, g, b)
	}
	r, g, b, _ = img.At(80, 5).RGBA()
	if r>>8 != 17 || g>>8 != 21 || b>>8 != 27 {
		t.Fatal("contain letterbox differs", r, g, b)
	}
	second, again, e := ExtractSeriesFrameV1(ctx, plan, draft, spec, compiler, resolve)
	if e != nil || first.Pin != second.Pin || !bytes.Equal(raw, again) {
		t.Fatal("fixed pixels nondeterministic", e)
	}
	tick = 1500
	third, blue, e := ExtractSeriesFrameV1(ctx, plan, draft, spec, compiler, resolve)
	if e != nil || third.Pin.AssetID == first.Pin.AssetID || bytes.Equal(raw, blue) {
		t.Fatal("new time reused old frame", e)
	}
	blueImage, e := png.Decode(bytes.NewReader(blue))
	if e != nil {
		t.Fatal(e)
	}
	r, g, b, _ = blueImage.At(80, 120).RGBA()
	if b < 60000 || r > 2000 || g > 2000 {
		t.Fatal("did not extract actual blue interval", r, g, b)
	}
	if dir := os.Getenv("ORAFO_SERIES_TEST_EVIDENCE_DIR"); dir != "" {
		if e = os.WriteFile(filepath.Join(dir, "actual-frame-pixels", "blue-1500ms.png"), blue, 0600); e != nil {
			t.Fatal(e)
		}
	}
	tick = 2000
	if _, _, e = ExtractSeriesFrameV1(ctx, plan, draft, spec, compiler, resolve); e == nil {
		t.Fatal("exclusive original range tail accepted")
	}
	tick = 500
	before, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	before[len(before)/2] ^= 1
	if e = os.WriteFile(file, before, 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = ExtractSeriesFrameV1(ctx, plan, draft, spec, compiler, resolve); e == nil {
		t.Fatal("memo hid changed original bytes")
	}
}
