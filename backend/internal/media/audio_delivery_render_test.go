package media

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func audioDeliveryRealV1(t *testing.T) string {
	t.Helper()
	if os.Getenv("ORAFO_AUDIO_DELIVERY_REAL") != "1" || runtime.GOOS != "linux" {
		t.Skip("requires isolated Linux audio delivery runtime")
	}
	root := os.Getenv("ORAFO_AUDIO_DELIVERY_EVIDENCE_DIR")
	if root == "" {
		return t.TempDir()
	}
	dir := filepath.Join(root, strings.ReplaceAll(t.Name(), "/", "_"))
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	return dir
}
func audioWriteWAV24V1(t *testing.T, file string, samples int64, channels int, signal func(int64, int) float64) {
	t.Helper()
	f, e := os.Create(file)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	n := samples * int64(channels) * 3
	h := make([]byte, 44)
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(n+36))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], uint16(channels))
	binary.LittleEndian.PutUint32(h[24:], 48000)
	binary.LittleEndian.PutUint32(h[28:], uint32(48000*channels*3))
	binary.LittleEndian.PutUint16(h[32:], uint16(channels*3))
	binary.LittleEndian.PutUint16(h[34:], 24)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(n))
	if _, e = f.Write(h); e != nil {
		t.Fatal(e)
	}
	block := make([]byte, 0, 48000*channels*3)
	for i := int64(0); i < samples; i++ {
		for ch := 0; ch < channels; ch++ {
			x := int32(math.Round(math.Max(-1, math.Min(1-1.0/8388608, signal(i, ch))) * 8388608))
			block = append(block, byte(x), byte(x>>8), byte(x>>16))
		}
		if len(block) >= cap(block) {
			if _, e = f.Write(block); e != nil {
				t.Fatal(e)
			}
			block = block[:0]
		}
	}
	if _, e = f.Write(block); e != nil {
		t.Fatal(e)
	}
}
func audioReadWAV24V1(t *testing.T, file string) []float64 {
	t.Helper()
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	if len(b) < 44 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		t.Fatal("not RIFF WAVE")
	}
	for i := 12; i+8 <= len(b); {
		n := int(binary.LittleEndian.Uint32(b[i+4:]))
		if n < 0 || i+8+n > len(b) {
			t.Fatal("invalid WAV chunk")
		}
		if string(b[i:i+4]) == "data" {
			data := b[i+8 : i+8+n]
			if len(data)%6 != 0 {
				t.Fatal("not stereo PCM24")
			}
			out := make([]float64, len(data)/3)
			for j := range out {
				v := int32(data[j*3]) | int32(data[j*3+1])<<8 | int32(data[j*3+2])<<16
				if v&0x800000 != 0 {
					v |= ^int32(0xffffff)
				}
				out[j] = float64(v) / 8388608
			}
			return out
		}
		i += 8 + n + n%2
	}
	t.Fatal("WAV data missing")
	return nil
}
func audioRealPlanV1(t *testing.T, file string, duration int64, mutate func(*domain.Snapshot)) (domain.AudioRenderPlanV1, PlanResolver) {
	t.Helper()
	s, _, _ := audioDeliveryFixtureV1()
	sum, size, e := objectstore.HashFile(file)
	if e != nil {
		t.Fatal(e)
	}
	s.Assets[0]["sha256"] = sum
	s.Assets[0]["size"] = size
	s.Clips[0]["durationTick"] = duration
	if mutate != nil {
		mutate(&s)
	}
	pr, e := AudioDeliveryProfileV1(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	src := domain.RenderSource{AssetID: domain.String(s.Assets[0], "id"), ProjectID: s.Project.ID, SHA256: sum, Size: size, MIMEType: "audio/wav"}
	src, e = ProbeAudioDeliverySourceV1(context.Background(), src, file)
	if e != nil {
		t.Fatal(e)
	}
	p := mustAudioDeliveryV1(t, s, pr, []domain.RenderSource{src})
	return p, func(ctx context.Context, want domain.RenderSource) (string, error) {
		if want.AssetID != src.AssetID || want.SHA256 != src.SHA256 {
			return "", fmt.Errorf("wrong source")
		}
		return file, ctx.Err()
	}
}
func audioSaveReportV1(t *testing.T, dir string, p domain.AudioRenderPlanV1, r AudioDeliveryReportV1) {
	t.Helper()
	for name, v := range map[string]any{"plan.json": p, "report.json": r} {
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestAudioDeliveryV1RealExact1001msStereo(t *testing.T) {
	root := audioDeliveryRealV1(t)
	source := filepath.Join(root, "source.wav")
	audioWriteWAV24V1(t, source, 48048, 2, func(i int64, ch int) float64 {
		if i < 7*48 {
			return 0
		}
		return .1 * float64(ch+1) * math.Sin(2*math.Pi*float64(317+ch*211)*float64(i)/48000)
	})
	p, res := audioRealPlanV1(t, source, 1001, nil)
	target := filepath.Join(root, "output.wav")
	r, e := RenderAudioDeliveryV1(context.Background(), p, res, target)
	if e != nil {
		t.Fatal(e)
	}
	audioSaveReportV1(t, root, p, r)
	if r.DecodedSamples != 48048 || r.IntendedSamples != 48048 || r.EncoderDelaySamples != 0 || r.PaddingSamples != 0 || r.Loudness.IntegratedLUFS == nil || r.Loudness.RangeStatus != "too-short" {
		t.Fatal(r)
	}
	got, want := audioReadWAV24V1(t, target), audioReadWAV24V1(t, source)
	if len(got) != len(want) {
		t.Fatal("PCM length")
	}
	for i := range got {
		if math.Abs(got[i]-want[i]) > 1.1/8388608 {
			t.Fatalf("PCM mismatch sample %d got %.9f expected %.9f", i/2, got[i], want[i])
		}
	}
	old, _ := os.ReadFile(target)
	if _, e = RenderAudioDeliveryV1(context.Background(), p, res, target); e == nil {
		t.Fatal("existing output overwritten")
	}
	after, _ := os.ReadFile(target)
	if string(old) != string(after) {
		t.Fatal("existing bytes changed")
	}
}
func TestAudioDeliveryV1RealMonoGainFadeAndMute(t *testing.T) {
	root := audioDeliveryRealV1(t)
	source := filepath.Join(root, "source.wav")
	audioWriteWAV24V1(t, source, 48000, 1, func(i int64, ch int) float64 { return .2 })
	p, res := audioRealPlanV1(t, source, 1000, func(s *domain.Snapshot) {
		s.Clips[0]["volume"] = .5
		s.Clips[0]["audioFades"] = domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: 1000, FadeInTick: 200, FadeOutTick: 250}
	})
	target := filepath.Join(root, "output.wav")
	r, e := RenderAudioDeliveryV1(context.Background(), p, res, target)
	if e != nil {
		t.Fatal(e)
	}
	audioSaveReportV1(t, root, p, r)
	pcm := audioReadWAV24V1(t, target)
	sourceValue := math.Round(.2*8388608) / 8388608
	for n := int64(0); n < 48000; n++ {
		in := math.Min(1, float64(n)/float64(9600-1))
		out := math.Min(1, float64(48000-1-n)/float64(12000-1))
		want := sourceValue * .5 * in * out
		for ch := 0; ch < 2; ch++ {
			if math.Abs(pcm[n*2+int64(ch)]-want) > 1.1/8388608 {
				t.Fatalf("fade oracle %d ch%d got %.9f expected %.9f", n, ch, pcm[n*2+int64(ch)], want)
			}
		}
	}
	p, res = audioRealPlanV1(t, source, 1000, func(s *domain.Snapshot) { s.Tracks[0]["muted"] = true })
	r, e = RenderAudioDeliveryV1(context.Background(), p, res, filepath.Join(root, "muted.wav"))
	if e != nil {
		t.Fatal(e)
	}
	if r.Loudness.State != "silent" || r.Loudness.IntegratedLUFS != nil || r.Loudness.TruePeakDBTP != nil || r.Loudness.SamplePeakDBFS != nil {
		t.Fatal("silence must use null measurements", r.Loudness)
	}
}
func TestAudioDeliveryV1RealLimiterAndLoudnessOracle(t *testing.T) {
	root := audioDeliveryRealV1(t)
	source := filepath.Join(root, "source.wav")
	amp := math.Pow(10, -23.0/20)
	// EBU Tech 3341 test 1: stereo in-phase 1 kHz at -23 dBFS per-channel peak.
	audioWriteWAV24V1(t, source, 20*48000, 2, func(i int64, ch int) float64 { return amp * math.Sin(2*math.Pi*1000*float64(i)/48000) })
	p, res := audioRealPlanV1(t, source, 20000, nil)
	r, e := RenderAudioDeliveryV1(context.Background(), p, res, filepath.Join(root, "output.wav"))
	if e != nil {
		t.Fatal(e)
	}
	audioSaveReportV1(t, root, p, r)
	if r.Loudness.IntegratedLUFS == nil || math.Abs(*r.Loudness.IntegratedLUFS+23) > .1 || r.Loudness.SamplePeakDBFS == nil || math.Abs(*r.Loudness.SamplePeakDBFS+23) > .01 || r.Loudness.TruePeakDBTP == nil || math.Abs(*r.Loudness.TruePeakDBTP+23) > .2 {
		t.Fatal("independent EBU sine oracle", r.Loudness)
	}
	hot := filepath.Join(root, "hot.wav")
	audioWriteWAV24V1(t, hot, 48000, 2, func(i int64, ch int) float64 { return .7 * math.Sin(2*math.Pi*317*float64(i)/48000) })
	p, res = audioRealPlanV1(t, hot, 1000, func(s *domain.Snapshot) { s.Clips[0]["volume"] = 2 })
	r, e = RenderAudioDeliveryV1(context.Background(), p, res, filepath.Join(root, "limited.wav"))
	if e != nil {
		t.Fatal(e)
	}
	if r.Loudness.SamplePeakDBFS == nil || *r.Loudness.SamplePeakDBFS > 20*math.Log10(.950001) || *r.Loudness.SamplePeakDBFS < -1 {
		t.Fatal("limiter does not bound real PCM", r.Loudness)
	}
}
func TestAudioDeliveryV1RealTenMinutesAbove100MiB(t *testing.T) {
	root := audioDeliveryRealV1(t)
	source := filepath.Join(root, "source.wav")
	audioWriteWAV24V1(t, source, 600*48000, 2, func(i int64, ch int) float64 { return .04 * math.Sin(2*math.Pi*float64(317+ch*194)*float64(i)/48000) })
	p, res := audioRealPlanV1(t, source, 600000, nil)
	r, e := RenderAudioDeliveryV1(context.Background(), p, res, filepath.Join(root, "output.wav"))
	if e != nil {
		t.Fatal(e)
	}
	audioSaveReportV1(t, root, p, r)
	if r.Output.Size <= 100<<20 || r.Output.Size >= 1<<30 || r.DecodedSamples != 28800000 || r.IntendedSamples != 28800000 {
		t.Fatal("long PCM contract", r)
	}
}

func TestAudioDeliveryV1StrictMeasurementParser(t *testing.T) {
	log := "[Parsed_ebur128_0] Summary:\n Integrated loudness:\n I: -23.0 LUFS\n Threshold: -33.0 LUFS\n Loudness range:\n LRA: 0.0 LU\n Threshold: -43.0 LUFS\n LRA low: -23.0 LUFS\n LRA high: -23.0 LUFS\n True peak:\n Peak: -23.0 dBFS\n"
	stats := audioPCMStatsV1{nonzero: true, peak: math.Pow(10, -23.0/20)}
	if _, e := parseAudioMeterV1(log, stats, 20*48000); e != nil {
		t.Fatal(e)
	}
	for name, broken := range map[string]string{"empty": "", "partial": log[:len(log)-25], "duplicate": log + log, "nan": strings.Replace(log, "-23.0 LUFS", "nan LUFS", 1), "garbage": log + "partial second summary", "wrong-units": strings.Replace(log, "dBFS", "dBTP", 1), "infinite": strings.Replace(log, "-23.0 LUFS", "-inf LUFS", 1)} {
		t.Run(name, func(t *testing.T) {
			if _, e := parseAudioMeterV1(broken, stats, 960000); e == nil {
				t.Fatal("invalid measurement accepted")
			}
		})
	}
	r, e := parseAudioMeterV1(log, stats, 12000)
	if e != nil || r.IntegratedLUFS != nil || r.IntegratedStatus != "too-short" || r.LoudnessRangeLU != nil {
		t.Fatal("short signal semantics", r, e)
	}
	silent := strings.Replace(log, "Peak: -23.0 dBFS", "Peak: -inf dBFS", 1)
	r, e = parseAudioMeterV1(silent, audioPCMStatsV1{}, 48000)
	if e != nil || r.State != "silent" || r.TruePeakDBTP != nil {
		t.Fatal(r, e)
	}
	if _, e = parseAudioMeterV1(silent, stats, 48000); e == nil {
		t.Fatal("nonzero samples accepted infinite true peak")
	}
}

func TestAudioDeliveryV1RealTruePeakAndExecutionGuards(t *testing.T) {
	root := audioDeliveryRealV1(t)
	source := filepath.Join(root, "source.wav")
	// A band-limited 12 kHz sinusoid at pi/4 has sample peaks A/sqrt(2),
	// while its reconstructed full-period peak is A. Fade the boundaries so
	// an abrupt file edge is not the cause of the higher reconstructed peak.
	audioWriteWAV24V1(t, source, 48000, 2, func(n int64, ch int) float64 {
		window := math.Min(1, math.Min(float64(n)/4800, float64(47999-n)/4800))
		return .8 * window * math.Sin(2*math.Pi*12000*float64(n)/48000+math.Pi/4)
	})
	p, resolve := audioRealPlanV1(t, source, 1000, nil)
	target := filepath.Join(root, "output.wav")
	r, e := RenderAudioDeliveryV1(context.Background(), p, resolve, target)
	if e != nil {
		t.Fatal(e)
	}
	audioSaveReportV1(t, root, p, r)
	if r.Loudness.TruePeakDBTP == nil || r.Loudness.SamplePeakDBFS == nil || *r.Loudness.TruePeakDBTP-*r.Loudness.SamplePeakDBFS < 2 || math.Abs(*r.Loudness.TruePeakDBTP-20*math.Log10(.8)) > .4 {
		t.Fatal("true peak confused with sample peak", r.Loudness)
	}
	t.Run("forged-probe", func(t *testing.T) {
		q := cloneAudioDeliveryV1(t, p)
		q.Sources[0].Streams[0].DurationPTS += 48
		q.Sources[0].ProbeDigest = domain.AudioRenderProbeDigestV1(q.Sources[0])
		q.PlanDigest = domain.AudioRenderPlanDigestV1(q)
		if e := domain.ValidateAudioRenderPlanV1(q); e != nil {
			t.Fatal("forgery fixture not structurally valid", e)
		}
		out := filepath.Join(root, "forged-probe.wav")
		if _, e := RenderAudioDeliveryV1(context.Background(), q, resolve, out); e == nil {
			t.Fatal("unverified stream facts executed")
		}
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("failed probe published output")
		}
	})
	t.Run("changed-source", func(t *testing.T) {
		b, e := os.ReadFile(source)
		if e != nil {
			t.Fatal(e)
		}
		b[len(b)-1] ^= 1
		bad := filepath.Join(root, "changed-source.wav")
		if e = os.WriteFile(bad, b, 0600); e != nil {
			t.Fatal(e)
		}
		out := filepath.Join(root, "changed-output.wav")
		if _, e = RenderAudioDeliveryV1(context.Background(), p, func(context.Context, domain.RenderSource) (string, error) { return bad, nil }, out); e == nil {
			t.Fatal("changed original executed")
		}
		if _, e = os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("changed original published output")
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		out := filepath.Join(root, "cancelled.wav")
		if _, e := RenderAudioDeliveryV1(ctx, p, resolve, out); e == nil {
			t.Fatal("cancelled render succeeded")
		}
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("cancelled render published output")
		}
	})
	t.Run("wrong-output-length", func(t *testing.T) {
		short := filepath.Join(root, "short.wav")
		audioWriteWAV24V1(t, short, 24000, 2, func(int64, int) float64 { return .1 })
		if _, e := MeasureAudioDeliveryOutputV1(context.Background(), p, short); e == nil {
			t.Fatal("wrong sample duration accepted")
		}
	})
}
