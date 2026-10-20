package media

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func TestSeriesAdaptationSourceActualFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	pic := filepath.Join(dir, "actual.png")
	f, e := os.Create(pic)
	if e != nil {
		t.Fatal(e)
	}
	im := image.NewNRGBA(image.Rect(0, 0, 96, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 96; x++ {
			im.Set(x, y, color.NRGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	if e = png.Encode(f, im); e != nil {
		t.Fatal(e)
	}
	f.Close()
	hash, size, e := objectstore.HashFileContext(ctx, pic)
	if e != nil {
		t.Fatal(e)
	}
	compiler := NewPlanCompiler()
	pin := domain.SeriesAssetPinV1{AssetID: domain.ID(), ProjectID: domain.ID(), SHA256: hash, Size: size, MIMEType: "image/png", Name: "actual.png"}
	proof, e := compiler.VerifySeriesAssetFileV1(ctx, pin, pic)
	if e != nil {
		t.Fatal(e)
	}
	if proof.Image == nil || proof.Image.Width != 96 || proof.Image.Height != 64 || proof.AssetSHA256 != hash || proof.Size != size {
		t.Fatal("not actual PNG proof", proof)
	}
	video := filepath.Join(dir, "actual.mp4")
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=blue:s=128x96:r=25:d=2", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=24000:duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", video)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("local synthetic MP4: %v %s", e, b)
	}
	hash, size, e = objectstore.HashFileContext(ctx, video)
	if e != nil {
		t.Fatal(e)
	}
	pin.SHA256, pin.Size, pin.MIMEType = hash, size, "video/mp4"
	proof, e = compiler.VerifySeriesAssetFileV1(ctx, pin, video)
	if e != nil {
		t.Fatal(e)
	}
	hasVideo, hasAudio := false, false
	for _, s := range proof.Streams {
		if s.Type == "video" {
			hasVideo = s.Width == 128 && s.Height == 96 && domain.SeriesStreamCoversRangeV1(s, domain.SeriesTimeRangeV1{StartTick: 0, EndTick: 2000, Timebase: 1000})
			if domain.SeriesStreamCoversRangeV1(s, domain.SeriesTimeRangeV1{StartTick: 0, EndTick: 2001, Timebase: 1000}) {
				t.Fatal("phantom tail")
			}
		}
		hasAudio = hasAudio || s.Type == "audio"
	}
	if !hasVideo || !hasAudio {
		t.Fatal("actual tracks missing")
	}
	// Same compiler/memo, same filename, same byte count; hash must run first.
	raw, e := os.ReadFile(video)
	if e != nil {
		t.Fatal(e)
	}
	raw[len(raw)/2] ^= 1
	if e = os.WriteFile(video, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = compiler.VerifySeriesAssetFileV1(ctx, pin, video); e == nil {
		t.Fatal("memo hid changed actual bytes")
	}
}
