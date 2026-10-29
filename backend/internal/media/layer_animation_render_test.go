package media

import (
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/artboard"
	"orafo/internal/domain"
)

func TestLayerAnimationActualMP4MovesOriginalIndependentLayer(t *testing.T) {
	directory := os.Getenv("ORAFO_LAYER_ANIMATION_TEST_RENDERER")
	if directory == "" {
		t.Skip("requires actual fixed Canvas runtime package; no fake profile")
	}
	canvas, err := artboard.LocalNodeRenderer(directory)
	if err != nil {
		t.Fatal(err)
	}
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Fatal(err)
	}
	renderer := LayerAnimationRenderer{Canvas: canvas, FFmpeg: ff, FFprobe: probe}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	profile, err := renderer.Profile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	color := "#ff0000"
	doc := domain.DesignDocumentV1{Width: 128, Height: 96, Background: "#000000", Elements: []domain.DesignLayerV1{{ID: "square", Type: "rect", X: 8, Y: 20, Width: 16, Height: 16, Opacity: 1, Color: &color}}}
	request := domain.LayerAnimationRequestV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: domain.ID(), DesignEntityID: domain.ID(), DesignRevision: 1, DesignDigest: domain.RenderDigest(doc), DurationTick: 1000, FPS: 12, Tracks: []domain.LayerAnimationTrackV1{{LayerID: "square", Keyframes: []domain.LayerAnimationKeyframeV1{{Tick: 0, X: 8, Y: 20, Opacity: 1}, {Tick: 1000, X: 80, Y: 20, Opacity: 1}}}}}
	spec := domain.LayerAnimationSpecV1{Request: request, Design: doc, Assets: []domain.LayerAnimationAssetPinV1{}, ProfileDigest: domain.RenderDigest(profile)}
	work := t.TempDir()
	output, err := renderer.Render(ctx, spec, []artboard.Image{}, work)
	if err != nil {
		t.Fatal(err)
	}
	centroids := []float64{}
	for _, frame := range []string{"0", "11"} {
		path := filepath.Join(work, "decoded-"+frame+".png")
		cmd := exec.CommandContext(ctx, ff, "-nostdin", "-v", "error", "-i", output, "-vf", "select=eq(n\\,"+frame+")", "-frames:v", "1", "-y", path)
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(raw), err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		var sum, count int
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r > 45000 && g < 18000 && b < 18000 {
					sum += x
					count++
				}
			}
		}
		if count < 100 {
			t.Fatal("red independent layer missing", frame, count)
		}
		centroids = append(centroids, float64(sum)/float64(count))
	}
	if centroids[0] >= 25 || centroids[1] <= 65 {
		t.Fatal("video did not preserve the independently keyed motion", centroids)
	}
	if directory := os.Getenv("ORAFO_LAYER_ANIMATION_EVIDENCE"); directory != "" {
		if err = os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"animation.mp4", "decoded-0.png", "decoded-11.png"} {
			raw, err := os.ReadFile(filepath.Join(work, file))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(directory, file), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
