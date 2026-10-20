package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fadesV4Fixture(t *testing.T, root string) (domain.Snapshot, PlanResolver, *PlanCompiler, map[string]paritySource) {
	t.Helper()
	ctx := context.Background()
	raw := make([]byte, 3*48000*16)
	for n := 0; n < 3*48000; n++ {
		for ch := 0; ch < 2; ch++ {
			v := .08 * math.Sin(2*math.Pi*float64(317+ch*194)*float64(n)/48000)
			if n%7919 == 0 {
				v += .035 * float64(ch+1)
			}
			binary.LittleEndian.PutUint64(raw[n*16+ch*8:], math.Float64bits(v))
		}
	}
	pcm := filepath.Join(root, "stereo.f64")
	if e := os.WriteFile(pcm, raw, 0600); e != nil {
		t.Fatal(e)
	}
	wav := filepath.Join(root, "stereo.wav")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "f64le", "-ar", "48000", "-ac", "2", "-i", pcm, "-c:a", "pcm_f64le", wav)
	mono := filepath.Join(root, "mono.wav")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-i", wav, "-af", "pan=mono|c0=c0", "-c:a", "pcm_f64le", mono)
	video := filepath.Join(root, "blue.mov")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color=blue:s=160x160:r=25:d=2", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", video)
	sources := map[string]paritySource{}
	for i, s := range []struct{ name, path, mime string }{{"audio", wav, "audio/wav"}, {"video", video, "video/quicktime"}, {"mono", mono, "audio/wav"}} {
		sha, size, e := objectstore.HashFile(s.path)
		if e != nil {
			t.Fatal(e)
		}
		sources[s.name] = paritySource{Name: s.name, ID: parityID(750 + i*3), Entity: parityID(751 + i*3), Take: parityID(752 + i*3), Path: s.path, MIME: s.mime, SHA: sha, Size: size}
	}
	snap := paritySnapshot(sources, []parityClip{{Source: "video", Duration: 1800, Rate: integerRat(1), Gain: 1}, {Source: "audio", Start: 200, In: 125, Duration: 600, Rate: integerRat(2), Gain: .75}, {Source: "audio", Start: 900, In: 100, Duration: 500, Rate: integerRat(1), Gain: 0}, {Source: "audio", Start: 100, In: 0, Duration: 600, Rate: integerRat(1), Gain: 1, Muted: true}, {Source: "mono", Start: 0, In: 250, Duration: 1200, Rate: integerRat(1), Gain: .25}})
	for i := 1; i < len(snap.Tracks); i++ {
		snap.Tracks[i]["kind"] = "audio"
		if i < 4 {
			snap.Clips[i]["audioFades"] = domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: 1000, OffsetTick: 200, FadeInTick: 450, FadeOutTick: 550}
		}
	}
	resolve := func(ctx context.Context, s domain.RenderSource) (string, error) {
		for _, a := range sources {
			if a.ID == s.AssetID && a.SHA == s.SHA256 && a.Size == s.Size {
				return a.Path, ctx.Err()
			}
		}
		return "", domain.E("source_changed", "fixture identity mismatch")
	}
	return snap, resolve, NewPlanCompiler(), sources
}

