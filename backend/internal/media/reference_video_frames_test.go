package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func referenceTestLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("real prlimit/process-group tests require Linux")
	}
	for _, b := range []string{"ffmpeg", "ffprobe", "prlimit"} {
		if _, e := exec.LookPath(b); e != nil {
			t.Fatal("required tool", b, e)
		}
	}
}
func referenceTestCommand(t *testing.T, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-nostdin", "-v", "error", "-y"}, args...)...)
	b, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatal(e, string(b), args)
	}
	return b
}
func referenceClip(t *testing.T, extra ...string) []byte {
	t.Helper()
	file := filepath.Join(t.TempDir(), "source.mp4")
	args := []string{"-f", "lavfi", "-i", "testsrc2=size=64x48:rate=4:duration=2"}
	args = append(args, extra...)
	args = append(args, "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", file)
	referenceTestCommand(t, args...)
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	if dir := os.Getenv("ORAFO_REFERENCE_TEST_OUTPUT"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "source-"+referenceSHA(b)+".mp4"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	return b
}
func referenceTestInput(raw []byte) domain.ReferenceVideoAnalysisRequestV1 {
	id := "11111111-1111-4111-8111-111111111111"
	return domain.ReferenceVideoAnalysisRequestV1{SchemaVersion: 1, Source: domain.ReferenceVideoSourceV1{ActorID: id, WorkspaceID: id, ProjectID: id, BranchID: id, EntityID: id, EntityRevision: 1, TakeID: id, TakeRevision: 1, AssetID: id, SHA256: referenceSHA(raw), Size: int64(len(raw)), MIMEType: "video/mp4"}, Range: domain.ReferenceVideoRangeV1{TimeBase: domain.RenderRational{Numerator: 1, Denominator: 16384}, StartPTS: 0, EndPTS: 32768}, Budget: domain.ReferenceVideoBudgetV1{MaxInputBytes: 100 << 20, MaxFrames: 7200, MaxDecodedPixels: 30000000000, MaxOutputBytes: 64 << 20, MaxSegments: 32, CPUSeconds: 30, WallSeconds: 45}, CutThresholdPPM: 900000, MinimumSegmentTicks: 1}
}
func referenceOutput(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_REFERENCE_TEST_OUTPUT")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
	var segments []ReferenceVideoSegmentV1
	switch x := v.(type) {
	case ReferenceVideoAnalysisV1:
		segments = x.Segments
	case ReferenceVideoSelectionV1:
		segments = x.Segments
	}
	for i, seg := range segments {
		if e = os.WriteFile(filepath.Join(dir, name+"-frame-"+strconv.Itoa(i)+".png"), seg.Evidence.PNG, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func referenceIndependentFrame(t *testing.T, raw []byte, index int) []byte {
	t.Helper()
	file := filepath.Join(t.TempDir(), "check.mp4")
	os.WriteFile(file, raw, 0600)
	return referenceTestCommand(t, "-i", file, "-vf", "select=eq(n\\,"+strconv.Itoa(index)+")", "-frames:v", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1")
}
func referenceAssertPNG(t *testing.T, raw []byte, ev ReferenceVideoEvidenceV1) {
	t.Helper()
	if referenceSHA(ev.PNG) != ev.PNGSHA256 || int64(len(ev.PNG)) != ev.PNGBytes {
		t.Fatal("PNG evidence bytes")
	}
	im, e := png.Decode(bytes.NewReader(ev.PNG))
	if e != nil {
		t.Fatal(e)
	}
	rgb := []byte{}
	for y := 0; y < im.Bounds().Dy(); y++ {
		for x := 0; x < im.Bounds().Dx(); x++ {
			r, g, b, a := im.At(x, y).RGBA()
			if a != 65535 {
				t.Fatal("unexpected alpha")
			}
			rgb = append(rgb, byte(r>>8), byte(g>>8), byte(b>>8))
		}
	}
	if referenceSHA(rgb) != ev.RGBSHA256 {
		t.Fatal("PNG pixels differ from manifest")
	}
	independent := referenceIndependentFrame(t, raw, ev.FrameIndex)
	if !bytes.Equal(rgb, independent) {
		t.Fatal("independent per-frame decode differs")
	}
}
func TestReferenceVideoActualCFRSilentAndManualReextract(t *testing.T) {
	referenceTestLinux(t)
	raw := referenceClip(t)
	in := referenceTestInput(raw)
	got, e := AnalyzeReferenceVideo(context.Background(), raw, in)
	if e != nil {
		t.Fatal(e)
	}
	if len(got.Facts.Frames) != 8 || got.Facts.AudioStreams != 0 || len(got.Segments) != 1 || got.Facts.EndPTS != 32768 {
		t.Fatal(got.Facts, got.Segments)
	}
	for i, f := range got.Facts.Frames {
		if f.PTS != int64(i)*4096 || f.DisplayDurationTick != 4096 || f.Index != i {
			t.Fatal(f)
		}
		if referenceSHA(referenceIndependentFrame(t, raw, i)) != f.RGBSHA256 {
			t.Fatal("frame hash", i)
		}
	}
	referenceAssertPNG(t, raw, got.Segments[0].Evidence)
	manual := domain.ReferenceVideoBoundariesV1{SchemaVersion: 1, AnalysisDigest: got.Digest, Boundaries: []int64{0, 6144, 16384, 32768}, Confirmed: true, Reason: "用户手工指定两帧之间与帧上的切点"}
	selected, e := ReextractReferenceVideoBoundaries(context.Background(), raw, got, manual)
	if e != nil {
		t.Fatal(e)
	}
	if len(selected.Segments) != 3 || selected.Segments[1].Evidence.ActualFramePTS != 4096 || selected.Segments[1].StartPTS != 6144 {
		t.Fatal(selected)
	}
	for _, s := range selected.Segments {
		if s.HumanContentConfirmed || s.Origin != "human-boundary-input" {
			t.Fatal("fabricated human confirmation")
		}
		referenceAssertPNG(t, raw, s.Evidence)
	}
	referenceOutput(t, "cfr-analysis", got)
	referenceOutput(t, "manual-between-frames", selected)
	// Repeat is exact and immutable; no new generated image or silent changed source.
	again, e := AnalyzeReferenceVideo(context.Background(), raw, in)
	if e != nil || again.Digest != got.Digest {
		t.Fatal("non-deterministic", e)
	}
}
func TestReferenceVideoActualVFRAndNonzeroPTS(t *testing.T) {
	referenceTestLinux(t)
	for _, kind := range []string{"vfr", "nonzero"} {
		t.Run(kind, func(t *testing.T) {
			var raw []byte
			if kind == "vfr" {
				raw = referenceClip(t, "-vf", "select=not(eq(n\\,2)+eq(n\\,4)+eq(n\\,6))", "-fps_mode", "vfr")
			} else {
				raw = referenceClip(t, "-output_ts_offset", "5")
			}
			in := referenceTestInput(raw)
			if kind == "nonzero" {
				in.Range.StartPTS = 81920
				in.Range.EndPTS = 114688
			}
			got, e := AnalyzeReferenceVideo(context.Background(), raw, in)
			if e != nil {
				t.Fatal(e)
			}
			if kind == "vfr" {
				want := []int64{0, 4096, 12288, 20480, 28672}
				if len(got.Facts.Frames) != len(want) {
					t.Fatal(got.Facts)
				}
				for i, p := range want {
					if got.Facts.Frames[i].PTS != p {
						t.Fatal(got.Facts)
					}
				}
				if got.Facts.Frames[1].DisplayDurationTick != 8192 {
					t.Fatal("VFR averaged")
				}
			} else if got.Facts.OriginPTS != 81920 || got.Segments[0].Evidence.ActualFramePTS != 81920 {
				t.Fatal(got.Facts)
			}
			for _, f := range got.Facts.Frames {
				if referenceSHA(referenceIndependentFrame(t, raw, f.Index)) != f.RGBSHA256 {
					t.Fatal("VFR/nonzero byte mismatch")
				}
			}
			referenceOutput(t, kind+"-analysis", got)
		})
	}
}
func TestReferenceVideoActualCutCandidatesAreNotHumanFacts(t *testing.T) {
	referenceTestLinux(t)
	file := filepath.Join(t.TempDir(), "cuts.mp4")
	referenceTestCommand(t, "-f", "lavfi", "-i", "color=red:size=64x48:rate=4:duration=1", "-f", "lavfi", "-i", "color=blue:size=64x48:rate=4:duration=1", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]", "-map", "[v]", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", file)
	raw, _ := os.ReadFile(file)
	in := referenceTestInput(raw)
	in.CutThresholdPPM = 200000
	got, e := AnalyzeReferenceVideo(context.Background(), raw, in)
	if e != nil {
		t.Fatal(e)
	}
	if len(got.Segments) != 2 || got.Segments[1].StartPTS != 16384 || got.Facts.Frames[4].CutScorePPM < 200000 {
		t.Fatal(got)
	}
	for _, s := range got.Segments {
		if s.Origin != "algorithm-candidate" || s.HumanContentConfirmed {
			t.Fatal("not an algorithm candidate")
		}
		referenceAssertPNG(t, raw, s.Evidence)
	}
	referenceOutput(t, "cuts-analysis", got)
	in.Budget.MaxSegments = 1
	if _, e = AnalyzeReferenceVideo(context.Background(), raw, in); e == nil {
		t.Fatal("candidate cap silently truncated")
	}
}
func TestReferenceVideoActualBudgetSourceAndMediaGuards(t *testing.T) {
	referenceTestLinux(t)
	raw := referenceClip(t)
	for name, change := range map[string]func(*domain.ReferenceVideoAnalysisRequestV1){"bytes": func(x *domain.ReferenceVideoAnalysisRequestV1) { x.Source.SHA256 = strings.Repeat("0", 64) }, "input": func(x *domain.ReferenceVideoAnalysisRequestV1) { x.Budget.MaxInputBytes = 1 }, "frames": func(x *domain.ReferenceVideoAnalysisRequestV1) { x.Budget.MaxFrames = 1 }, "pixels": func(x *domain.ReferenceVideoAnalysisRequestV1) { x.Budget.MaxDecodedPixels = 8*64*48*3 - 1 }, "png": func(x *domain.ReferenceVideoAnalysisRequestV1) { x.Budget.MaxOutputBytes = 1 }, "range": func(x *domain.ReferenceVideoAnalysisRequestV1) { x.Range.EndPTS++ }, "timebase": func(x *domain.ReferenceVideoAnalysisRequestV1) { x.Range.TimeBase.Denominator = 1000 }} {
		t.Run(name, func(t *testing.T) {
			in := referenceTestInput(raw)
			change(&in)
			got, e := AnalyzeReferenceVideo(context.Background(), raw, in)
			if e == nil || got.Digest != "" {
				t.Fatal("invalid source/budget returned result", e)
			}
		})
	}
	for _, kind := range []string{"rotation", "sar", "truncated", "playlist"} {
		t.Run(kind, func(t *testing.T) {
			bad := append([]byte(nil), raw...)
			if kind == "rotation" {
				dir := t.TempDir()
				src := filepath.Join(dir, "a.mp4")
				dst := filepath.Join(dir, "b.mp4")
				os.WriteFile(src, raw, 0600)
				referenceTestCommand(t, "-display_rotation", "90", "-i", src, "-c", "copy", dst)
				bad, _ = os.ReadFile(dst)
			} else if kind == "sar" {
				bad = referenceClip(t, "-vf", "setsar=2/1")
			} else if kind == "truncated" {
				bad = bad[:len(bad)/2]
			} else {
				bad = []byte("#EXTM3U\nhttp://127.0.0.1:9/private\n")
			}
			if got, e := AnalyzeReferenceVideo(context.Background(), bad, referenceTestInput(bad)); e == nil || got.Digest != "" {
				t.Fatal("unsupported media passed", kind)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := AnalyzeReferenceVideo(ctx, raw, referenceTestInput(raw)); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	got, e := AnalyzeReferenceVideo(context.Background(), raw, referenceTestInput(raw))
	if e != nil {
		t.Fatal(e)
	}
	manual := domain.ReferenceVideoBoundariesV1{SchemaVersion: 1, AnalysisDigest: got.Digest, Boundaries: []int64{0, 32768}, Confirmed: true, Reason: "核对边界"}
	altered := got
	altered.Profile.FFmpeg.SHA256 = strings.Repeat("0", 64)
	altered.Digest = ""
	altered.Digest = referenceDigest(altered)
	manual.AnalysisDigest = altered.Digest
	if _, e = ReextractReferenceVideoBoundaries(context.Background(), raw, altered, manual); e == nil {
		t.Fatal("changed tool profile accepted")
	}
	altered.Profile.Digest = ""
	altered.Profile.Digest = referenceDigest(altered.Profile)
	altered.Digest = ""
	altered.Digest = referenceDigest(altered)
	manual.AnalysisDigest = altered.Digest
	if _, e = ReextractReferenceVideoBoundaries(context.Background(), raw, altered, manual); e == nil {
		t.Fatal("changed but self-consistent tool profile accepted")
	}
}

func TestReferenceVideoActualAudioIsOnlyCountedAndTempsRemoved(t *testing.T) {
	referenceTestLinux(t)
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)
	raw := referenceClip(t, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2", "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-shortest")
	in := referenceTestInput(raw)
	got, e := AnalyzeReferenceVideo(context.Background(), raw, in)
	if e != nil {
		t.Fatal(e)
	}
	if got.Facts.AudioStreams != 1 {
		t.Fatal("audio stream not reported")
	}
	for _, s := range got.Segments {
		if s.HumanContentConfirmed {
			t.Fatal("inferred content confirmation")
		}
	}
	in.Budget.MaxOutputBytes = 1
	if _, e = AnalyzeReferenceVideo(context.Background(), raw, in); e == nil {
		t.Fatal("output budget ignored")
	}
	entries, e := os.ReadDir(tempRoot)
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "orafo-reference-video-") {
			t.Fatal("temporary plaintext remains", entry.Name())
		}
	}
	referenceOutput(t, "with-audio-analysis", got)
}
