package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

// These 43 deterministic cases execute the shipped V4 expression generator,
// not a separately copied expression. The numerical oracle below is independent
// and samples both stereo channels, frame chunk boundaries, and retained slices.
func TestFadesV4FortyThreeWindowSampleVectors(t *testing.T) {
	root := t.TempDir()
	if out := os.Getenv("ORAFO_FADES_V4_VECTOR_EVIDENCE"); out != "" {
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("new evidence destination required")
		}
		if e := os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		root = out
	}
	ctx := context.Background()
	cases := []domain.Row{}
	maxError := 0.0
	type vector struct {
		name          string
		d, w, n, i, o int64
	}
	vectors := []vector{{"whole", 960, 0, 960, 384, 432}, {"inside-in", 960, 48, 192, 384, 432}, {"last-tick-in", 960, 336, 48, 384, 432}, {"cross-in-platform", 960, 288, 192, 384, 432}, {"platform", 960, 384, 144, 384, 432}, {"cross-out", 960, 480, 240, 384, 432}, {"inside-out", 960, 576, 192, 384, 432}, {"last-tick-out", 960, 912, 48, 384, 432}, {"touching", 960, 384, 288, 480, 480}, {"disabled-in", 960, 336, 624, 0, 480}, {"disabled-out", 960, 240, 720, 480, 0}, {"identity-math-only", 960, 48, 912, 0, 0}}
	input := func(w, n int64) []byte {
		b := make([]byte, n*16)
		for local := int64(0); local < n; local++ {
			for ch := int64(0); ch < 2; ch++ {
				v := .23*math.Cos(float64(w+local)*.037) + float64((w+local)%11)*.0001
				if ch == 1 {
					v = -.19*math.Sin(float64(w+local)*.079) - float64((w+local)%7)*.0002
				}
				binary.LittleEndian.PutUint64(b[local*16+ch*8:], math.Float64bits(v))
			}
		}
		return b
	}
	run := func(v vector, chunk int64) []byte {
		t.Helper()
		file := filepath.Join(root, fmt.Sprintf("%s-%d.f64", v.name, chunk))
		raw := input(v.w, v.n)
		if e := os.WriteFile(file, raw, 0600); e != nil {
			t.Fatal(e)
		}
		envelope := &domain.RenderAudioEnvelopeV4{Samples: domain.ClipAudioFadesSamples{BasisSamples: v.d, OffsetSamples: v.w, FadeInSamples: v.i, FadeOutSamples: v.o, DurationSamples: v.n}}
		filter := fmt.Sprintf("aformat=sample_fmts=dblp,asetnsamples=n=%d:p=0,asetpts=N/SR/TB,%s", chunk, envelopeExpressionV4(envelope))
		return parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-f", "f64le", "-ar", "48000", "-ac", "2", "-i", file, "-af", filter, "-c:a", "pcm_f64le", "-f", "f64le", "-")
	}
	check := func(name string, v vector, actual []byte) {
		t.Helper()
		raw := input(v.w, v.n)
		if len(actual) != len(raw) {
			t.Fatal("sample length", name)
		}
		errmax := 0.0
		for n := int64(0); n < v.n; n++ {
			pos := v.w + n
			gain := 1.0
			if v.i > 0 {
				gain *= math.Min(1, math.Max(0, float64(pos)/float64(v.i-1)))
			}
			if v.o > 0 {
				gain *= math.Min(1, math.Max(0, float64(v.d-1-pos)/float64(v.o-1)))
			}
			for ch := 0; ch < 2; ch++ {
				want := readF64(raw, int(n), ch) * gain
				got := readF64(actual, int(n), ch)
				err := math.Abs(got - want)
				if !math.IsNaN(got) && err <= 2e-12 {
					errmax = math.Max(errmax, err)
				} else {
					t.Fatalf("%s sample%d ch%d got%.17g want%.17g error%g", name, n, ch, got, want, err)
				}
			}
		}
		maxError = math.Max(maxError, errmax)
		cases = append(cases, domain.Row{"name": name, "samplesPerChannel": v.n, "maxError": errmax, "tolerance": 2e-12, "passed": true})
	}
	for _, v := range vectors {
		for _, chunk := range []int64{1, 17, 1024} {
			name := fmt.Sprintf("%s-chunk%d", v.name, chunk)
			t.Run(name, func(t *testing.T) { check(name, v, run(v, chunk)) })
		}
	}
	original := vector{"split-whole", 960, 0, 960, 384, 432}
	whole := run(original, 17)
	for _, at := range []int64{48, 288, 432, 576, 864} {
		name := fmt.Sprintf("split-concat-%d", at)
		t.Run(name, func(t *testing.T) {
			left, right := original, original
			left.name = name + "-left"
			left.n = at
			right.name = name + "-right"
			right.w = at
			right.n = 960 - at
			joined := append(run(left, 17), run(right, 17)...)
			if !bytes.Equal(joined, whole) {
				t.Fatal("same pre-envelope PCM did not preserve original curve exactly")
			}
			check(name, original, joined)
		})
	}
	for _, v := range []vector{{"one-tick-in", 48, 0, 48, 48, 0}, {"one-tick-out", 48, 0, 48, 0, 48}} {
		t.Run(v.name, func(t *testing.T) {
			actual := run(v, 17)
			check(v.name, v, actual)
			zero := 0
			if v.o > 0 {
				zero = 47
			}
			for ch := 0; ch < 2; ch++ {
				if readF64(actual, zero, ch) != 0 {
					t.Fatal("closed endpoint is not exactly zero")
				}
			}
		})
	}
	if len(cases) != 43 {
		t.Fatal("wrong corpus size", len(cases))
	}
	profile, e := NewPlanCompiler().ProfileV4(ctx)
	if e != nil {
		t.Fatal(e)
	}
	parityWriteJSON(t, filepath.Join(root, "result.json"), domain.Row{"passed": true, "cases": cases, "caseCount": 43, "maxError": maxError, "tolerance": 2e-12, "profile": profile, "engine": domain.RenderAudioEnvelopeEngineV4, "identityMathOnlyNotPersistable": true, "basis": "exact pre-envelope PCM; rate-dependent WSOLA segmentation is not claimed invariant"})
}