func TestFadesV4FixedCompilerIntentAndLegacyIsolation(t *testing.T) {
	snap, resolve, c, _ := fadesV4Fixture(t, t.TempDir())
	ctx := context.Background()
	opt := Options{Mode: "final", Width: 160, Height: 160}
	p, e := c.CompileV4(ctx, snap, opt, resolve)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Audio.Contributors) != 4 || p.Audio.Contributors[1].GainLinear != 0 || !p.Audio.Contributors[2].Muted || p.Audio.Contributors[3].Envelope != nil {
		t.Fatal("muted/zero contributions lost", p.Audio.Contributors)
	}
	for _, a := range p.Audio.Contributors[:3] {
		if a.Envelope == nil {
			t.Fatal("saved envelope omitted")
		}
	}
	if e = domain.ValidateRenderSnapshotV4(snap, p); e != nil {
		t.Fatal(e)
	}
	if _, e = c.Compile(ctx, snap, opt, resolve); e == nil {
		t.Fatal("V2 ignored fades")
	}
	snap.Clips[0]["visual"] = domain.DefaultClipVisual()
	if _, e = c.CompileV3(ctx, snap, opt, resolve); e == nil {
		t.Fatal("V3 ignored fades")
	}
	mixed, e := c.CompileV4(ctx, snap, opt, resolve)
	if e != nil || mixed.Visuals[0].LayerMode != domain.RenderStaticLayerV3 {
		t.Fatal("mixed V4", e)
	}
	for _, kind := range []string{"sample", "curve", "duration", "removed", "track", "policy", "profile", "snapshot"} {
		t.Run(kind, func(t *testing.T) {
			x := clonePlanV4(p)
			switch kind {
			case "sample":
				x.Audio.Contributors[0].Envelope.Samples.OffsetSamples++
			case "curve":
				x.Audio.Contributors[0].Envelope.AudioFades.Curve = "frame-volume"
			case "duration":
				x.Audio.Contributors[0].Envelope.Samples.DurationSamples++
			case "removed":
				for i := range x.Audio.Contributors {
					x.Audio.Contributors[i].Envelope = nil
				}
			case "track":
				x.Tracks[1].Kind = "video"
			case "policy":
				x.Audio.EnvelopeEngine = "other"
				x.Audio.PolicyDigest = domain.RenderAudioDigestV4(x.Audio)
			case "profile":
				x.ExecutionProfile.RendererVersion = domain.RenderEngineVersionV3
				x.ExecutionProfile.Digest = domain.RenderProfileDigest(x.ExecutionProfile)
			case "snapshot":
				x.Audio.Contributors[0].Envelope.AudioFades.FadeInTick = 400
				x.Audio.Contributors[0].Envelope.Samples.FadeInSamples = 19200
			}
			x.PlanDigest = domain.RenderPlanDigestV4(x)
			if kind == "snapshot" {
				if domain.ValidateRenderSnapshotV4(snap, x) == nil {
					t.Fatal("rehash severed snapshot intent")
				}
			} else if domain.ValidateRenderPlanIdentityV4(x) == nil {
				t.Fatal("rehash accepted unsupported intent")
			}
		})
	}
	for i := 1; i < len(snap.Clips); i++ {
		delete(snap.Clips[i], "audioFades")
	}
	if _, e = c.CompileV4(ctx, snap, opt, resolve); e == nil {
		t.Fatal("no-fade V4 accepted")
	}
	if _, e = c.CompileV3(ctx, snap, opt, resolve); e != nil {
		t.Fatal("legacy V3 affected", e)
	}
	delete(snap.Clips[0], "visual")
	if _, e = c.Compile(ctx, snap, opt, resolve); e != nil {
		t.Fatal("legacy V2 affected", e)
	}
	for _, v := range []struct {
		version     int
		queue, name string
	}{{2, PlanTaskQueue, PlanWorkflowName}, {3, PlanTaskQueueV3, PlanWorkflowNameV3}, {4, PlanTaskQueueV4, PlanWorkflowNameV4}} {
		raw, _ := json.Marshal(domain.Row{"schemaVersion": v.version})
		q, n, e := ExportRoute(raw)
		if e != nil || q != v.queue || n != v.name {
			t.Fatal("workflow identity", v, e)
		}
	}
}

