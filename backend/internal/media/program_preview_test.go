package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func programPreviewFixture(t *testing.T, root string) (domain.RenderPlan, PlanResolver, *PlanCompiler, map[string]paritySource) {
	t.Helper()
	ctx, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	video := filepath.Join(root, "synthetic-video.mp4")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=s=160x160:r=25:d=2", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", video)
	picture := filepath.Join(root, "synthetic-overlay.png")
	img := image.NewRGBA(image.Rect(0, 0, 160, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 160; x++ {
			img.SetRGBA(x, y, color.RGBA{20, 180, 80, 255})
		}
	}
	f, e := os.Create(picture)
	if e != nil {
		t.Fatal(e)
	}
	e = png.Encode(f, img)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	sources := map[string]paritySource{}
	for i, item := range []struct{ name, path, mime string }{{"video", video, "video/mp4"}, {"image", picture, "image/png"}} {
		sha, size, err := objectstore.HashFileContext(ctx, item.path)
		if err != nil {
			t.Fatal(err)
		}
		sources[item.name] = paritySource{Name: "明确合成 " + item.name, ID: parityID(900 + i*3), Entity: parityID(901 + i*3), Take: parityID(902 + i*3), Path: item.path, MIME: item.mime, SHA: sha, Size: size}
	}
	snap := paritySnapshot(sources, []parityClip{
		{Source: "video", Start: 200, In: 200, Duration: 1200, Rate: domain.RenderRational{Numerator: 1, Denominator: 1}, Gain: .5},
		{Source: "image", Start: 600, In: 0, Duration: 400, Rate: domain.RenderRational{Numerator: 1, Denominator: 1}, Gain: 1},
		{Source: "video", Start: 1600, In: 0, Duration: 400, Rate: domain.RenderRational{Numerator: 2, Denominator: 1}, Gain: .25},
	})
	snap.Tracks[1]["kind"] = "image"
	snap.Captions = []domain.Row{{"id": parityID(990), "timelineId": snap.Project.TimelineID, "workspaceId": snap.Project.WorkspaceID, "projectId": snap.Project.ID, "branchId": snap.Project.BranchID, "revision": int64(1), "startTick": 300, "endTick": 900, "timebase": 1000, "text": "TEST"}}
	resolve := func(_ context.Context, s domain.RenderSource) (string, error) {
		for _, a := range sources {
			if a.ID == s.AssetID {
				return a.Path, nil
			}
		}
		return "", errors.New("unknown synthetic source")
	}
	compiler := NewPlanCompiler()
	plan, err := compiler.Compile(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve)
	if err != nil {
		t.Fatal(err)
	}
	return plan, resolve, compiler, sources
}

