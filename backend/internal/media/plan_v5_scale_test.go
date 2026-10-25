package media

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func scaleTestInputsV5(p domain.RenderPlanV5) map[string]int {
	m := map[string]int{}
	for i, u := range p.Usages {
		m[u.UsageID] = i
	}
	return m
}
func scaleTestArgsV5(t *testing.T, p domain.RenderPlanV5, resolve PlanResolver, optimized bool) []string {
	t.Helper()
	args := []string{"-v", "error", "-y", "-filter_complex_threads", "1"}
	sources := map[string]domain.RenderSource{}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	motion := motionImageUsagesV5(p)
	for _, u := range p.Usages {
		s := sources[u.AssetID]
		file, e := resolve(context.Background(), s)
		if e != nil {
			t.Fatal(e)
		}
		if s.Image != nil {
			if !optimized || !motion[u.UsageID] {
				args = append(args, "-loop", "1")
			}
			args = append(args, "-framerate", "25")
		}
		args = append(args, "-threads", "1", "-noautorotate", "-i", file)
	}
	return args
}
func scaleTestRawV5(t *testing.T, p domain.RenderPlanV5, resolve PlanResolver, root, label string, optimized bool) []byte {
	t.Helper()
	builder := referenceProgramGraphBeforeScaleSharingV5
	if optimized {
		builder = buildProgramGraphV5
	}
	graph, e := builder(context.Background(), p, scaleTestInputsV5(p))
	if e != nil {
		t.Fatal(e)
	}
	script := strings.Replace(strings.Join(graph, ";\n"), ",format=yuv420p[vout]", ",format=rgba[vout]", 1) + ";\n[aout]anullsink"
	file := filepath.Join(root, label+".filter")
	if e = os.WriteFile(file, []byte(script), 0600); e != nil {
		t.Fatal(e)
	}
	args := scaleTestArgsV5(t, p, resolve, optimized)
	filterFileArgs, filterFileErr := ffmpegFilterFileArgs(context.Background(), file)
	if filterFileErr != nil {
		t.Fatal(filterFileErr)
	}
	args = append(args, filterFileArgs...)
	args = append(args, "-map", "[vout]", "-frames:v", strconv.FormatInt(p.Output.FrameCount, 10), "-threads:v", "1", "-f", "rawvideo", "-pix_fmt", "rgba", "-")
	return parityCommand(t, context.Background(), "ffmpeg", args...)
}
func TestPictureMotionV5ScaleSharingPixelsAndWindows(t *testing.T) {
	root := motionV5Evidence(t)
	fixture, resolve, c, sources := motionV5Fixture(t, root)
	v, _ := domain.ClipVisualFrom(fixture.Clips[0]["visual"])
	m, _ := domain.ClipPictureMotionFrom(fixture.Clips[0]["pictureMotion"])
	results := []domain.Row{}
	makeSnap := func(n int) domain.Snapshot {
		clips := []parityClip{}
		for i := 0; i < n; i++ {
			clips = append(clips, parityClip{Source: "motion", Start: 17, Duration: 1001, Rate: integerRat(1), Gain: 1})
		}
		s := paritySnapshot(sources, clips)
		for i, r := range s.Clips {
			vv := *v
			vv.OpacityBP = 1500 + i*2500
			vv.Position = domain.ClipVisualPosition{XBP: -1733 + i*700, YBP: 733 - i*550}
			mm := *m
			mm.End.Position = domain.ClipVisualPosition{XBP: 2467 - i*1400, YBP: -967 + i*700}
			r["visual"], r["pictureMotion"] = vv, mm
		}
		return s
	}
	check := func(name string, s domain.Snapshot, wantGroups, wantShared int) []byte {
		p, e := c.CompileV5(context.Background(), s, Options{Mode: "final", Width: 320, Height: 180}, resolve)
		if e != nil {
			t.Fatal(name, e)
		}
		identity, profile := p.PlanDigest, p.ExecutionProfile
		old, e := referenceProgramGraphBeforeScaleSharingV5(context.Background(), p, scaleTestInputsV5(p))
		if e != nil {
			t.Fatal(e)
		}
		_ = old
		graph, e := buildProgramGraphV5(context.Background(), p, scaleTestInputsV5(p))
		if e != nil {
			t.Fatal(e)
		}
		all := strings.Join(graph, ";\n")
		stats := domain.Row{"scaleGroups": strings.Count(all, ",scale=w="), "sharedGroups": strings.Count(all, ",split=")}
		if stats["scaleGroups"] != wantGroups || stats["sharedGroups"] != wantShared {
			t.Fatal(name, stats)
		}
		if p.PlanDigest != identity || domain.RenderPlanDigestV5(p) != identity || p.ExecutionProfile != profile {
			t.Fatal(name, "graph optimization changed the accepted V5 plan or execution identity")
		}
		if wantShared == 0 && strings.Contains(all, "]copy,") {
			t.Fatal(name, "unshared dynamic paths must not use copy with stale link dimensions")
		}
		a := scaleTestRawV5(t, p, resolve, root, name+"-separate", false)
		b := scaleTestRawV5(t, p, resolve, root, name+"-cse", true)
		if !bytes.Equal(a, b) {
			t.Fatal(name, "pixel mismatch")
		}
		results = append(results, domain.Row{"case": name, "frames": p.Output.FrameCount, "sourceDigest": domain.RenderDigest(p.Sources), "graphSHA256": parityHash([]byte(strings.Join(graph, ";\n"))), "rgbaSHA256": parityHash(b), "stats": stats, "mismatchBytes": 0})
		return b
	}
	windowMatrix := func(format string) {
		original := check(format+"-dynamic-fallback-original", makeSnap(3), 3, 0)
		trim := makeSnap(3)
		for _, row := range trim.Clips {
			mm, _ := domain.ClipPictureMotionFrom(row["pictureMotion"])
			mm.OffsetTick = 219
			row["pictureMotion"], row["startTick"], row["durationTick"] = mm, int64(236), int64(600)
		}
		trimmed := check(format+"-dynamic-fallback-trim", trim, 3, 0)
		frameBytes := 320 * 180 * 4
		for k := 6; k < 21; k++ {
			if !bytes.Equal(original[k*frameBytes:(k+1)*frameBytes], trimmed[k*frameBytes:(k+1)*frameBytes]) {
				t.Fatal(format, "shared trim overlap", k)
			}
		}
		split := makeSnap(3)
		for i, left := range append([]domain.Row{}, split.Clips...) {
			left["durationTick"] = int64(509)
			right := domain.Row{}
			for k, x := range left {
				right[k] = x
			}
			mm, _ := domain.ClipPictureMotionFrom(left["pictureMotion"])
			mm.OffsetTick = 509
			right["id"], right["startTick"], right["durationTick"], right["pictureMotion"] = parityID(980+i), int64(526), int64(492), mm
			split.Clips = append(split.Clips, right)
		}
		divided := check(format+"-dynamic-fallback-split", split, 6, 0)
		if !bytes.Equal(original, divided) {
			t.Fatal(format, "shared split global frames")
		}
		for _, tc := range []struct {
			name            string
			start, duration int64
			groups, shared  int
		}{{"zero-frame", 1, 1, 0, 0}, {"one-ms", 40, 1, 1, 1}, {"half-step", 39, 2, 1, 1}} {
			s := makeSnap(3)
			for _, row := range s.Clips {
				mm, _ := domain.ClipPictureMotionFrom(row["pictureMotion"])
				mm.BasisDurationTick, mm.OffsetTick = tc.duration, 0
				row["pictureMotion"], row["startTick"], row["durationTick"] = mm, tc.start, tc.duration
			}
			check(format+"-shared-"+tc.name, s, tc.groups, tc.shared)
		}
	}
	check("same-dynamic-geometry-different-alpha-and-position-falls-back", makeSnap(3), 3, 0)
	constant := makeSnap(3)
	for _, row := range constant.Clips {
		visual, _ := domain.ClipVisualFrom(row["visual"])
		motion, _ := domain.ClipPictureMotionFrom(row["pictureMotion"])
		motion.End.ScaleBP = visual.ScaleBP
		row["pictureMotion"] = motion
	}
	check("constant-size-different-alpha-and-position-stays-shared", constant, 1, 1)
	shifted := makeSnap(3)
	shifted.Clips[1]["startTick"] = int64(57)
	shifted.Clips[2]["startTick"] = int64(97)
	check("different-PTS-not-shared", shifted, 3, 0)
	trimmed := makeSnap(2)
	tm := *m
	tm.OffsetTick = 219
	trimmed.Clips[1]["pictureMotion"] = tm
	trimmed.Clips[1]["startTick"], trimmed.Clips[1]["durationTick"] = int64(236), int64(600)
	check("different-window-not-shared", trimmed, 2, 0)
	scaled := makeSnap(2)
	sv, _ := domain.ClipVisualFrom(scaled.Clips[1]["visual"])
	sv.ScaleBP = 10000
	scaled.Clips[1]["visual"] = sv
	check("different-size-series-not-shared", scaled, 2, 0)
	cropped := makeSnap(2)
	cv, _ := domain.ClipVisualFrom(cropped.Clips[1]["visual"])
	cv.Crop.LeftBP = 600
	cropped.Clips[1]["visual"] = cv
	check("different-crop-not-shared", cropped, 2, 0)
	invisible := makeSnap(2)
	zm := *m
	zm.BasisDurationTick = 1
	invisible.Clips[1]["pictureMotion"] = zm
	invisible.Clips[1]["startTick"], invisible.Clips[1]["durationTick"] = int64(1), int64(1)
	check("zero-visible-frame-omitted", invisible, 1, 0)
	other := sources["motion"]
	other.ID, other.Entity, other.Take, other.Name = parityID(880), parityID(881), parityID(882), "other"
	other.Path = filepath.Join(root, "other.png")
	parityCommand(t, context.Background(), "ffmpeg", "-v", "error", "-y", "-i", sources["motion"].Path, "-vf", "hflip", "-frames:v", "1", other.Path)
	other.SHA, other.Size, _ = objectstore.HashFile(other.Path)
	sources["other"] = other
	different := paritySnapshot(sources, []parityClip{{Source: "motion", Start: 17, Duration: 1001, Rate: integerRat(1), Gain: 1}, {Source: "other", Start: 17, Duration: 1001, Rate: integerRat(1), Gain: 1}})
	for _, r := range different.Clips {
		r["visual"], r["pictureMotion"] = *v, *m
	}
	check("different-source-pixels-not-shared", different, 2, 0)
	windowMatrix("PNG")
	jpeg := sources["motion"]
	jpeg.Path = filepath.Join(root, "same-original.jpg")
	parityCommand(t, context.Background(), "ffmpeg", "-v", "error", "-y", "-i", sources["motion"].Path, "-frames:v", "1", "-q:v", "2", "-pix_fmt", "yuvj444p", jpeg.Path)
	jpeg.MIME = "image/jpeg"
	jpeg.SHA, jpeg.Size, _ = objectstore.HashFile(jpeg.Path)
	sources["motion"] = jpeg
	check("JPEG-dynamic-three-usages-fall-back", makeSnap(3), 3, 0)
	windowMatrix("JPEG")
	parityWriteJSON(t, filepath.Join(root, "summary.json"), domain.Row{"results": results, "allFullFrameExact": true})
}

