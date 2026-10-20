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
	"testing"
	"time"
)

// The expectations below come from a synthetic source's construction and the
// declared source interval [1s,3s), not from the compiler or FFmpeg filter graph.
func TestClipRateRealSourceTimePitchAndFixedPlanPreviewFinal(t *testing.T) {
	root := t.TempDir()
	if out := os.Getenv("ORAFO_CLIP_RATE_EVIDENCE"); out != "" {
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("new evidence directory required")
		}
		if e := os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		root = out
	}
	ctx, done := context.WithTimeout(context.Background(), 120*time.Second)
	defer done()
	colors := [][3]byte{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {255, 255, 0}}
	raw := make([]byte, 100*160*160*3)
	for frame := 0; frame < 100; frame++ {
		rgb := colors[frame/25]
		for pixel := 0; pixel < 160*160; pixel++ {
			copy(raw[(frame*160*160+pixel)*3:], rgb[:])
		}
	}
	rgbFile, wavFile, sourceFile := filepath.Join(root, "source.rgb"), filepath.Join(root, "source.wav"), filepath.Join(root, "source.mov")
	if e := os.WriteFile(rgbFile, raw, 0600); e != nil {
		t.Fatal(e)
	}
	parityWAV(t, wavFile, 4, func(i int) float64 {
		freq := []float64{440, 660, 880, 1100}[i/48000]
		return .1 * math.Sin(2*math.Pi*freq*float64(i)/48000)
	})
	parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", "160x160", "-r", "25", "-i", rgbFile, "-i", wavFile, "-c:v", "libx264", "-threads", "1", "-crf", "12", "-pix_fmt", "yuv420p", "-c:a", "pcm_s16le", "-shortest", sourceFile)
	sha, size, e := objectstore.HashFile(sourceFile)
	if e != nil {
		t.Fatal(e)
	}
	src := paritySource{Name: "synthetic one-second color/tone cards", ID: parityID(8000), Entity: parityID(8001), Take: parityID(8002), Path: sourceFile, MIME: "video/quicktime", SHA: sha, Size: size}
	sources := map[string]paritySource{"cards": src}
	resolve := func(_ context.Context, s domain.RenderSource) (string, error) {
		if s.AssetID != src.ID || s.SHA256 != src.SHA {
			return "", fmt.Errorf("unexpected source")
		}
		return sourceFile, nil
	}
	compiler := NewPlanCompiler()
	measurements := []domain.Row{}
	for _, rate := range []domain.RenderRational{{Numerator: 1, Denominator: 4}, {Numerator: 1, Denominator: 2}, {Numerator: 5, Denominator: 4}, {Numerator: 2, Denominator: 1}, {Numerator: 4, Denominator: 1}} {
		for _, version := range []int{2, 3} {
			name := fmt.Sprintf("v%d-%d-%d", version, rate.Numerator, rate.Denominator)
			t.Run(name, func(t *testing.T) {
				duration := 2000 * rate.Denominator / rate.Numerator
				snap := paritySnapshot(sources, []parityClip{{Source: "cards", Start: 200, In: 1000, Duration: duration, Rate: rate, Gain: .5}})
				if version == 3 {
					v := domain.DefaultClipVisual()
					v.ScaleBP = 7500
					snap.Clips[0]["visual"] = v
				}
				dir := filepath.Join(root, name)
				if e := os.Mkdir(dir, 0700); e != nil {
					t.Fatal(e)
				}
				proxy, final := filepath.Join(dir, "proxy.mp4"), filepath.Join(dir, "final.mp4")
				var pr, fr PlanReport
				var digest string
				var frames, samples int64
				if version == 2 {
					p, e := compiler.Compile(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve)
					if e != nil {
						t.Fatal(e)
					}
					parityWriteJSON(t, filepath.Join(dir, "plan.json"), p)
					digest = p.PlanDigest
					frames = p.Output.FrameCount
					samples = p.Output.AudioSampleCount
					pr, e = renderPreviewPlan(ctx, p, resolve, proxy, compiler, false)
					if e != nil {
						t.Fatal(e)
					}
					fr, e = RenderFromPlan(ctx, p, resolve, final, compiler)
					if e != nil {
						t.Fatal(e)
					}
				} else {
					p, e := compiler.CompileV3(ctx, snap, Options{Mode: "final", Width: 160, Height: 160}, resolve)
					if e != nil {
						t.Fatal(e)
					}
					parityWriteJSON(t, filepath.Join(dir, "plan.json"), p)
					digest = p.PlanDigest
					frames = p.Output.FrameCount
					samples = p.Output.AudioSampleCount
					pr, e = renderPreviewPlanV3(ctx, p, resolve, proxy, compiler)
					if e != nil {
						t.Fatal(e)
					}
					fr, e = RenderFromPlanV3(ctx, p, resolve, final, compiler)
					if e != nil {
						t.Fatal(e)
					}
				}
				wantFrames := (200 + duration + 39) / 40
				if frames != wantFrames || samples != wantFrames*1920 || int64(pr.Frames) != wantFrames || pr.Audio.IntendedSamples != samples || pr.RenderPlan.PlanDigest != digest || fr.RenderPlan.PlanDigest != digest {
					t.Fatal("duration or fixed plan identity differs", pr)
				}
				pixels, other := pictureRGB(t, ctx, proxy), pictureRGB(t, ctx, final)
				if int64(len(pixels)) != wantFrames*160*160*3 || !bytes.Equal(pixels, other) {
					t.Fatal("proxy/final RGB differ")
				}
				pcm, wave := parityDecode(t, ctx, proxy)
				otherPCM, _ := parityDecode(t, ctx, final)
				if !bytes.Equal(pcm, otherPCM) || !bytes.Equal(parityAAC(t, ctx, proxy), parityAAC(t, ctx, final)) {
					t.Fatal("proxy/final audio differ")
				}
				if int64(len(wave)) < samples || int64(len(wave)) >= samples+1024 {
					t.Fatal("unexpected decoded AAC padding")
				}
				r := float64(rate.Numerator) / float64(rate.Denominator)
				points := []domain.Row{}
				for _, sourceTime := range []float64{1.3, 1.7, 2.3, 2.7} {
					frame := int(math.Floor((.2 + (sourceTime-1)/r) * 25))
					offset := (frame*160*160 + 80*160 + 80) * 3
					want := colors[int(sourceTime)]
					actual := pixels[offset : offset+3]
					maxError := 0
					for i := 0; i < 3; i++ {
						d := int(actual[i]) - int(want[i])
						if d < 0 {
							d = -d
						}
						maxError = max(maxError, d)
					}
					points = append(points, domain.Row{"sourceSecond": sourceTime, "frame": frame, "expectedRGB": []int{int(want[0]), int(want[1]), int(want[2])}, "actualRGB": []int{int(actual[0]), int(actual[1]), int(actual[2])}, "maxError": maxError})
					if maxError > 6 {
						t.Fatalf("independent source time/color mismatch %+v", points)
					}
				}
				tones := []domain.Row{}
				for i, freq := range []float64{660, 880} {
					a := .2 + (float64(i)+.3)/r
					b := .2 + (float64(i)+.7)/r
					amplitude := parityTone(wave, a, b, freq)
					shifted := parityTone(wave, a, b, freq*r)
					if amplitude < .035 || amplitude > .065 || shifted > .01 {
						t.Fatalf("pitch/timing mismatch freq=%g expected amplitude .05 (+/- .015) got %g speed-shifted=%g", freq, amplitude, shifted)
					}
					tones = append(tones, domain.Row{"sourceFrequency": freq, "windowStart": a, "windowEnd": b, "amplitude": amplitude, "speedShiftedAmplitude": shifted})
				}
				gap, _ := parityPeak(wave, 0, .1)
				if gap > 1e-5 {
					t.Fatal("program start gap is audible", gap)
				}
				m := domain.Row{"case": name, "planDigest": digest, "sourceIntervalMs": []int{1000, 3000}, "rate": rate, "durationTick": duration, "frames": frames, "intendedSamples": samples, "actualDecodedSamples": len(wave), "rgbSHA256": parityHash(pixels), "pcmSHA256": parityHash(pcm), "allFramesEqual": true, "pcmEqual": true, "aacEqual": true, "sourceTimePoints": points, "pitchMeasurements": tones, "leadingGapPeak": gap, "previewReport": pr, "finalReport": fr}
				parityWriteJSON(t, filepath.Join(dir, "measurement.json"), m)
				measurements = append(measurements, m)
			})
		}
	}
	gotSha, gotSize, e := objectstore.HashFile(sourceFile)
	if e != nil || sha != gotSha || size != gotSize {
		t.Fatal("original source changed")
	}
	if !t.Failed() {
		parityWriteJSON(t, filepath.Join(root, "result.json"), domain.Row{"passed": true, "cases": measurements, "originalSourceSHA256": sha, "originalSourceBytes": size, "originalUnchanged": true, "oracle": "Known generated RGB cards and 660/880Hz source intervals, preserved [1000,3000)ms, +/-6 RGB, amplitude .05 +/- .015, wrong speed-shifted tone <.01; all preview/final decoded frames, PCM and AAC compared. AAC decoded padding <1024 samples. Interior tone windows avoid WSOLA and codec boundary transients; no claim of sample-exact transient placement under atempo."})
	}
}