func TestProgramPreviewSameFixedPlanRealFramesAudioAndOriginals(t *testing.T) {
	root := t.TempDir()
	if wanted := os.Getenv("ORAFO_PROGRAM_PREVIEW_EVIDENCE"); wanted != "" {
		var err error
		root, err = filepath.Abs(wanted)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(root); !os.IsNotExist(err) {
			t.Fatal("evidence destination must be new")
		}
		if err = os.MkdirAll(root, 0700); err != nil {
			t.Fatal(err)
		}
	}
	p, resolve, compiler, sources := programPreviewFixture(t, root)
	before, _ := json.Marshal(p)
	ctx, done := context.WithTimeout(context.Background(), 45*time.Second)
	defer done()
	preview, final, audio := filepath.Join(root, "program-preview.mp4"), filepath.Join(root, "fixed-plan-final.mp4"), filepath.Join(root, "audio-preview.m4a")
	pr, e := renderPreviewPlan(ctx, p, resolve, preview, compiler, false)
	if e != nil {
		t.Fatal(e)
	}
	fr, e := RenderFromPlan(ctx, p, resolve, final, compiler)
	if e != nil {
		t.Fatal(e)
	}
	ar, e := RenderAudioPlan(ctx, p, resolve, audio, compiler)
	if e != nil {
		t.Fatal(e)
	}
	if pr.Output.Size > previewOutputLimit || pr.Frames != 50 || pr.Audio.IntendedSamples != 96000 || pr.RenderPlan != fr.RenderPlan || pr.RenderPlan != ar.RenderPlan {
		t.Fatal("actual preview proof differs from fixed plan", pr)
	}
	decodeFrames := func(file string) []byte {
		return parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", file, "-map", "0:v:0", "-an", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	}
	pixels, finalPixels := decodeFrames(preview), decodeFrames(final)
	if len(pixels) != 160*160*3*50 || !bytes.Equal(pixels, finalPixels) {
		t.Fatal("decoded visual frames differ")
	}
	pcm, _ := parityDecode(t, ctx, preview)
	finalPCM, _ := parityDecode(t, ctx, final)
	audioPCM, _ := parityDecode(t, ctx, audio)
	if !bytes.Equal(pcm, finalPCM) || !bytes.Equal(pcm, audioPCM) || !bytes.Equal(parityAAC(t, ctx, preview), parityAAC(t, ctx, final)) {
		t.Fatal("same-plan AAC/PCM differs")
	}
	// Explicitly prove a black gap and the upper image, not just two identical
	// encoders accidentally producing the same empty picture.
	at := func(frame, x, y int) []byte { i := (frame*160*160 + y*160 + x) * 3; return pixels[i : i+3] }
	gap, overlay := at(0, 10, 10), at(20, 10, 10)
	if gap[0] > 30 || gap[1] > 35 || gap[2] > 40 || overlay[1] < 140 || overlay[0] > 60 {
		t.Fatal("gap or upper image missing", gap, overlay)
	}
	// Removing only captions creates a distinct valid plan and distinct pixels.
	without := clonePlan(p)
	without.Captions = []domain.RenderCaption{}
	without.PlanDigest = domain.RenderPlanDigest(without)
	noCaption := filepath.Join(root, "without-caption.mp4")
	if _, e = RenderFromPlan(ctx, without, resolve, noCaption, compiler); e != nil {
		t.Fatal(e)
	}
	plain := decodeFrames(noCaption)
	if bytes.Equal(pixels[8*160*160*3:22*160*160*3], plain[8*160*160*3:22*160*160*3]) {
		t.Fatal("fixed captions absent")
	}
	after, _ := json.Marshal(p)
	if !bytes.Equal(before, after) {
		t.Fatal("render changed fixed plan")
	}
	for _, s := range sources {
		sha, size, err := objectstore.HashFileContext(ctx, s.Path)
		if err != nil || sha != s.SHA || size != s.Size {
			t.Fatal("original mutated")
		}
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if entry.IsDir() {
			t.Fatal("temporary work directory retained", entry.Name())
		}
	}
	parityWriteJSON(t, filepath.Join(root, "measurement.json"), domain.Row{"plan": p, "preview": pr, "final": fr, "audio": ar, "all50FramesRGBEqual": true, "aacEqual": true, "pcmEqual": true, "pcmSHA256": parityHash(pcm), "rgbSHA256": parityHash(pixels), "captionChangesActualPixels": true, "gapRGB": []int{int(gap[0]), int(gap[1]), int(gap[2])}, "overlayRGB": []int{int(overlay[0]), int(overlay[1]), int(overlay[2])}, "originalsUnchanged": true, "limitations": "real local FFmpeg; not browser hardware A/V timing"})
	t.Log("same plan: 50 RGB frames, AAC and PCM equal; caption/gap/upper image proven; original bytes unchanged")
}

func TestProgramPreviewDeadlineOutputAndWorkBudgets(t *testing.T) {
	root := t.TempDir()
	p, resolve, compiler, _ := programPreviewFixture(t, root)
	t.Run("single outer deadline includes source wait", func(t *testing.T) {
		ctx, done := context.WithTimeout(context.Background(), 60*time.Millisecond)
		defer done()
		called := false
		blocked := func(ctx context.Context, _ domain.RenderSource) (string, error) {
			called = true
			if d, ok := ctx.Deadline(); !ok || time.Until(d) > time.Second {
				t.Fatal("fresh phase deadline replaced parent")
			}
			<-ctx.Done()
			return "", ctx.Err()
		}
		_, err := renderPreviewPlan(ctx, p, blocked, filepath.Join(root, "cancelled.mp4"), compiler, false)
		if !called || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("source wait escaped deadline", err)
		}
		if _, err = os.Stat(filepath.Join(root, "cancelled.mp4")); !os.IsNotExist(err) {
			t.Fatal("cancelled preparation wrote output")
		}
	})
	t.Run("encoder size stop never publishes truncation", func(t *testing.T) {
		ctx, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		file := filepath.Join(root, "bounded.mp4")
		_, err := renderV2(ctx, p, resolve, file, compiler, false, &previewRenderLimits{outputBytes: 1024, workBytes: previewWorkAllowance("program", p)})
		if err == nil {
			t.Fatal("truncated output accepted")
		}
		info, statErr := os.Stat(file)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Size() > 1<<20 {
			t.Fatal("FFmpeg size guard did not bound this real small render", info.Size())
		}
		t.Logf("-fs1024 actual=%d, rejected=%v (overshoot is not a disk quota)", info.Size(), err)
	})
	t.Run("real font and temp bytes checked", func(t *testing.T) {
		_, err := renderV2(context.Background(), p, resolve, filepath.Join(root, "work-budget.mp4"), compiler, false, &previewRenderLimits{outputBytes: previewOutputLimit, workBytes: 0})
		if de, ok := err.(*domain.Error); !ok || de.Code != "render_preview_budget" {
			t.Fatal("font/filter work was not counted", err)
		}
		if _, err = os.Stat(filepath.Join(root, "work-budget.mp4")); !os.IsNotExist(err) {
			t.Fatal("encoder ran after work budget exceeded")
		}
		files, _ := filepath.Glob(filepath.Join(root, "plan-render-*"))
		if len(files) != 0 {
			t.Fatal("failed work files retained", files)
		}
	})
}