// The pre-CSE oracle deliberately retains its original motion scale/opacity and
// audio paths. Adapt only certified still inputs to the accepted integer frame
// window; the frozen oracle remains available for the old-vs-fixed PCM test.
func referenceScaleGraphCertifiedStillWindowsV5(ctx context.Context, p domain.RenderPlanV5, inputs map[string]int) ([]string, error) {
	graph, err := referenceProgramGraphBeforeScaleSharingV5(ctx, p, inputs)
	if err != nil {
		return nil, err
	}
	sources := map[string]domain.RenderSource{}
	for _, source := range p.Sources {
		sources[source.AssetID] = source
	}
	usages := map[string]domain.RenderUsage{}
	for _, usage := range p.Usages {
		usages[usage.UsageID] = usage
	}
	for i, visual := range p.Visuals {
		usage := usages[visual.UsageID]
		source := sources[usage.AssetID]
		if visual.LayerMode == domain.RenderMotionLayerV5 || source.Image == nil || !source.Image.Static || (source.MIMEType != "image/png" && source.MIMEType != "image/jpeg") {
			continue
		}
		old := fmt.Sprintf("[%d:%d]trim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s+%s/TB,", inputs[visual.UsageID], *visual.StreamIndex, sourceSeconds(usage.Source.Start), sourceSeconds(usage.Source.End), renderFloat(float64(usage.PlaybackRate.Numerator)/float64(usage.PlaybackRate.Denominator)), renderFloat(float64(usage.Program.StartTick)/1000))
		found := false
		for j, line := range graph {
			if !strings.HasPrefix(line, old) {
				continue
			}
			found = true
			count := visual.FrameEndExclusive - visual.FrameStart
			if count == 0 {
				if j+1 >= len(graph) || !strings.HasPrefix(graph[j+1], fmt.Sprintf("[base%d][pv%d]overlay=", i, i)) {
					return nil, fmt.Errorf("reference still overlay missing: %s", visual.UsageID)
				}
				graph[j] = fmt.Sprintf("[base%d]null[base%d]", i, i+1)
				graph = append(graph[:j+1], graph[j+2:]...)
			} else {
				// Explicit 1/25 timebase makes N + FrameStart the integer PTS oracle.
				prefix := fmt.Sprintf("[%d:%d]trim=end_frame=%d,settb=expr=1/25,setpts=N+%d,", inputs[visual.UsageID], *visual.StreamIndex, count, visual.FrameStart)
				graph[j] = prefix + strings.TrimPrefix(line, old)
			}
			break
		}
		if !found {
			return nil, fmt.Errorf("reference still input missing: %s", visual.UsageID)
		}
	}
	return graph, nil
}