func readF64(raw []byte, n, ch int) float64 {
	return math.Float64frombits(binary.LittleEndian.Uint64(raw[n*16+ch*8:]))
}
func TestFadesV4RealSampleOracleAndProxyFinal(t *testing.T) {
	root := t.TempDir()
	if out := os.Getenv("ORAFO_FADES_V4_EVIDENCE"); out != "" {
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("new evidence directory required")
		}
		if e := os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		root = out
	}
	snap, resolve, c, sources := fadesV4Fixture(t, root)
	ctx, done := context.WithTimeout(context.Background(), 90*time.Second)
	defer done()
	p, e := c.CompileV4(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	// The independent reference is the real post-tempo source, before any
	// envelope. Its explicit static trim/rate/gain/length are fixture facts.
	baseline := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", sources["audio"].Path, "-af", "atrim=start=0.125:end=1.325,asetpts=PTS-STARTPTS,aresample=48000:async=0,pan=stereo|c0=c0|c1=c1,aformat=sample_fmts=dblp,atempo=2,volume=0.75:precision=double,apad,atrim=end_sample=28800", "-f", "f64le", "-")
	if len(baseline) != 28800*16 {
		t.Fatal("reference sample count")
	}
	background := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", sources["mono"].Path, "-af", "atrim=start=0.25:end=1.45,asetpts=PTS-STARTPTS,pan=stereo|c0=c0|c1=c0,aformat=sample_fmts=dblp,volume=0.25:precision=double", "-f", "f64le", "-")
	if len(background) != 57600*16 {
		t.Fatal("independent mono background length")
	}
	graph, e := buildAudioGraphV4(p, map[string]int{parityID(201): 0, parityID(202): 0, parityID(203): 0, parityID(204): 1})
	if e != nil {
		t.Fatal(e)
	}
	got := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", sources["audio"].Path, "-i", sources["mono"].Path, "-filter_complex", strings.Join(graph, ";"), "-map", "[aout]", "-f", "f64le", "-")
	if len(got) != 86400*16 {
		t.Fatal("programme sample count", len(got))
	}
	maxError := 0.0
	for n := 0; n < 86400; n++ {
		for ch := 0; ch < 2; ch++ {
			want := 0.0
			if n < 57600 {
				want = readF64(background, n, ch)
			}
			if n >= 9600 && n < 38400 {
				local := n - 9600
				position := float64(9600 + local)
				in := math.Min(1, math.Max(0, position/21599))
				out := math.Min(1, math.Max(0, (47999-position)/26399))
				want += readF64(baseline, local, ch) * in * out
			}
			err := math.Abs(readF64(got, n, ch) - want)
			if err > maxError {
				maxError = err
			}
			if err > 2e-12 {
				t.Fatalf("independent double oracle n=%d ch=%d actual=%.17g expected=%.17g error=%g", n, ch, readF64(got, n, ch), want, err)
			}
		}
	}
	proxy, final := filepath.Join(root, "proxy.mp4"), filepath.Join(root, "final.mp4")
	pr, e := renderPreviewPlanV4(ctx, p, resolve, proxy, c)
	if e != nil {
		t.Fatal(e)
	}
	fr, e := RenderFromPlanV4(ctx, p, resolve, final, c)
	if e != nil {
		t.Fatal(e)
	}
	pb, _ := os.ReadFile(proxy)
	fb, _ := os.ReadFile(final)
	if !bytes.Equal(pb, fb) {
		t.Fatal("whole MP4 parity")
	}
	rgb := pictureRGB(t, ctx, proxy)
	if len(rgb) != 45*160*160*3 || !bytes.Equal(rgb, pictureRGB(t, ctx, final)) {
		t.Fatal("RGB parity")
	}
	pcm, _ := parityDecode(t, ctx, proxy)
	other, _ := parityDecode(t, ctx, final)
	if !bytes.Equal(pcm, other) || !bytes.Equal(parityAAC(t, ctx, proxy), parityAAC(t, ctx, final)) {
		t.Fatal("PCM/AAC parity")
	}
	for _, a := range sources {
		h, n, e := objectstore.HashFile(a.Path)
		if e != nil || h != a.SHA || n != a.Size {
			t.Fatal("original source changed")
		}
	}
	parityWriteJSON(t, filepath.Join(root, "measurement.json"), domain.Row{"plan": p, "preview": pr, "final": fr, "sampleOracleMaxError": maxError, "sampleOracleTolerance": 2e-12, "fullProgrammeSamples": 86400, "sourceIntervalMillis": []int{125, 1325}, "rate": 2, "envelopeWindowMillis": []int{200, 800}, "all45RGBFramesEqual": true, "wholeMP4Equal": true, "mp4SHA256": parityHash(pb), "pcmSHA256": parityHash(pcm), "rgbSHA256": parityHash(rgb), "originalsUnchanged": true})
}
