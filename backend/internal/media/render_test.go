package media

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) (domain.Snapshot, map[string]string) {
	t.Helper()
	paths := map[string]string{}
	for _, item := range []struct {
		id string
		c  color.RGBA
	}{{"red", color.RGBA{220, 25, 20, 255}}, {"blue", color.RGBA{20, 30, 220, 255}}} {
		p := filepath.Join(t.TempDir(), item.id+".png")
		img := image.NewRGBA(image.Rect(0, 0, 320, 180))
		for y := 0; y < 180; y++ {
			for x := 0; x < 320; x++ {
				img.Set(x, y, item.c)
			}
		}
		f, e := os.Create(p)
		if e != nil {
			t.Fatal(e)
		}
		png.Encode(f, img)
		f.Close()
		paths[item.id] = p
	}
	s := domain.Snapshot{Project: domain.Project{Revision: 9}, Entities: []domain.Row{{"id": "same-shot", "title": "校准镜头"}}, Assets: []domain.Row{{"id": "red", "mimeType": "image/png"}, {"id": "blue", "mimeType": "image/png"}}, Takes: []domain.Row{{"id": "take-red", "entityId": "same-shot", "assetId": "red", "selected": false}, {"id": "take-blue", "entityId": "same-shot", "assetId": "blue", "selected": true}}, Tracks: []domain.Row{{"id": "v1", "kind": "video", "order": 0}}, Captions: []domain.Row{{"id": "caption", "startTick": 0, "endTick": 400, "timebase": 1000, "text": "测试字幕 Caption"}}}
	for i, id := range []string{"take-red", "take-blue"} {
		s.Clips = append(s.Clips, domain.Row{"id": id + "-usage", "entityId": "same-shot", "takeId": id, "trackId": "v1", "kind": "media", "startTick": i * 500, "durationTick": 500, "sourceInTick": 0, "timebase": 1000, "sourceTimebase": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1})
	}
	return s, paths
}
func TestFinalRejectsPlaceholdersAndForeignTakes(t *testing.T) {
	s, _ := fixture(t)
	s.Clips[0]["kind"] = "placeholder"
	if Validate(s, Options{"final", 320, 180}) == nil {
		t.Fatal("placeholder accepted as final")
	}
	if e := Validate(s, Options{"animatic", 320, 180}); e != nil {
		t.Fatal(e)
	}
	s.Clips[0]["kind"] = "media"
	s.Takes[0]["entityId"] = "another-shot"
	if Validate(s, Options{"final", 320, 180}) == nil {
		t.Fatal("foreign take accepted")
	}
}
func TestVideoPreflightRejectsUnreviewedCaptions(t *testing.T) {
	s, _ := fixture(t)
	s.Captions[0]["sourceAnchor"] = domain.Row{"needsReview": true, "usageId": "take-red-usage"}
	for _, mode := range []string{"final", "animatic"} {
		err := Validate(s, Options{mode, 320, 180})
		if e, ok := err.(*domain.Error); !ok || e.Code != "caption_review_required" {
			t.Fatalf("%s: %v", mode, err)
		}
	}
	delete(s.Captions[0], "sourceAnchor")
	if err := Validate(s, Options{"final", 320, 180}); err != nil {
		t.Fatal(err)
	}
}
func TestRealFFmpegRespectsIndependentUsageReferences(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip("ffmpeg not installed")
	}
	s, paths := fixture(t)
	p := filepath.Join(t.TempDir(), "actual.mp4")
	report, e := Render(context.Background(), s, func(_ context.Context, id string) (string, error) { return paths[id], nil }, p, Options{"final", 320, 180})
	if e != nil {
		t.Fatal(e)
	}
	if report.SnapshotRevision != 9 || report.Frames != 25 || report.PlaceholderCount != 0 {
		t.Fatalf("bad report %+v", report)
	}
	for _, test := range []struct {
		at      string
		channel int
	}{{"0.20", 0}, {"0.72", 2}} {
		b, e := exec.Command("ffmpeg", "-v", "error", "-ss", test.at, "-i", p, "-frames:v", "1", "-vf", "crop=2:2:10:10", "-f", "rawvideo", "-pix_fmt", "rgb24", "-").Output()
		if e != nil {
			t.Fatal(e)
		}
		if len(b) < 3 || b[test.channel] < 160 {
			t.Fatalf("wrong source at %s: %v", test.at, b)
		}
	}
}
