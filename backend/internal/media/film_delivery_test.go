package media

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// Technical delivery fixture, deliberately coloured cards and test tones. This
// proves the actual compiler/FFmpeg file and local-edit scope, not AI animation,
// voice quality, HTTP admission, Temporal, or a completed user's story.
func TestFilmDeliveryReal30SecondsAndThirdShotOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("real FFmpeg delivery excluded by -short")
	}
	for _, bin := range []string{env("ORAFO_FFMPEG", "ffmpeg"), env("ORAFO_FFPROBE", "ffprobe")} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skipf("external tool required: %s", bin)
		}
	}
	root := os.Getenv("ORAFO_FILM_DELIVERY_EVIDENCE")
	if root == "" {
		root = t.TempDir()
	} else {
		var e error
		root, e = filepath.Abs(root)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = os.Stat(root); !os.IsNotExist(e) {
			t.Fatal("evidence directory must be new")
		}
		if e = os.MkdirAll(root, 0700); e != nil {
			t.Fatal(e)
		}
	}
	ctx, done := context.WithTimeout(context.Background(), 5*time.Minute)
	defer done()
	sources := map[string]paritySource{}
	add := func(name, file, mime string, n int) {
		sha, size, e := objectstore.HashFile(file)
		if e != nil {
			t.Fatal(e)
		}
		sources[name] = paritySource{Name: name, Path: file, MIME: mime, ID: parityID(1000 + n*3), Entity: parityID(1001 + n*3), Take: parityID(1002 + n*3), SHA: sha, Size: size}
	}
	for i, color := range []string{"red", "green", "blue", "yellow", "magenta", "cyan", "orange"} {
		name := fmt.Sprintf("synthetic-shot-%d", i+1)
		file := filepath.Join(root, name+".mp4")
		parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color="+color+":s=320x180:r=25:d=6", "-an", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", file)
		add(name, file, "video/mp4", i)
	}
	for i, frequency := range []float64{440, 660, 880} {
		name := fmt.Sprintf("synthetic-line-%d", i+1)
		file := filepath.Join(root, name+".wav")
		parityWAV(t, file, 3, func(n int) float64 { return .04 * math.Sin(2*math.Pi*frequency*float64(n)/48000) })
		add(name, file, "audio/wav", i+7)
	}
	clips := []parityClip{}
	for i := 0; i < 6; i++ {
		clips = append(clips, parityClip{Source: fmt.Sprintf("synthetic-shot-%d", i+1), Start: int64(i * 5000), In: 100, Duration: 5000, Rate: integerRat(1), Gain: 0})
	}
	starts, lengths := []int64{900, 6100, 21000}, []int64{2200, 1400, 2800}
	for i := range starts {
		clips = append(clips, parityClip{Source: fmt.Sprintf("synthetic-line-%d", i+1), Start: starts[i], Duration: lengths[i], Rate: integerRat(1), Gain: 1})
	}
	snap := paritySnapshot(sources, clips)
	for i := 6; i < 9; i++ {
		snap.Tracks[i]["kind"] = "audio"
	}
	for i, text := range []string{"我找不到家了。", "跟着我。", "这次，我给你照亮。"} {
		snap.Captions = append(snap.Captions, domain.Row{"id": parityID(1500 + i), "timelineId": snap.Project.TimelineID, "workspaceId": snap.Project.WorkspaceID, "projectId": snap.Project.ID, "branchId": snap.Project.BranchID, "revision": int64(1), "startTick": starts[i], "endTick": starts[i] + lengths[i], "timebase": int64(1000), "text": text})
	}
	resolve := func(ctx context.Context, want domain.RenderSource) (string, error) {
		for _, source := range sources {
			if source.ID == want.AssetID {
				return source.Path, ctx.Err()
			}
		}
		return "", domain.E("source_changed", "synthetic fixture source missing")
	}
	c := NewPlanCompiler()
	opt := Options{Mode: "final", Width: 1920, Height: 1080}
	plan, e := c.Compile(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	if plan.SchemaVersion != 2 || len(plan.Visuals) != 6 || len(plan.Captions) != 3 || plan.Output.FrameCount != 750 || plan.Output.OutputDurationTick != 30000 {
		t.Fatal("incorrect 30s fixed plan", plan.Output)
	}
	firstFile := filepath.Join(root, "synthetic-30s-v1.mp4")
	first, e := RenderFromPlan(ctx, plan, resolve, firstFile, c)
	if e != nil {
		t.Fatal(e)
	}
	if first.Width != 1920 || first.Height != 1080 || first.Format != "mp4/h264/aac" || first.DurationSeconds != 30 {
		t.Fatal("actual output differs", first)
	}
	// Replace only the third usage's source. The other usage, clip and caption
	// rows remain byte-identical; entity-level adoption is not used as a rewrite.
	revised := cloneMotionSnapshot(t, snap)
	nextSource := sources["synthetic-shot-7"]
	third := revised.Clips[2]
	third["entityId"], third["takeId"] = nextSource.Entity, nextSource.Take
	extra := paritySnapshot(sources, []parityClip{{Source: "synthetic-shot-7", Duration: 5000, Rate: integerRat(1), Gain: 0}})
	revised.Entities = append(revised.Entities, extra.Entities...)
	revised.Takes = append(revised.Takes, extra.Takes...)
	revised.Assets = append(revised.Assets, extra.Assets...)
	revised.Project.Revision++
	revised.Project.BranchHeadRevision++
	revised.Clips[2]["revision"] = int64(2)
	next, e := c.Compile(ctx, revised, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	if next.PlanDigest == plan.PlanDigest {
		t.Fatal("changed third shot retained old plan")
	}
	for i := range snap.Clips {
		if i != 2 && domain.RenderDigest(snap.Clips[i]) != domain.RenderDigest(revised.Clips[i]) {
			t.Fatalf("unrelated usage %d changed", i)
		}
	}
	if domain.RenderDigest(snap.Captions) != domain.RenderDigest(revised.Captions) {
		t.Fatal("unrelated subtitles changed")
	}
	secondFile := filepath.Join(root, "synthetic-30s-v2-third-only.mp4")
	second, e := RenderFromPlan(ctx, next, resolve, secondFile, c)
	if e != nil {
		t.Fatal(e)
	}
	if second.Output.SHA256 == first.Output.SHA256 {
		t.Fatal("third shot replacement had no actual file effect")
	}
	for _, at := range []int{2, 7, 12, 17, 22, 27} {
		pixel := func(file string) []byte {
			return parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-ss", fmt.Sprint(at), "-i", file, "-frames:v", "1", "-vf", "crop=2:2:0:0,format=rgb24", "-f", "rawvideo", "-")
		}
		same := string(pixel(firstFile)) == string(pixel(secondFile))
		if same == (at == 12) {
			t.Fatalf("unexpected picture difference at %ds", at)
		}
	}
	pcm1, samples := parityDecode(t, ctx, firstFile)
	pcm2, _ := parityDecode(t, ctx, secondFile)
	if string(pcm1) != string(pcm2) {
		t.Fatal("third visual replacement changed the audio")
	}
	for i, frequency := range []float64{440, 660, 880} {
		a := float64(starts[i])/1000 + .2
		if parityTone(samples, a, a+.5, frequency) < .02 {
			t.Fatalf("line %d missing from actual AAC", i+1)
		}
	}
	parityWriteJSON(t, filepath.Join(root, "technical-delivery.json"), domain.Row{"syntheticMedia": true, "providerCalls": 0, "first": first, "second": second, "changedUsageId": snap.Clips[2]["id"], "unchangedOtherUsages": 8, "unchangedSubtitles": 3})
}
