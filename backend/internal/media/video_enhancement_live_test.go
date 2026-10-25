package media

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

type videoEnhancementLiveAssets struct {
	file       string
	imports    int
	output     string
	provenance domain.Row
}

func (s *videoEnhancementLiveAssets) Resolve(context.Context, data.Principal, string) (string, error) {
	return s.file, nil
}
func (s *videoEnhancementLiveAssets) RegisterOperationInBranchWithProvenance(_ context.Context, _ data.Principal, _ string, _ string, entity, operationID, _ string, _ string, r io.Reader, provenance domain.Row) (domain.Asset, domain.Take, error) {
	s.imports++
	b, e := io.ReadAll(r)
	if e != nil {
		return domain.Asset{}, domain.Take{}, e
	}
	if e = os.WriteFile(s.output, b, 0600); e != nil {
		return domain.Asset{}, domain.Take{}, e
	}
	s.provenance = provenance
	assetID := domain.ID()
	return domain.Asset{ID: assetID, SHA256: referenceSHA(b), Size: int64(len(b)), URL: "/api/v1/assets/" + assetID + "/file"}, domain.Take{ID: domain.ID(), EntityID: entity, AssetID: assetID, Status: "candidate", Selected: false}, nil
}

// Opt-in proof of real upstream AI inference. The registrar here is a bounded
// in-memory test adapter; this test does not claim database/HTTP/UI acceptance.
func TestVideoEnhancementRealEngines(t *testing.T) {
	if os.Getenv("ORAFO_VIDEO_ENHANCEMENT_LIVE") != "1" {
		t.Skip("set explicit live-local flag with official RIFE and Real-ESRGAN binaries/models")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	config := VideoEnhancementConfigFromEnv()
	profile, e := config.profile(ctx, VideoSmoothing)
	if e != nil {
		t.Fatal(e)
	}
	fixture := t.TempDir()
	input := filepath.Join(fixture, "source.mp4")
	if _, e = videoEnhancementRun(ctx, profile, fixture, profile.FFmpeg, []string{"-v", "error", "-nostdin", "-f", "lavfi", "-i", "testsrc2=size=32x32:rate=10:duration=0.4", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=0.4", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", input}); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name, kind string
		fps, scale int
	}{{"rife-60fps", VideoSmoothing, 60, 0}, {"esrgan-2x", VideoUpscaler, 0, 2}, {"esrgan-4x", VideoUpscaler, 0, 4}} {
		t.Run(tc.name, func(t *testing.T) {
			s, p, base := videoEnhancementFixture(t)
			s.Config = config
			raw, e := os.ReadFile(input)
			if e != nil {
				t.Fatal(e)
			}
			store := s.Store.(*videoEnhancementTestStore)
			store.snapshot.Assets[0]["sha256"] = referenceSHA(raw)
			store.snapshot.Assets[0]["size"] = int64(len(raw))
			registrar := &videoEnhancementLiveAssets{file: input, output: filepath.Join(fixture, tc.name+".mp4")}
			s.Assets = registrar
			in := VideoEnhancementPrepare{OperationID: domain.ID(), BranchID: base.BranchID, SourceAssetID: base.Source.AssetID, Kind: tc.kind, TargetFPS: tc.fps, Scale: tc.scale}
			op, e := s.Prepare(ctx, p, base.ProjectID, in)
			if e != nil {
				t.Fatal(e)
			}
			if op.State != "prepared" || op.SourceFacts.AudioStreams != 1 {
				t.Fatalf("prepared facts: %+v", op)
			}
			out, e := s.Execute(ctx, p, base.ProjectID, base.BranchID, op.ID, op.Digest)
			if e != nil {
				t.Fatal(e)
			}
			if out.State != "succeeded" || out.Output == nil || registrar.imports != 1 {
				t.Fatalf("real inference not succeeded: %+v imports=%d", out, registrar.imports)
			}
			if out.Output.Facts.AudioStreams != 1 || out.Output.Facts.DurationMS < 350 || out.Output.Facts.DurationMS > 450 {
				t.Fatalf("real media facts changed: %+v", out.Output.Facts)
			}
			if tc.kind == VideoSmoothing && out.Output.Facts.Frames != 24 {
				t.Fatal(out.Output.Facts)
			}
			if tc.kind == VideoUpscaler && (out.Output.Facts.Width != 32*tc.scale || out.Output.Facts.Height != 32*tc.scale) {
				t.Fatal(out.Output.Facts)
			}
			prior, e := s.Execute(ctx, p, base.ProjectID, base.BranchID, op.ID, op.Digest)
			if e != nil || prior.State != "succeeded" || registrar.imports != 1 {
				t.Fatalf("replay re-executed: %+v %v", prior, e)
			}
			t.Logf("real %s: %dx%d frames=%d fps=%d/%d audio=%d duration=%dms bytes=%d sha256=%s; same-ID replay imports=%d", out.Engine, out.Output.Facts.Width, out.Output.Facts.Height, out.Output.Facts.Frames, out.Output.Facts.FPSNumerator, out.Output.Facts.FPSDenominator, out.Output.Facts.AudioStreams, out.Output.Facts.DurationMS, out.Output.Size, out.Output.SHA256, registrar.imports)
		})
	}
}
