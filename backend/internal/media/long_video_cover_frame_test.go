package media

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func TestLongVideoActualSourceFrameIdentityPreciseTimeAndFullPixels(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "source.mp4")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-hide_banner", "-loglevel", "error", "-y", "-threads", "1", "-filter_threads", "1", "-f", "lavfi", "-i", "testsrc2=size=96x64:rate=25:duration=2", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2", "-c:v", "libx264", "-threads:v", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", "-t", "2", file)
	sha, n, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		t.Fatal(e)
	}
	pin := domain.TranscriptSource{EntityID: domain.ID(), EntityRevision: 1, TakeID: domain.ID(), TakeRevision: 1, AssetID: domain.ID(), SHA256: sha, Name: "synthetic frame fixture", MIME: "video/mp4", DurationTick: 2000, StartTick: 0, EndTick: 2000, Timebase: 1000}
	proof, e := CheckLongVideoSourceFile(ctx, pin, n, file)
	if e != nil {
		t.Fatal(e)
	}
	source := domain.LongVideoMethodSourceV1{Media: pin, Proof: proof}
	frame, e := ExtractLongVideoCoverFrame(ctx, file, source, 410, 400, 1000)
	if e != nil {
		t.Fatal(e)
	}
	tb, ok := new(big.Rat).SetString(frame.Timebase)
	if !ok {
		t.Fatal(frame)
	}
	at := new(big.Rat).Mul(tb, new(big.Rat).SetInt64(frame.ActualFramePTS))
	if at.Cmp(big.NewRat(11, 25)) != 0 {
		t.Fatal("actual decoded frame is not source frame 11", at)
	}
	img, e := png.Decode(bytes.NewReader(frame.PNG))
	if e != nil {
		t.Fatal(e)
	}
	actual := []byte{}
	for y := 0; y < 64; y++ {
		for x := 0; x < 96; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			actual = append(actual, byte(r>>8), byte(g>>8), byte(b>>8), byte(a>>8))
		}
	}
	expected := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-threads", "1", "-i", file, "-vf", `select=eq(n\,11)`, "-frames:v", "1", "-threads:v", "1", "-pix_fmt", "rgba", "-f", "rawvideo", "pipe:1")
	if !bytes.Equal(actual, expected) {
		t.Fatal("cover PNG differs from independently decoded complete original frame")
	}
	if frame.SourceSHA256 != sha || frame.SourceBytes != n || frame.RequestedSourceTick != 410 || frame.Width != 96 || frame.Height != 64 || !domain.ValidSHA256(frame.DecoderSHA256) || !domain.ValidSHA256(frame.SHA256) || frame.Size != len(frame.PNG) {
		t.Fatal("actual frame proof incomplete")
	}
	vertical := domain.DefaultClipVisual()
	vertical.Crop.LeftBP = 2500
	vertical.Crop.RightBP = 2500
	cropped, e := CropLongVideoCoverFrame(frame, vertical, 180, 320)
	if e != nil {
		t.Fatal(e)
	}
	landscape, e := CropLongVideoCoverFrame(frame, domain.DefaultClipVisual(), 320, 180)
	if e != nil {
		t.Fatal(e)
	}
	cropImage, e := png.Decode(bytes.NewReader(cropped.PNG))
	if e != nil {
		t.Fatal(e)
	}
	if cropImage.Bounds().Dx() != 48 || cropImage.Bounds().Dy() != 64 || cropped.Geometry.OverlayPixels.Y != 40 || cropped.Geometry.ScaledPixels.Width != 180 || landscape.Geometry.CropPixels.Width != 96 || cropped.SHA256 == landscape.SHA256 {
		t.Fatal("independent aspect crop geometry changed")
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 48; x++ {
			r, g, b, a := img.At(x+24, y).RGBA()
			rr, gg, bb, aa := cropImage.At(x, y).RGBA()
			if r != rr || g != gg || b != bb || a != aa {
				t.Fatal("cropped source pixels changed", x, y)
			}
		}
	}
	damaged := frame
	damaged.PNG = append([]byte(nil), frame.PNG...)
	damaged.PNG[len(damaged.PNG)/2] ^= 1
	if _, e = CropLongVideoCoverFrame(damaged, vertical, 180, 320); e == nil {
		t.Fatal("changed source frame accepted by crop")
	}
	for _, p := range [][3]int64{{-1, 0, 1000}, {1000, 0, 1000}, {410, 400, 420}} {
		if _, e = ExtractLongVideoCoverFrame(ctx, file, source, p[0], p[1], p[2]); e == nil {
			t.Fatal("out-of-cut actual frame accepted", p)
		}
	}
	bad := source
	bad.Proof.Width++
	if _, e = ExtractLongVideoCoverFrame(ctx, file, bad, 410, 400, 1000); e == nil {
		t.Fatal("foreign source proof accepted")
	}
	other := filepath.Join(t.TempDir(), "changed.mp4")
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	raw[len(raw)/2] ^= 1
	if e = os.WriteFile(other, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = ExtractLongVideoCoverFrame(ctx, other, source, 410, 400, 1000); e == nil {
		t.Fatal("changed original bytes accepted")
	}
	if dir := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); dir != "" {
		dir = filepath.Join(dir, t.Name())
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		body, _ := json.MarshalIndent(frame, "", "  ")
		if e = os.WriteFile(filepath.Join(dir, "source-frame-proof.json"), body, 0600); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "actual-source-frame.png"), frame.PNG, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
