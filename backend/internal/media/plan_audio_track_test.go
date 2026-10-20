package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// This is separate from the frozen parity suite: an audio track may carry a
// video original, but its video stream must not become a picture contribution.
func TestPlanAudioTrackVideoHasSoundWithoutVisualAndIgnoresUnusedVideoEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root := os.Getenv("ORAFO_AUDIO_TRACK_EVIDENCE")
	if root == "" {
		root = t.TempDir()
	} else {
		var e error
		root, e = filepath.Abs(root)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = os.Stat(root); !os.IsNotExist(e) {
			t.Fatal("evidence destination must be new")
		}
		if e = os.MkdirAll(root, 0700); e != nil {
			t.Fatal(e)
		}
	}
	input := filepath.Join(root, "blue-one-second-with-two-second-tone.mp4")
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=blue:s=160x160:r=25:d=1", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", input)
	sha, size, e := objectstore.HashFileContext(ctx, input)
	if e != nil {
		t.Fatal(e)
	}
	source := paritySource{Name: "明确合成音轨视频", ID: parityID(800), Entity: parityID(801), Take: parityID(802), Path: input, MIME: "video/mp4", SHA: sha, Size: size}
	snap := paritySnapshot(map[string]paritySource{"blue": source}, []parityClip{{Source: "blue", Start: 0, In: 0, Duration: 2000, Rate: domain.RenderRational{Numerator: 1, Denominator: 1}, Gain: 1}})
	compiler := NewPlanCompiler()
	resolve := func(context.Context, domain.RenderSource) (string, error) { return input, nil }
	var plan domain.RenderPlan
	for _, kind := range []string{"audio", "dialogue", "music", "sfx"} {
		snap.Tracks[0]["kind"] = kind
		p, err := compiler.Compile(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve)
		if err != nil || len(p.Visuals) != 0 || len(p.Audio.Contributors) != 1 {
			t.Fatalf("%s: picture/sound roles differ: %v %+v", kind, err, p)
		}
		forged := p
		videoIndex := 0
		forged.Visuals = []domain.RenderVisual{{UsageID: p.Usages[0].UsageID, StreamIndex: &videoIndex, ZOrder: 0, FrameStart: 0, FrameEndExclusive: 50, Fit: "contain", Pad: "#11151b", SampleAspectRatio: domain.RenderRational{Numerator: 1, Denominator: 1}, Opacity: 1, Transform: "identity", Transition: "none"}}
		forged.PlanDigest = domain.RenderPlanDigest(forged)
		if domain.ValidateRenderPlanIdentity(forged) == nil {
			t.Fatalf("%s: a recomputed digest allowed an audio-track visual", kind)
		}
		if kind == "audio" {
			plan = p
		}
	}
	// The exact same clip on a visual track exceeds its actual video duration,
	// so must fail rather than extending the last picture.
	snap.Tracks[0]["kind"] = "video"
	if _, e = compiler.Compile(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve); e == nil {
		t.Fatal("visual range past video end accepted")
	}
	proxy, final := filepath.Join(root, "program.m4a"), filepath.Join(root, "final.mp4")
	ar, e := RenderAudioPlan(ctx, plan, resolve, proxy, compiler)
	if e != nil {
		t.Fatal(e)
	}
	vr, e := RenderFromPlan(ctx, plan, resolve, final, compiler)
	if e != nil {
		t.Fatal(e)
	}
	pa, samples := parityDecode(t, ctx, proxy)
	va, _ := parityDecode(t, ctx, final)
	if !bytes.Equal(pa, va) || !bytes.Equal(parityAAC(t, ctx, proxy), parityAAC(t, ctx, final)) {
		t.Fatal("audio-only-track proxy/export audio differ")
	}
	amplitudes := []float64{parityTone(samples, .4, .9, 440), parityTone(samples, 1.4, 1.9, 440)}
	for _, a := range amplitudes {
		if a < .08 || a > .15 {
			t.Fatalf("tone missing or wrong gain: %.8f", a)
		}
	}
	pixels := [][]byte{}
	for _, at := range []string{"0.25", "1.25"} {
		pixel := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-ss", at, "-i", final, "-frames:v", "1", "-vf", "crop=2:2:60:60", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
		if len(pixel) < 3 {
			t.Fatal("missing actual frame")
		}
		for i, want := range []int{17, 21, 27} {
			if math.Abs(float64(int(pixel[i])-want)) > 4 {
				t.Fatalf("audio video leaked into picture at %s: %v", at, pixel[:3])
			}
		}
		pixels = append(pixels, append([]byte{}, pixel[:3]...))
	}
	after, n, e := objectstore.HashFileContext(ctx, input)
	if e != nil || after != sha || n != size {
		t.Fatal("synthetic original modified")
	}
	evidence := domain.Row{"plan": plan, "proxy": ar, "final": vr, "sourceSHA256": sha, "sourceSize": size, "pcmEqual": true, "aacEqual": true, "amplitude440Hz": amplitudes, "actualRGBAt025And125Seconds": pixels, "sourceUnchanged": true, "meaning": "Video is absent on audio/dialogue/music/sfx tracks; actual audio continues beyond unused one-second video stream"}
	b, _ := json.MarshalIndent(evidence, "", "  ")
	if e = os.WriteFile(filepath.Join(root, "measurement.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	t.Logf("source=%s amplitudes=%v RGB=%v PCM/AAC equal; %s", sha, amplitudes, pixels, fmt.Sprint(root))
}
