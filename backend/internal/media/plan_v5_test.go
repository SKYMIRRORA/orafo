package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func motionV5Fixture(t *testing.T, root string) (domain.Snapshot, PlanResolver, *PlanCompiler, map[string]paritySource) {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 257, 131))
	for y := 0; y < 131; y++ {
		for x := 0; x < 257; x++ {
			c := color.NRGBA{uint8(31 + x%173), uint8(53 + y%157), uint8(11 + (x*3+y*5)%191), uint8(71 + (x+y)%185)}
			if x < 51 && y < 39 {
				c = color.NRGBA{230, 25, 35, 255}
			}
			if x > 187 && y < 57 {
				c = color.NRGBA{20, 215, 43, 160}
			}
			if x < 77 && y > 97 {
				c = color.NRGBA{241, 203, 17, 90}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	file := filepath.Join(root, "asymmetric.png")
	f, e := os.Create(file)
	if e != nil {
		t.Fatal(e)
	}
	e = png.Encode(f, im)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	sha, size, e := objectstore.HashFile(file)
	if e != nil {
		t.Fatal(e)
	}
	source := paritySource{Name: "motion", ID: parityID(870), Entity: parityID(871), Take: parityID(872), Path: file, MIME: "image/png", SHA: sha, Size: size}
	sources := map[string]paritySource{"motion": source}
	snap := paritySnapshot(sources, []parityClip{{Source: "motion", Start: 17, Duration: 1001, Rate: integerRat(1), Gain: 1}})
	v := domain.DefaultClipVisual()
	v.Position = domain.ClipVisualPosition{XBP: -1733, YBP: 733}
	v.ScaleBP = 8500
	v.OpacityBP = 6500
	v.Crop = domain.ClipVisualCrop{LeftBP: 1234, TopBP: 901, RightBP: 777, BottomBP: 1313}
	snap.Clips[0]["visual"] = v
	snap.Clips[0]["pictureMotion"] = domain.ClipPictureMotion{Version: 1, Timebase: 1000, Interpolation: domain.PictureMotionInterpolation, BasisDurationTick: 1001, End: domain.ClipPictureMotionEnd{Position: domain.ClipVisualPosition{XBP: 2467, YBP: -967}, ScaleBP: 13250}}
	resolve := func(ctx context.Context, s domain.RenderSource) (string, error) {
		for _, a := range sources {
			if a.ID == s.AssetID {
				return a.Path, ctx.Err()
			}
		}
		return "", domain.E("source_changed", "fixture identity mismatch")
	}
	return snap, resolve, NewPlanCompiler(), sources
}

func motionV5Evidence(t *testing.T) string {
	t.Helper()
	root := os.Getenv("ORAFO_PICTURE_MOTION_V5_EVIDENCE")
	if root == "" {
		return t.TempDir()
	}
	root = filepath.Join(root, t.Name())
	if _, e := os.Stat(root); !os.IsNotExist(e) {
		t.Fatal("new evidence destination required")
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		t.Fatal(e)
	}
	return root
}

func TestPictureMotionV5RealCompilerIdentity(t *testing.T) {
	root := motionV5Evidence(t)
	snap, resolve, c, _ := motionV5Fixture(t, root)
	ctx := context.Background()
	opt := Options{Mode: "final", Width: 320, Height: 180}
	p, e := c.CompileV5(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	if p.Output.FrameCount != 26 || p.Output.AudioSampleCount != 49920 || len(p.Visuals) != 1 || p.Visuals[0].MotionSampling.SampleCount != 25 || p.Visuals[0].Geometry != nil {
		t.Fatal("unexpected fixed plan", p.Output, p.Visuals)
	}
	in, e := domain.RenderMotionSampleInputV5(p, p.Visuals[0])
	if e != nil {
		t.Fatal(e)
	}
	for _, w := range []struct {
		k          int64
		w, h, x, y int
	}{{1, 275, 137, -30, 34}, {13, 348, 173, -2, 1}, {25, 421, 210, 26, -32}} {
		a, e := domain.ResolveClipPictureMotionSample(in, w.k)
		if e != nil {
			t.Fatal(e)
		}
		g := a.Geometry
		if g.CropPixels != (domain.ClipVisualRect{X: 31, Y: 11, Width: 207, Height: 103}) || g.ScaledPixels.Width != w.w || g.ScaledPixels.Height != w.h || g.OverlayPixels.X != w.x || g.OverlayPixels.Y != w.y {
			t.Fatal("independent anchor geometry", w, g)
		}
	}
	for _, ver := range []int{2, 3, 4} {
		t.Run(fmt.Sprintf("legacy-%d-reject-motion", ver), func(t *testing.T) {
			var err error
			switch ver {
			case 2:
				_, err = c.Compile(ctx, snap, opt, resolve)
			case 3:
				_, err = c.CompileV3(ctx, snap, opt, resolve)
			case 4:
				_, err = c.CompileV4(ctx, snap, opt, resolve)
			}
			if err == nil {
				t.Fatal("legacy compiler ignored motion")
			}
		})
	}
	for _, kind := range []string{"sample-digest", "sample-count", "geometry", "motion-policy", "frame-range", "probe", "end", "source-rate", "removed", "snapshot"} {
		t.Run(kind, func(t *testing.T) {
			q := clonePlanV5(p)
			switch kind {
			case "sample-digest":
				q.Visuals[0].MotionSampling.SampleDigest = strings.Repeat("0", 64)
			case "sample-count":
				q.Visuals[0].MotionSampling.SampleCount++
			case "geometry":
				g := domain.ClipVisualGeometry{}
				q.Visuals[0].Geometry = &g
			case "motion-policy":
				q.ExecutionProfile.MotionSamplingPolicy = "rounded-local-time"
				q.ExecutionProfile.Digest = domain.RenderProfileDigestV5(q.ExecutionProfile)
			case "frame-range":
				q.Visuals[0].FrameStart = 0
			case "probe":
				q.Sources[0].Streams[0].Width++
				q.Sources[0].ProbeDigest = domain.RenderProbeDigestV5(q.Sources[0])
			case "end":
				q.Visuals[0].PictureMotion.End.ScaleBP++
			case "source-rate":
				q.Usages[0].PlaybackRate = domain.RenderRational{Numerator: 2, Denominator: 1}
			case "removed":
				q.Visuals[0].PictureMotion = nil
			case "snapshot":
				q.Visuals[0].Visual.OpacityBP++
				in, _ := domain.RenderMotionSampleInputV5(q, q.Visuals[0])
				meta, _ := domain.WalkClipPictureMotionSamples(in, nil)
				q.Visuals[0].MotionSampling = &meta
			}
			q.PlanDigest = domain.RenderPlanDigestV5(q)
			if kind == "snapshot" || kind == "end" {
				if domain.ValidateRenderSnapshotV5(snap, q) == nil {
					t.Fatal("snapshot intent detached")
				}
			} else if domain.ValidateRenderPlanIdentityV5(q) == nil {
				t.Fatal("tampered motion accepted")
			}
		})
	}
	for _, w := range []struct{ start, duration, count int64 }{{1, 1, 0}, {39, 1, 0}, {39, 2, 1}, {40, 1, 1}} {
		t.Run(fmt.Sprintf("window-%d-%d", w.start, w.duration), func(t *testing.T) {
			b, _ := json.Marshal(snap)
			var ss domain.Snapshot
			json.Unmarshal(b, &ss)
			ss.Clips[0]["startTick"] = w.start
			ss.Clips[0]["durationTick"] = w.duration
			q, e := c.CompileV5(ctx, ss, opt, resolve)
			if e != nil || q.Visuals[0].MotionSampling.SampleCount != w.count {
				t.Fatal("zero/single frame", e, q.Visuals)
			}
			if w.count == 0 && q.Visuals[0].MotionSampling.SampleDigest != "b4a52079ca5925a1a451c7032999df08800b45b8573995af2563be8658b8fd1b" {
				t.Fatal("empty digest")
			}
		})
	}
	parityWriteJSON(t, filepath.Join(root, "plan.json"), p)
}

func motionV5Raw(t *testing.T, ctx context.Context, p domain.RenderPlanV5, resolve PlanResolver, root, label string) []byte {
	t.Helper()
	args := []string{"-v", "error", "-y", "-filter_complex_threads", "1", "-threads", "1"}
	input := map[string]int{}
	sources := map[string]domain.RenderSource{}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	for _, u := range p.Usages {
		path, e := resolve(ctx, sources[u.AssetID])
		if e != nil {
			t.Fatal(e)
		}
		input[u.UsageID] = len(input)
		if sources[u.AssetID].Image != nil {
			args = append(args, "-loop", "1", "-framerate", "25")
		}
		args = append(args, "-i", path)
	}
	graph, e := buildProgramGraphV5(ctx, p, input)
	if e != nil {
		t.Fatal(e)
	}
	script := strings.Join(graph, ";\n")
	script = strings.Replace(script, ",format=yuv420p[vout]", ",format=rgba[vout]", 1) + ";\n[aout]anullsink"
	file := filepath.Join(root, label+".filter.txt")
	if e = os.WriteFile(file, []byte(script), 0600); e != nil {
		t.Fatal(e)
	}
	filterFileArgs, filterFileErr := ffmpegFilterFileArgs(ctx, file)
	if filterFileErr != nil {
		t.Fatal(filterFileErr)
	}
	args = append(args, filterFileArgs...)
	args = append(args, "-map", "[vout]", "-frames:v", fmt.Sprint(p.Output.FrameCount), "-pix_fmt", "rgba", "-f", "rawvideo", "-")
	return parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
}

func TestPictureMotionV5RealRendererFramesAndProxy(t *testing.T) {
	root := motionV5Evidence(t)
	snap, resolve, c, sources := motionV5Fixture(t, root)
	ctx, done := context.WithTimeout(context.Background(), 90*time.Second)
	defer done()
	opt := Options{Mode: "final", Width: 320, Height: 180}
	p, e := c.CompileV5(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	raw := motionV5Raw(t, ctx, p, resolve, root, "motion")
	const frameBytes = 320 * 180 * 4
	if len(raw) != 26*frameBytes {
		t.Fatal("raw frame count", len(raw))
	}
	in, _ := domain.RenderMotionSampleInputV5(p, p.Visuals[0])
	for k := int64(0); k < 26; k++ {
		graph := "color=c=0x11151b:s=320x180:r=25:d=0.04,format=rgba[bg]"
		args := []string{"-v", "error", "-filter_complex_threads", "1", "-threads", "1"}
		if k > 0 {
			s, e := domain.ResolveClipPictureMotionSample(in, k)
			if e != nil {
				t.Fatal(e)
			}
			g := s.Geometry
			args = append(args, "-loop", "1", "-framerate", "25", "-i", sources["motion"].Path)
			graph += fmt.Sprintf(";[0:v]format=rgba,crop=w=207:h=103:x=31:y=11:exact=1,scale=%d:%d:flags=lanczos,setsar=1,colorchannelmixer=aa=0.65[fg];[bg][fg]overlay=x=%d:y=%d:format=rgb:alpha=straight,format=rgba[v]", g.ScaledPixels.Width, g.ScaledPixels.Height, g.OverlayPixels.X, g.OverlayPixels.Y)
		} else {
			graph += ";[bg]null[v]"
		}
		args = append(args, "-filter_complex", graph, "-map", "[v]", "-frames:v", "1", "-pix_fmt", "rgba", "-f", "rawvideo", "-")
		oracle := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
		if !bytes.Equal(raw[k*frameBytes:(k+1)*frameBytes], oracle) {
			t.Fatalf("actual dynamic frame %d differs from static oracle", k)
		}
	}
	final, proxy := filepath.Join(root, "final.mp4"), filepath.Join(root, "proxy.mp4")
	fr, e := RenderFromPlanV5(ctx, p, resolve, final, c)
	if e != nil {
		t.Fatal(e)
	}
	pr, e := renderPreviewPlanV5(ctx, p, resolve, proxy, c)
	if e != nil {
		t.Fatal(e)
	}
	if fr.Frames != 26 || fr.Toolchain != p.ExecutionProfile || fr.RenderPlan != domain.RenderPlanSummaryV5(p) || fr.Audio.IntendedSamples != 49920 {
		t.Fatal("final proof", fr)
	}
	if !bytes.Equal(pictureRGB(t, ctx, final), pictureRGB(t, ctx, proxy)) || !bytes.Equal(parityAAC(t, ctx, final), parityAAC(t, ctx, proxy)) {
		t.Fatal("proxy/final media differ")
	}
	parityWriteJSON(t, filepath.Join(root, "final-report.json"), fr)
	parityWriteJSON(t, filepath.Join(root, "proxy-report.json"), pr)
	parityWriteJSON(t, filepath.Join(root, "raw-proof.json"), domain.Row{"sha256": parityHash(raw), "frames": 26, "frameBytes": frameBytes, "staticOracleEqualFrames": 26})
	parityWriteJSON(t, filepath.Join(root, "plan.json"), p)
}

func cloneMotionSnapshot(t *testing.T, s domain.Snapshot) domain.Snapshot {
	t.Helper()
	b, e := json.Marshal(s)
	if e != nil {
		t.Fatal(e)
	}
	var out domain.Snapshot
	if e = json.Unmarshal(b, &out); e != nil {
		t.Fatal(e)
	}
	return out
}

func TestPictureMotionV5RealTrimSplitReverseAndRepeatedSource(t *testing.T) {
	root := motionV5Evidence(t)
	snap, resolve, c, _ := motionV5Fixture(t, root)
	ctx, done := context.WithTimeout(context.Background(), 90*time.Second)
	defer done()
	opt := Options{Mode: "final", Width: 320, Height: 180}
	p, e := c.CompileV5(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	original := motionV5Raw(t, ctx, p, resolve, root, "original")
	const frameBytes = 320 * 180 * 4
	t.Run("trim-keeps-global-phase", func(t *testing.T) {
		s := cloneMotionSnapshot(t, snap)
		m, _ := domain.ClipPictureMotionFrom(s.Clips[0]["pictureMotion"])
		m, e = domain.TrimClipPictureMotion(m, 1001, 219, 600)
		if e != nil {
			t.Fatal(e)
		}
		s.Clips[0]["pictureMotion"], s.Clips[0]["startTick"], s.Clips[0]["durationTick"], s.Clips[0]["sourceInTick"] = m, int64(236), int64(600), int64(219)
		q, e := c.CompileV5(ctx, s, opt, resolve)
		if e != nil {
			t.Fatal(e)
		}
		raw := motionV5Raw(t, ctx, q, resolve, root, "trim")
		for k := q.Visuals[0].FrameStart; k < q.Visuals[0].FrameEndExclusive; k++ {
			if !bytes.Equal(raw[k*frameBytes:(k+1)*frameBytes], original[k*frameBytes:(k+1)*frameBytes]) {
				t.Fatalf("trim changed overlap frame %d", k)
			}
		}
	})
	t.Run("split-keeps-all-frames", func(t *testing.T) {
		s := cloneMotionSnapshot(t, snap)
		right := cloneMotionSnapshot(t, snap).Clips[0]
		m, _ := domain.ClipPictureMotionFrom(right["pictureMotion"])
		m, e = domain.TrimClipPictureMotion(m, 1001, 509, 492)
		if e != nil {
			t.Fatal(e)
		}
		s.Clips[0]["durationTick"] = int64(509)
		right["id"], right["pictureMotion"], right["startTick"], right["durationTick"], right["sourceInTick"] = parityID(299), m, int64(526), int64(492), int64(509)
		s.Clips = append(s.Clips, right)
		q, e := c.CompileV5(ctx, s, opt, resolve)
		if e != nil {
			t.Fatal(e)
		}
		raw := motionV5Raw(t, ctx, q, resolve, root, "split")
		if !bytes.Equal(raw, original) {
			t.Fatal("split at non-frame boundary changed decoded frames")
		}
		if len(q.Sources) != 1 || len(q.Usages) != 2 {
			t.Fatal("same original must retain separate usage")
		}
	})
	t.Run("reverse-shrink", func(t *testing.T) {
		s := cloneMotionSnapshot(t, snap)
		v, _ := domain.ClipVisualFrom(s.Clips[0]["visual"])
		m, _ := domain.ClipPictureMotionFrom(s.Clips[0]["pictureMotion"])
		v.Position, m.End.Position = m.End.Position, v.Position
		v.ScaleBP, m.End.ScaleBP = m.End.ScaleBP, v.ScaleBP
		s.Clips[0]["visual"], s.Clips[0]["pictureMotion"] = v, m
		q, e := c.CompileV5(ctx, s, opt, resolve)
		if e != nil {
			t.Fatal(e)
		}
		raw := motionV5Raw(t, ctx, q, resolve, root, "reverse")
		if len(raw) != len(original) || bytes.Equal(raw, original) {
			t.Fatal("reverse direction ineffective")
		}
		file := filepath.Join(root, "reverse.mp4")
		if _, e = RenderFromPlanV5(ctx, q, resolve, file, c); e != nil {
			t.Fatal(e)
		}
		if len(pictureRGB(t, ctx, file)) != 26*320*180*3 {
			t.Fatal("reverse MP4 decoded frame count")
		}
	})
	t.Run("dual-source-independent-usage", func(t *testing.T) {
		s := cloneMotionSnapshot(t, snap)
		other := cloneMotionSnapshot(t, snap).Clips[0]
		v, _ := domain.ClipVisualFrom(other["visual"])
		m, _ := domain.ClipPictureMotionFrom(other["pictureMotion"])
		v.Position, m.End.Position = m.End.Position, v.Position
		v.ScaleBP, m.End.ScaleBP = m.End.ScaleBP, v.ScaleBP
		other["visual"], other["pictureMotion"], other["id"] = v, m, parityID(298)
		track := domain.DecodeRow(s.Tracks[0])
		track["id"], track["order"] = parityID(198), int64(1)
		other["trackId"] = track["id"]
		s.Tracks = append(s.Tracks, track)
		s.Clips = append(s.Clips, other)
		q, e := c.CompileV5(ctx, s, opt, resolve)
		if e != nil {
			t.Fatal(e)
		}
		raw := motionV5Raw(t, ctx, q, resolve, root, "dual")
		if len(q.Sources) != 1 || len(q.Usages) != 2 || q.Visuals[0].MotionSampling.SampleDigest == q.Visuals[1].MotionSampling.SampleDigest || bytes.Equal(raw, original) {
			t.Fatal("multiple usages merged or motion lost")
		}
		for _, k := range []int64{1, 13, 25} {
			args := []string{"-v", "error", "-filter_complex_threads", "1", "-loop", "1", "-framerate", "25"}
			file, e := resolve(ctx, q.Sources[0])
			if e != nil {
				t.Fatal(e)
			}
			args = append(args, "-i", file)
			g := "color=c=0x11151b:s=320x180:r=25:d=0.04,format=rgba[base0];[0:v]split=2[src0][src1]"
			for i, v := range q.Visuals {
				in, _ := domain.RenderMotionSampleInputV5(q, v)
				sample, e := domain.ResolveClipPictureMotionSample(in, k)
				if e != nil {
					t.Fatal(e)
				}
				geo := sample.Geometry
				g += fmt.Sprintf(";[src%d]format=rgba,crop=w=207:h=103:x=31:y=11:exact=1,scale=%d:%d:flags=lanczos,setsar=1,colorchannelmixer=aa=0.65[fg%d];[base%d][fg%d]overlay=x=%d:y=%d:format=rgb:alpha=straight[base%d]", i, geo.ScaledPixels.Width, geo.ScaledPixels.Height, i, i, i, geo.OverlayPixels.X, geo.OverlayPixels.Y, i+1)
			}
			g += ";[base2]format=rgba[v]"
			args = append(args, "-filter_complex", g, "-map", "[v]", "-frames:v", "1", "-pix_fmt", "rgba", "-f", "rawvideo", "-")
			oracle := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
			if !bytes.Equal(raw[k*frameBytes:(k+1)*frameBytes], oracle) {
				t.Fatalf("dual usage frame %d lost independence", k)
			}
		}
	})
}

func TestPictureMotionV5RealFadesV4AudioParity(t *testing.T) {
	root := motionV5Evidence(t)
	imageDir := filepath.Join(root, "image")
	if e := os.Mkdir(imageDir, 0700); e != nil {
		t.Fatal(e)
	}
	imageSnap, _, _, imageSources := motionV5Fixture(t, imageDir)
	snap, _, c, sources := fadesV4Fixture(t, root)
	sources["motion"] = imageSources["motion"]
	clip := imageSnap.Clips[0]
	clip["id"] = parityID(288)
	track := imageSnap.Tracks[0]
	track["id"], track["order"] = parityID(188), int64(len(snap.Tracks))
	clip["trackId"] = track["id"]
	snap.Clips = append(snap.Clips, clip)
	snap.Tracks = append(snap.Tracks, track)
	snap.Assets = append(snap.Assets, imageSnap.Assets...)
	snap.Entities = append(snap.Entities, imageSnap.Entities...)
	snap.Takes = append(snap.Takes, imageSnap.Takes...)
	resolve := func(ctx context.Context, s domain.RenderSource) (string, error) {
		for _, a := range sources {
			if a.ID == s.AssetID {
				return a.Path, ctx.Err()
			}
		}
		return "", domain.E("source_changed", "fixture missing")
	}
	ctx := context.Background()
	opt := Options{Mode: "final", Width: 320, Height: 180}
	p, e := c.CompileV5(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	legacy := cloneMotionSnapshot(t, snap)
	delete(legacy.Clips[len(legacy.Clips)-1], "pictureMotion")
	old, e := c.CompileV4(ctx, legacy, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	if domain.RenderDigest(p.Audio) != domain.RenderDigest(old.Audio) {
		t.Fatal("V5 changed V4 audio intent")
	}
	input := map[string]int{}
	for i, u := range p.Usages {
		input[u.UsageID] = i
	}
	ga, e := buildAudioGraphV5(p, input)
	if e != nil {
		t.Fatal(e)
	}
	gb, e := buildAudioGraphV4(old, input)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Join(ga, ";") != strings.Join(gb, ";") {
		t.Fatal("V5 changed V4 envelope/filter behavior")
	}
	nextFile, oldFile := filepath.Join(root, "motion.mp4"), filepath.Join(root, "v4.mp4")
	fr, e := RenderFromPlanV5(ctx, p, resolve, nextFile, c)
	if e != nil {
		t.Fatal(e)
	}
	or, e := RenderFromPlanV4(ctx, old, resolve, oldFile, c)
	if e != nil {
		t.Fatal(e)
	}
	pa, na := parityDecode(t, ctx, nextFile)
	pb, nb := parityDecode(t, ctx, oldFile)
	if len(na) != len(nb) || !bytes.Equal(pa, pb) || !bytes.Equal(parityAAC(t, ctx, nextFile), parityAAC(t, ctx, oldFile)) || domain.RenderDigest(fr.Audio) != domain.RenderDigest(or.Audio) {
		t.Fatal("V5 changed real V4 PCM/AAC/report")
	}
	parityWriteJSON(t, filepath.Join(root, "audio-parity.json"), domain.Row{"decodedStereoFrames": len(na), "pcmSHA256": parityHash(pa), "aacSHA256": parityHash(parityAAC(t, ctx, nextFile)), "v4Report": or.Audio, "v5Report": fr.Audio})
}

func TestPictureMotionV5RealSourceGuardsAndJPEG(t *testing.T) {
	root := motionV5Evidence(t)
	snap, resolve, c, sources := motionV5Fixture(t, root)
	ctx := context.Background()
	opt := Options{Mode: "final", Width: 320, Height: 180}
	p, e := c.CompileV5(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	source := sources["motion"].Path
	original, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	defer os.WriteFile(source, original, 0600)
	t.Run("changed-before-compile", func(t *testing.T) {
		defer os.WriteFile(source, original, 0600)
		b := append([]byte{}, original...)
		b[len(b)-1] ^= 1
		os.WriteFile(source, b, 0600)
		if _, e := c.CompileV5(ctx, snap, opt, resolve); e == nil {
			t.Fatal("changed source accepted during compilation")
		}
	})
	t.Run("changed-before-execution", func(t *testing.T) {
		defer os.WriteFile(source, original, 0600)
		b := append([]byte{}, original...)
		b[len(b)-1] ^= 1
		os.WriteFile(source, b, 0600)
		if _, e := RenderFromPlanV5(ctx, p, resolve, filepath.Join(root, "bad-pre.mp4"), c); e == nil {
			t.Fatal("changed bytes accepted")
		}
	})
	t.Run("changed-after-execution", func(t *testing.T) {
		defer os.WriteFile(source, original, 0600)
		calls := 0
		r := func(ctx context.Context, s domain.RenderSource) (string, error) {
			calls++
			if calls == 2 {
				b := append([]byte{}, original...)
				b[len(b)-1] ^= 1
				os.WriteFile(source, b, 0600)
			}
			return resolve(ctx, s)
		}
		report, e := RenderFromPlanV5(ctx, p, r, filepath.Join(root, "bad-post.mp4"), c)
		if e == nil || report.Output.SHA256 != "" || calls != 2 {
			t.Fatal("render claimed success after source mutation", e, calls)
		}
	})
	t.Run("late-access-revoked", func(t *testing.T) {
		calls := 0
		r := func(ctx context.Context, s domain.RenderSource) (string, error) {
			calls++
			if calls == 2 {
				return "", domain.E("forbidden", "fixture revoked")
			}
			return resolve(ctx, s)
		}
		if _, e := RenderFromPlanV5(ctx, p, r, filepath.Join(root, "bad-access.mp4"), c); e == nil {
			t.Fatal("late access ignored")
		}
	})
	t.Run("cancelled-before-execution", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, e := RenderFromPlanV5(cancelled, p, resolve, filepath.Join(root, "cancelled.mp4"), c); e == nil {
			t.Fatal("cancelled render accepted")
		}
	})
	t.Run("different-runtime-profile", func(t *testing.T) {
		q := clonePlanV5(p)
		q.ExecutionProfile.FFmpegBuildDigest = strings.Repeat("0", 64)
		q.ExecutionProfile.Digest = domain.RenderProfileDigestV5(q.ExecutionProfile)
		q.PlanDigest = domain.RenderPlanDigestV5(q)
		if _, e := RenderFromPlanV5(ctx, q, resolve, filepath.Join(root, "bad-profile.mp4"), c); e == nil {
			t.Fatal("different runtime accepted")
		}
	})
	t.Run("jpeg-and-zero-visible-render", func(t *testing.T) {
		decoded, e := png.Decode(bytes.NewReader(original))
		if e != nil {
			t.Fatal(e)
		}
		jpg := filepath.Join(root, "source.jpg")
		f, e := os.Create(jpg)
		if e != nil {
			t.Fatal(e)
		}
		e = jpeg.Encode(f, decoded, &jpeg.Options{Quality: 91})
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		sha, size, e := objectstore.HashFile(jpg)
		if e != nil {
			t.Fatal(e)
		}
		s := cloneMotionSnapshot(t, snap)
		s.Assets[0]["mimeType"], s.Assets[0]["sha256"], s.Assets[0]["size"] = "image/jpeg", sha, size
		s.Clips[0]["startTick"], s.Clips[0]["durationTick"] = int64(1), int64(1)
		r := func(ctx context.Context, s domain.RenderSource) (string, error) { return jpg, ctx.Err() }
		q, e := c.CompileV5(ctx, s, opt, r)
		if e != nil {
			t.Fatal(e)
		}
		file := filepath.Join(root, "zero-jpeg.mp4")
		rep, e := RenderFromPlanV5(ctx, q, r, file, c)
		if e != nil || rep.Frames != 1 || rep.Audio.IntendedSamples != 1920 {
			t.Fatal("zero visible motion still needs bounded valid output", e, rep)
		}
		if q.Visuals[0].MotionSampling.SampleCount != 0 {
			t.Fatal("zero frame metadata")
		}
	})
}

func TestPictureMotionV5RealSpoolRechecksOutput(t *testing.T) {
	root := motionV5Evidence(t)
	snap, resolve, c, _ := motionV5Fixture(t, root)
	ctx := context.Background()
	p, e := c.CompileV5(ctx, snap, Options{Mode: "final", Width: 320, Height: 180}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	spool, e := planSpoolRootV5(root, domain.ID())
	if e != nil {
		t.Fatal(e)
	}
	attempt := filepath.Join(spool, domain.ID())
	if e = os.Mkdir(attempt, 0700); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(attempt, "output.mp4")
	report, e := RenderFromPlanV5(ctx, p, resolve, file, c)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(report)
	if e != nil {
		t.Fatal(e)
	}
	if e = data.ValidateRenderReportV5(p, raw, report.Output.SHA256, report.Output.Size); e != nil {
		t.Fatal(e)
	}
	if e = writePlanSpoolReport(attempt, raw); e != nil {
		t.Fatal(e)
	}
	found, proof, _, e := findPlanSpoolV5(ctx, spool, p)
	if e != nil || found != file || domain.RenderDigest(proof) != domain.RenderDigest(report) {
		t.Fatal("completed output not reusable", e)
	}
	for _, kind := range []string{"profile", "sample-count", "unknown-field"} {
		t.Run(kind, func(t *testing.T) {
			defer os.WriteFile(filepath.Join(attempt, "report.json"), raw, 0600)
			var changed domain.Row
			json.Unmarshal(raw, &changed)
			switch kind {
			case "profile":
				profile := domain.DecodeRow(changed["toolchain"])
				profile["motionExecutor"] = "sendcmd"
				changed["toolchain"] = profile
			case "sample-count":
				audio := domain.DecodeRow(changed["audio"])
				audio["decodedSamples"] = int64(50000)
				audio["paddingSamples"] = int64(80)
				changed["audio"] = audio
			case "unknown-field":
				changed["unbound"] = true
			}
			b, _ := json.Marshal(changed)
			if e = os.WriteFile(filepath.Join(attempt, "report.json"), b, 0600); e != nil {
				t.Fatal(e)
			}
			got, _, _, e := findPlanSpoolV5(ctx, spool, p)
			if e != nil || got != "" {
				t.Fatal("altered crash marker trusted", kind, e)
			}
		})
	}
	t.Run("different-valid-file-sha-is-not-a-report", func(t *testing.T) {
		defer os.WriteFile(filepath.Join(attempt, "report.json"), raw, 0600)
		original, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		defer os.WriteFile(file, original, 0600)
		parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color=blue:s=320x180:r=25:d=0.5", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "0.5", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", file)
		sha, size, e := objectstore.HashFile(file)
		if e != nil {
			t.Fatal(e)
		}
		fake := report
		fake.Output.SHA256, fake.Output.Size = sha, size
		b, _ := json.Marshal(fake)
		os.WriteFile(filepath.Join(attempt, "report.json"), b, 0600)
		got, _, _, e := findPlanSpoolV5(ctx, spool, p)
		if e != nil || got != "" {
			t.Fatal("hash-matching but wrong-duration file reused", e)
		}
	})
}
