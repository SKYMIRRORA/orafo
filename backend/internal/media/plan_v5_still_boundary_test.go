package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// This oracle renders ONE independently selected global frame. It has no trim,
// fps, setpts, EOF window, or production graph builder. Membership is solely the
// accepted [FrameStart,FrameEndExclusive) contract, so parity cannot hide a
// shared off-by-one error in preview and final encoding.
func stillBoundaryOracleV5(t *testing.T, p domain.RenderPlanV5, resolve PlanResolver, k int64, cache map[string][]byte) []byte {
	t.Helper()
	ctx := context.Background()
	usages := map[string]domain.RenderUsage{}
	sources := map[string]domain.RenderSource{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	args := []string{"-v", "error", "-filter_complex_threads", "1"}
	graph := fmt.Sprintf("color=c=0x11151b:s=%dx%d:r=25:d=0.04,format=rgba[b0]", p.Output.Width, p.Output.Height)
	n := 0
	identity := ""
	for _, v := range p.Visuals {
		if k < v.FrameStart || k >= v.FrameEndExclusive {
			continue
		}
		s := sources[usages[v.UsageID].AssetID]
		file, e := resolve(ctx, s)
		if e != nil {
			t.Fatal(e)
		}
		identity += s.SHA256
		args = append(args, "-loop", "1", "-framerate", "25", "-threads", "1", "-noautorotate", "-i", file)
		if v.LayerMode == domain.RenderLegacyLayerV5 {
			graph += fmt.Sprintf(";[%d:0]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,format=rgba[f%d]", n, p.Output.Width, p.Output.Height, p.Output.Width, p.Output.Height, n)
			graph += fmt.Sprintf(";[b%d][f%d]overlay=x=0:y=0:format=rgb:alpha=straight[b%d]", n, n, n+1)
		} else {
			g := v.Geometry
			if v.LayerMode == domain.RenderMotionLayerV5 {
				in, e := domain.RenderMotionSampleInputV5(p, v)
				if e != nil {
					t.Fatal(e)
				}
				sample, e := domain.ResolveClipPictureMotionSample(in, k)
				if e != nil {
					t.Fatal(e)
				}
				g = &sample.Geometry
			}
			if g == nil {
				t.Fatal("oracle lacks certified geometry")
			}
			graph += fmt.Sprintf(";[%d:0]format=rgba,crop=w=%d:h=%d:x=%d:y=%d:exact=1,scale=%d:%d:flags=lanczos,setsar=1,colorchannelmixer=aa=%s[f%d]", n, g.CropPixels.Width, g.CropPixels.Height, g.CropPixels.X, g.CropPixels.Y, g.ScaledPixels.Width, g.ScaledPixels.Height, renderFloat(float64(v.Visual.OpacityBP)/10000), n)
			graph += fmt.Sprintf(";[b%d][f%d]overlay=x=%d:y=%d:format=rgb:alpha=straight[b%d]", n, n, g.OverlayPixels.X, g.OverlayPixels.Y, n+1)
		}
		n++
	}
	graph += fmt.Sprintf(";[b%d]format=rgba[v]", n)
	key := identity + graph
	if found, ok := cache[key]; ok {
		return found
	}
	args = append(args, "-filter_complex", graph, "-map", "[v]", "-frames:v", "1", "-threads:v", "1", "-pix_fmt", "rgba", "-f", "rawvideo", "-")
	raw := parityCommand(t, ctx, "ffmpeg", args...)
	cache[key] = raw
	return raw
}

func TestPictureMotionV5StillGlobalFrameWindows(t *testing.T) {
	root := motionV5Evidence(t)
	fixture, resolve, c, sources := motionV5Fixture(t, root)
	visual, _ := domain.ClipVisualFrom(fixture.Clips[0]["visual"])
	motion, _ := domain.ClipPictureMotionFrom(fixture.Clips[0]["pictureMotion"])
	results := []domain.Row{}
	cache := map[string][]byte{}
	type scenario struct {
		name                                      string
		start, duration, in                       int64
		rate                                      domain.RenderRational
		legacy, mixed, other, overlap, zeroMotion bool
	}
	cases := []scenario{
		{name: "nonaligned-static", start: 2121, duration: 600, rate: integerRat(1)},
		{name: "nonaligned-legacy", start: 2121, duration: 600, rate: integerRat(1), legacy: true},
		{name: "zero-visible-frame", start: 1, duration: 1, rate: integerRat(1)},
		{name: "one-visible-half-boundary", start: 39, duration: 2, rate: integerRat(1)},
		{name: "one-ms-nonzero-source", start: 40, duration: 1, in: 1, rate: integerRat(1)},
		{name: "half-rate-source17", start: 2121, duration: 600, in: 17, rate: domain.RenderRational{Numerator: 1, Denominator: 2}},
		{name: "double-rate-source17", start: 2121, duration: 600, in: 17, rate: integerRat(2)},
		{name: "aligned-static", start: 80, duration: 80, rate: integerRat(1)},
		{name: "same-asset-motion-static", start: 2121, duration: 600, rate: integerRat(1), mixed: true},
		{name: "same-sha-distinct-asset", start: 2121, duration: 600, rate: integerRat(1), mixed: true, other: true},
		{name: "same-asset-overlap-alpha", start: 121, duration: 600, rate: integerRat(1), mixed: true, overlap: true},
		{name: "zero-motion-plus-static", start: 2121, duration: 600, rate: integerRat(1), mixed: true, zeroMotion: true},
	}
	for _, format := range []string{"png", "jpeg"} {
		if format == "jpeg" {
			input, e := os.Open(sources["motion"].Path)
			if e != nil {
				t.Fatal(e)
			}
			im, e := png.Decode(input)
			input.Close()
			if e != nil {
				t.Fatal(e)
			}
			file := filepath.Join(root, "asymmetric.jpg")
			f, e := os.Create(file)
			if e != nil {
				t.Fatal(e)
			}
			e = jpeg.Encode(f, im, &jpeg.Options{Quality: 91})
			f.Close()
			if e != nil {
				t.Fatal(e)
			}
			sha, size, e := objectstore.HashFile(file)
			if e != nil {
				t.Fatal(e)
			}
			src := sources["motion"]
			src.Path, src.MIME, src.SHA, src.Size = file, "image/jpeg", sha, size
			sources["motion"] = src
		}
		other := sources["motion"]
		other.ID, other.Entity, other.Take, other.Name = parityID(950), parityID(951), parityID(952), "other"
		sources["other"] = other
		for _, tc := range cases {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				name := format + "-" + tc.name
				// V5 admission requires a motion usage. Static-only visual cases
				// use a zero-sampled motion window, retaining the real V5 contract.
				start, duration := int64(1), int64(1)
				if tc.mixed && !tc.zeroMotion {
					start, duration = 0, 1001
				}
				clips := []parityClip{{Source: "motion", Start: start, Duration: duration, Rate: integerRat(1), Gain: 1}}
				key := "motion"
				if tc.other {
					key = "other"
				}
				staticIndex := len(clips)
				clips = append(clips, parityClip{Source: key, Start: tc.start, In: tc.in, Duration: tc.duration, Rate: tc.rate, Gain: 1})
				end := tc.start + tc.duration
				if tc.mixed && end < 1001 {
					end = 1001
				}
				// A transparent trailing usage makes the first genuinely excluded frame
				// observable. It may never repeat the visible foreground past its end.
				clips = append(clips, parityClip{Source: "motion", Start: end + 40, Duration: 40, Rate: integerRat(1), Gain: 1})
				snap := paritySnapshot(sources, clips)
				mm := *motion
				if !tc.mixed || tc.zeroMotion {
					mm.BasisDurationTick = 1
				}
				snap.Clips[0]["visual"], snap.Clips[0]["pictureMotion"] = *visual, mm
				if !tc.legacy {
					snap.Clips[staticIndex]["visual"] = *visual
				}
				transparent := *visual
				transparent.OpacityBP = 0
				snap.Clips[len(snap.Clips)-1]["visual"] = transparent
				p, e := c.CompileV5(context.Background(), snap, Options{Mode: "final", Width: 320, Height: 180}, resolve)
				if e != nil {
					t.Fatal(e)
				}
				actual := scaleTestRawV5(t, p, resolve, root, name, true)
				frameBytes := 320 * 180 * 4
				if len(actual) != int(p.Output.FrameCount)*frameBytes {
					t.Fatal("wrong decoded frame count")
				}
				for k := int64(0); k < p.Output.FrameCount; k++ {
					expected := stillBoundaryOracleV5(t, p, resolve, k, cache)
					if !bytes.Equal(actual[int(k)*frameBytes:int(k+1)*frameBytes], expected) {
						t.Fatalf("global frame %d differs from independent membership/geometry oracle", k)
					}
				}
				if tc.start == 2121 && tc.duration == 600 {
					v := p.Visuals[staticIndex]
					if v.FrameStart != 54 || v.FrameEndExclusive != 69 {
						t.Fatal("unexpected acceptance window")
					}
				}
				if name == "png-nonaligned-static" {
					old := scaleTestRawV5(t, p, resolve, root, name+"-old-counterexample", false)
					if bytes.Equal(old[68*frameBytes:69*frameBytes], actual[68*frameBytes:69*frameBytes]) {
						t.Fatal("regression fixture failed to distinguish old missing last frame")
					}
					parityWriteJSON(t, filepath.Join(root, "counterexample.json"), domain.Row{"oldFrame68SHA256": parityHash(old[68*frameBytes : 69*frameBytes]), "fixedFrame68SHA256": parityHash(actual[68*frameBytes : 69*frameBytes]), "firstFrame": 54, "endExclusive": 69})
				}
				results = append(results, domain.Row{"case": name, "frames": p.Output.FrameCount, "planDigest": p.PlanDigest, "rgbaSHA256": parityHash(actual), "independentOracleEqualFrames": p.Output.FrameCount, "sourceSHA256": sources[key].SHA})
			})
		}
	}
	parityWriteJSON(t, filepath.Join(root, "summary.json"), results)
}