func TestPictureMotionV5ScaleSharingMixedAudioUnchanged(t *testing.T) {
	root := motionV5Evidence(t)
	fixture, resolve, c, sources := motionV5Fixture(t, root)
	ctx := context.Background()
	video := filepath.Join(root, "video.mp4")
	parityCommand(t, ctx, "ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=25:d=2", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", video)
	sha, size, e := objectstore.HashFile(video)
	if e != nil {
		t.Fatal(e)
	}
	sources["video"] = paritySource{Name: "video", ID: parityID(900), Entity: parityID(901), Take: parityID(902), Path: video, MIME: "video/mp4", SHA: sha, Size: size}
	wav := filepath.Join(root, "tone.wav")
	parityWAV(t, wav, 2, func(n int) float64 { return .1 * math.Sin(2*math.Pi*880*float64(n)/48000) })
	sha, size, e = objectstore.HashFile(wav)
	if e != nil {
		t.Fatal(e)
	}
	sources["audio"] = paritySource{Name: "audio", ID: parityID(910), Entity: parityID(911), Take: parityID(912), Path: wav, MIME: "audio/wav", SHA: sha, Size: size}
	clips := []parityClip{{Source: "video", Duration: 1001, Rate: integerRat(1), Gain: .6}, {Source: "motion", Start: 17, Duration: 1001, Rate: integerRat(1), Gain: 1}, {Source: "motion", Start: 17, Duration: 1001, Rate: integerRat(1), Gain: 1}, {Source: "motion", Duration: 1001, Rate: integerRat(1), Gain: 1}, {Source: "audio", Duration: 1001, Rate: integerRat(1), Gain: .5}}
	snap := paritySnapshot(sources, clips)
	snap.Tracks[4]["kind"] = "audio"
	for _, i := range []int{1, 2} {
		v, _ := domain.ClipVisualFrom(fixture.Clips[0]["visual"])
		m, _ := domain.ClipPictureMotionFrom(fixture.Clips[0]["pictureMotion"])
		v.OpacityBP = 2000 * i
		v.Position.XBP += i * 100
		m.End.Position.YBP -= i * 200
		snap.Clips[i]["visual"], snap.Clips[i]["pictureMotion"] = v, m
	}
	p, e := c.CompileV5(ctx, snap, Options{Mode: "final", Width: 320, Height: 180}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	sums := [][]byte{}
	for _, optimized := range []bool{false, true} {
		builder := referenceScaleGraphCertifiedStillWindowsV5
		label := "reference"
		if optimized {
			builder = buildProgramGraphV5
			label = "optimized"
		}
		graph, e := builder(ctx, p, scaleTestInputsV5(p))
		if e != nil {
			t.Fatal(e)
		}
		file := filepath.Join(root, label+".filter")
		if e = os.WriteFile(file, []byte(strings.Join(graph, ";\n")), 0600); e != nil {
			t.Fatal(e)
		}
		args := scaleTestArgsV5(t, p, resolve, optimized)
		filterFileArgs, filterFileErr := ffmpegFilterFileArgs(ctx, file)
		if filterFileErr != nil {
			t.Fatal(filterFileErr)
		}
		args = append(args, filterFileArgs...)
		args = append(args, "-map", "[vout]", "-map", "[aout]", "-t", renderFloat(float64(p.Output.OutputDurationTick)/1000), "-threads:v", "1", "-f", "framemd5", "-")
		sum := parityCommand(t, ctx, "ffmpeg", args...)
		if e = os.WriteFile(filepath.Join(root, label+".framemd5"), sum, 0600); e != nil {
			t.Fatal(e)
		}
		sums = append(sums, sum)
	}
	if !bytes.Equal(sums[0], sums[1]) {
		t.Fatal("mixed decoded video/audio or PTS changed")
	}
	report, e := RenderFromPlanV5(ctx, p, resolve, filepath.Join(root, "mixed.mp4"), c)
	if e != nil {
		t.Fatal(e)
	}
	if report.Toolchain != p.ExecutionProfile || report.Toolchain.MotionExecutor != domain.PictureMotionExecutorV1 || len(report.Audio.ContributorUsageIDs) != 2 {
		t.Fatal("profile/audio changed", report)
	}
	parityWriteJSON(t, filepath.Join(root, "summary.json"), domain.Row{"decodedVideoAndAudioFrameMD5": parityHash(sums[1]), "unchanged": true, "report": report})
}