func TestPictureMotionV5StillBoundaryActualPreviewAndFinal(t *testing.T) {
	root := motionV5Evidence(t)
	fixture, resolve, c, sources := motionV5Fixture(t, root)
	ctx := context.Background()
	wav := filepath.Join(root, "audio.wav")
	parityWAV(t, wav, 3, func(n int) float64 { return .08 * math.Sin(2*math.Pi*440*float64(n)/48000) })
	sha, size, e := objectstore.HashFile(wav)
	if e != nil {
		t.Fatal(e)
	}
	sources["audio"] = paritySource{Name: "audio", ID: parityID(960), Entity: parityID(961), Take: parityID(962), Path: wav, MIME: "audio/wav", SHA: sha, Size: size}
	snap := paritySnapshot(sources, []parityClip{{Source: "motion", Duration: 1001, Rate: integerRat(1), Gain: 1}, {Source: "motion", Start: 2121, Duration: 600, Rate: integerRat(1), Gain: 1}, {Source: "audio", Duration: 2041, Rate: integerRat(1), Gain: .7}})
	visual, _ := domain.ClipVisualFrom(fixture.Clips[0]["visual"])
	motion, _ := domain.ClipPictureMotionFrom(fixture.Clips[0]["pictureMotion"])
	snap.Clips[0]["visual"], snap.Clips[0]["pictureMotion"] = *visual, *motion
	snap.Clips[1]["visual"] = *visual
	snap.Tracks[2]["kind"] = "audio"
	p, e := c.CompileV5(ctx, snap, Options{Mode: "final", Width: 320, Height: 180}, resolve)
	if e != nil {
		t.Fatal(e)
	}
	final, preview := filepath.Join(root, "final.mp4"), filepath.Join(root, "preview.mp4")
	fr, e := RenderFromPlanV5(ctx, p, resolve, final, c)
	if e != nil {
		t.Fatal(e)
	}
	pr, e := renderPreviewPlanV5(ctx, p, resolve, preview, c)
	if e != nil {
		t.Fatal(e)
	}
	f, pv := pictureRGB(t, ctx, final), pictureRGB(t, ctx, preview)
	if !bytes.Equal(f, pv) || !bytes.Equal(parityAAC(t, ctx, final), parityAAC(t, ctx, preview)) {
		t.Fatal("preview/final media differ")
	}
	if fr.Frames != 69 || fr.Audio.IntendedSamples != 132480 || pr.Toolchain != p.ExecutionProfile {
		t.Fatal("output/report contract changed")
	}
	frameBytes := 320 * 180 * 3
	if len(f) != 69*frameBytes {
		t.Fatal("decoded actual frame count")
	}
	background := parityCommand(t, ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=0x11151b:s=320x180:r=25,format=rgb24", "-frames:v", "1", "-threads:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
	last := f[68*frameBytes : 69*frameBytes]
	var errorToBackground int64
	for i, v := range last {
		d := int(v) - int(background[i])
		if d < 0 {
			d = -d
		}
		errorToBackground += int64(d)
	}
	if errorToBackground < int64(frameBytes)*5 {
		t.Fatal("actual last legal frame is only background")
	}
	// Audio remains the unchanged accepted V4 policy. Compare full V+A muxes of
	// old and corrected graphs. An audio-only output plus nullsink changes the
	// graph's EOF scheduling and is not the product execution contract.
	sums := [][]byte{}
	for _, optimized := range []bool{false, true} {
		builder := referenceProgramGraphBeforeScaleSharingV5
		if optimized {
			builder = buildProgramGraphV5
		}
		g, e := builder(ctx, p, scaleTestInputsV5(p))
		if e != nil {
			t.Fatal(e)
		}
		script := strings.Join(g, ";\n")
		file := filepath.Join(root, fmt.Sprintf("av-%v.filter", optimized))
		if e = os.WriteFile(file, []byte(script), 0600); e != nil {
			t.Fatal(e)
		}
		args := scaleTestArgsV5(t, p, resolve, optimized)
		mux := filepath.Join(root, fmt.Sprintf("av-%v.nut", optimized))
		filterFileArgs, filterFileErr := ffmpegFilterFileArgs(ctx, file)
		if filterFileErr != nil {
			t.Fatal(filterFileErr)
		}
		args = append(args, filterFileArgs...)
		args = append(args, "-map", "[vout]", "-map", "[aout]", "-t", "2.760", "-c:v", "rawvideo", "-threads:v", "1", "-c:a", "pcm_s24le", "-f", "nut", mux)
		parityCommand(t, ctx, "ffmpeg", args...)
		sums = append(sums, parityCommand(t, ctx, "ffmpeg", "-v", "error", "-i", mux, "-map", "0:a:0", "-c:a", "pcm_s24le", "-f", "s24le", "-"))
	}
	if len(sums[0]) != int(p.Output.AudioSampleCount)*6 || !bytes.Equal(sums[0], sums[1]) {
		t.Fatalf("complete V+A mux audio changed: old=%d corrected=%d intended=%d bytes", len(sums[0]), len(sums[1]), p.Output.AudioSampleCount*6)
	}
	parityWriteJSON(t, filepath.Join(root, "plan.json"), p)
	parityWriteJSON(t, filepath.Join(root, "final-report.json"), fr)
	parityWriteJSON(t, filepath.Join(root, "preview-report.json"), pr)
	parityWriteJSON(t, filepath.Join(root, "summary.json"), domain.Row{"frames": 69, "lastLegalFrame": 68, "rgbSHA256": parityHash(f), "previewFinalEqual": true, "losslessAudioUnchanged": true, "pcmSHA256": parityHash(sums[1]), "lastFrameAbsoluteDifferenceFromBackground": errorToBackground})
}

func TestPictureMotionV5StillZeroWindowRetainsSourceValidation(t *testing.T) {
	root := motionV5Evidence(t)
	fixture, resolve, c, sources := motionV5Fixture(t, root)
	other := sources["motion"]
	other.ID, other.Entity, other.Take, other.Name = parityID(980), parityID(981), parityID(982), "static-zero"
	sources["static-zero"] = other
	snap := paritySnapshot(sources, []parityClip{{Source: "motion", Start: 1, Duration: 1, Rate: integerRat(1), Gain: 1}, {Source: "static-zero", Start: 1, Duration: 1, Rate: integerRat(1), Gain: 1}})
	motion, _ := domain.ClipPictureMotionFrom(fixture.Clips[0]["pictureMotion"])
	motion.BasisDurationTick = 1
	snap.Clips[0]["visual"], snap.Clips[0]["pictureMotion"] = domain.DefaultClipVisual(), *motion
	snap.Clips[1]["visual"] = domain.DefaultClipVisual()
	p, err := c.CompileV5(context.Background(), snap, Options{Mode: "final", Width: 320, Height: 180}, resolve)
	if err != nil || p.Visuals[1].FrameStart != p.Visuals[1].FrameEndExclusive {
		t.Fatal("zero-frame fixture", err)
	}
	changed := filepath.Join(root, "changed.png")
	b, err := os.ReadFile(sources["motion"].Path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)/2] ^= 1
	if err = os.WriteFile(changed, b, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, code string
		resolver   PlanResolver
	}{
		{"revoked", "forbidden", func(ctx context.Context, s domain.RenderSource) (string, error) {
			if s.AssetID == other.ID {
				return "", domain.E("forbidden", "source permission revoked")
			}
			return resolve(ctx, s)
		}},
		{"changed-bytes", "source_changed", func(ctx context.Context, s domain.RenderSource) (string, error) {
			if s.AssetID == other.ID {
				return changed, nil
			}
			return resolve(ctx, s)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := filepath.Join(root, tc.name+".mp4")
			_, err := RenderFromPlanV5(context.Background(), p, tc.resolver, target, c)
			var de *domain.Error
			if !errors.As(err, &de) || de.Code != tc.code {
				t.Fatalf("zero-frame source escaped verification: %v", err)
			}
			if _, stat := os.Stat(target); !os.IsNotExist(stat) {
				t.Fatal("failed source verification produced an output")
			}
		})
	}
}
