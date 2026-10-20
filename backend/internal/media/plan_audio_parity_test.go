package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"orafo/internal/domain"
)

// This test measures real decoded outputs. It does not derive expected sound
// from buildAudioGraph, nor does it invoke a service, provider, DB or worker.
type paritySource struct {
	Name, ID, Entity, Take, Path, MIME, SHA string
	Size                                    int64
}
type parityClip struct {
	Source              string
	Start, In, Duration int64
	Rate                domain.RenderRational
	Gain                float64
	Muted, Locked       bool
}
type parityMeasurement struct {
	Case               string     `json:"case"`
	PlanDigest         string     `json:"planDigest"`
	Proxy              PlanReport `json:"proxyReport"`
	Final              PlanReport `json:"finalReport"`
	ProxyPCMSHA        string     `json:"proxyPCMSHA"`
	FinalPCMSHA        string     `json:"finalPCMSHA"`
	ProxyAACSHA        string     `json:"proxyAACSHA"`
	FinalAACSHA        string     `json:"finalAACSHA"`
	PCMEqual           bool       `json:"pcmEqual"`
	AACEqual           bool       `json:"aacEqual"`
	DecodedSamples     int        `json:"decodedSamples"`
	Amplitude440       float64    `json:"amplitude440"`
	Amplitude880       float64    `json:"amplitude880"`
	Amplitude660       float64    `json:"amplitude660"`
	GainDBError        float64    `json:"gainDBError"`
	Peak               float64    `json:"peak"`
	GapPeak            float64    `json:"gapPeak"`
	TailPeak           float64    `json:"tailPeak"`
	FirstImpulseSample int        `json:"firstImpulseSample"`
	LastImpulseSample  int        `json:"lastImpulseSample"`
	Errors             []string   `json:"errors"`
}

func parityID(n int) string      { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
func parityHash(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
func parityWriteJSON(t *testing.T, path string, value any) {
	t.Helper()
	b, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}
func parityCommand(t *testing.T, ctx context.Context, bin string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(ctx, bin, args...)
	var out, errout bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errout
	if e := cmd.Run(); e != nil {
		t.Fatalf("local media command: %v\n%s", e, errout.String())
	}
	return out.Bytes()
}
func parityWAV(t *testing.T, path string, seconds int, sample func(int) float64) {
	t.Helper()
	const rate = 48000
	frames := seconds * rate
	data := make([]byte, 44+frames*4)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 2)
	binary.LittleEndian.PutUint32(data[24:], rate)
	binary.LittleEndian.PutUint32(data[28:], rate*4)
	binary.LittleEndian.PutUint16(data[32:], 4)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(frames*4))
	for i := 0; i < frames; i++ {
		v := sample(i)
		if math.Abs(v) > 1 {
			t.Fatal("synthetic sample exceeds PCM input")
		}
		s := int16(math.Round(v * 32767))
		binary.LittleEndian.PutUint16(data[44+i*4:], uint16(s))
		binary.LittleEndian.PutUint16(data[46+i*4:], uint16(s))
	}
	if e := os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
}
func parityDecode(t *testing.T, ctx context.Context, path string) ([]byte, []float64) {
	t.Helper()
	raw := parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", path, "-map", "0:a:0", "-vn", "-ar", "48000", "-ac", "2", "-f", "f32le", "-")
	if len(raw)%8 != 0 {
		t.Fatal("actual decoded stereo is not frame aligned")
	}
	left := make([]float64, len(raw)/8)
	for i := range left {
		left[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i*8:])))
	}
	return raw, left
}
func parityAAC(t *testing.T, ctx context.Context, path string) []byte {
	return parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", path, "-map", "0:a:0", "-vn", "-c:a", "copy", "-f", "adts", "-")
}
func parityTone(samples []float64, start, end, freq float64) float64 {
	a, b := int(math.Round(start*48000)), int(math.Round(end*48000))
	if a < 0 || b > len(samples) || a >= b {
		return math.NaN()
	}
	var sin, cos float64
	for i := a; i < b; i++ {
		x := 2 * math.Pi * freq * float64(i) / 48000
		sin += samples[i] * math.Sin(x)
		cos += samples[i] * math.Cos(x)
	}
	return 2 * math.Hypot(sin, cos) / float64(b-a)
}
func parityPeak(samples []float64, start, end float64) (float64, int) {
	a, b := int(math.Round(start*48000)), int(math.Round(end*48000))
	if a < 0 {
		a = 0
	}
	if b > len(samples) {
		b = len(samples)
	}
	peak, at := 0.0, a
	for i := a; i < b; i++ {
		if v := math.Abs(samples[i]); v > peak {
			peak, at = v, i
		}
	}
	return peak, at
}
func paritySnapshot(sources map[string]paritySource, clips []parityClip) domain.Snapshot {
	p := domain.Project{ID: parityID(1), WorkspaceID: parityID(2), BranchID: parityID(3), TimelineID: parityID(4), Revision: 1, BranchHeadRevision: 1}
	row := func(id string) domain.Row {
		return domain.Row{"id": id, "workspaceId": p.WorkspaceID, "projectId": p.ID, "branchId": p.BranchID, "revision": int64(1)}
	}
	s := domain.Snapshot{Project: p, Timeline: row(p.TimelineID), Tracks: []domain.Row{}, Entities: []domain.Row{}, Takes: []domain.Row{}, Assets: []domain.Row{}, Clips: []domain.Row{}, Captions: []domain.Row{}}
	s.Timeline["timebase"] = int64(1000)
	s.Timeline["frameRate"] = domain.Row{"numerator": 25, "denominator": 1}
	used := map[string]bool{}
	for i, c := range clips {
		a := sources[c.Source]
		track := row(parityID(100 + i))
		track["timelineId"] = p.TimelineID
		track["kind"] = "video"
		track["order"] = i
		track["muted"] = c.Muted
		track["locked"] = c.Locked
		s.Tracks = append(s.Tracks, track)
		if !used[a.ID] {
			used[a.ID] = true
			entity := row(a.Entity)
			entity["type"] = "video"
			entity["title"] = "明确合成 " + a.Name
			s.Entities = append(s.Entities, entity)
			take := row(a.Take)
			take["entityId"] = a.Entity
			take["assetId"] = a.ID
			take["selected"] = false
			take["status"] = "candidate"
			s.Takes = append(s.Takes, take)
			asset := row(a.ID)
			asset["mimeType"] = a.MIME
			asset["sha256"] = a.SHA
			asset["size"] = a.Size
			asset["name"] = a.Name
			s.Assets = append(s.Assets, asset)
		}
		clip := row(parityID(200 + i))
		clip["timelineId"] = p.TimelineID
		clip["entityId"] = a.Entity
		clip["takeId"] = a.Take
		clip["trackId"] = track["id"]
		clip["kind"] = "media"
		clip["startTick"] = c.Start
		clip["sourceInTick"] = c.In
		clip["durationTick"] = c.Duration
		clip["timebase"] = int64(1000)
		clip["sourceTimebase"] = int64(1000)
		clip["playbackRate"] = domain.Row{"numerator": c.Rate.Numerator, "denominator": c.Rate.Denominator}
		clip["volume"] = c.Gain
		s.Clips = append(s.Clips, clip)
	}
	return s
}

func TestPlanAudioParityRealFFmpeg(t *testing.T) {
	if testing.Short() {
		t.Skip("real FFmpeg media test excluded by -short")
	}
	for _, bin := range []string{env("ORAFO_FFMPEG", "ffmpeg"), env("ORAFO_FFPROBE", "ffprobe")} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skipf("explicit external gate %s: %v", bin, e)
		}
	}
	root := os.Getenv("ORAFO_AUDIO_PARITY_EVIDENCE")
	if root == "" {
		root = t.TempDir()
	} else {
		var e error
		root, e = filepath.Abs(root)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = os.Stat(root); !os.IsNotExist(e) {
			t.Fatal("evidence path must be new; refusing overwrite")
		}
		if e = os.MkdirAll(root, 0700); e != nil {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	parityWriteJSON(t, filepath.Join(root, "execution.json"), domain.Row{"startedAt": time.Now().UTC(), "test": t.Name(), "providerCalls": 0, "businessWrites": 0, "actualFFmpeg": true, "previewIsBrowser": false})
	sources := map[string]paritySource{}
	definitions := []struct {
		name, color          string
		amplitude, frequency float64
		video                bool
	}{{"tone440", "red", .025, 440, true}, {"tone880", "blue", .025, 880, true}, {"markers", "green", .025, 0, true}, {"loud440", "yellow", .7, 440, true}, {"impulses", "", 0, 0, false}}
	for i, d := range definitions {
		wav := filepath.Join(root, d.name+".wav")
		parityWAV(t, wav, 6, func(n int) float64 {
			if d.name == "impulses" {
				if n == 24000 || n == 95952 {
					return .8
				}
				return 0
			}
			f := d.frequency
			if d.name == "markers" {
				f = []float64{220, 660, 1320}[min(n/96000, 2)]
			}
			return d.amplitude * math.Sin(2*math.Pi*f*float64(n)/48000)
		})
		path, mime := wav, "audio/wav"
		if d.video {
			path = filepath.Join(root, d.name+".mov")
			mime = "video/quicktime"
			parityCommand(t, ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-y", "-f", "lavfi", "-i", "color=c="+d.color+":s=160x160:r=25:d=6", "-i", wav, "-map", "0:v:0", "-map", "1:a:0", "-c:v", "libx264", "-preset", "ultrafast", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "pcm_s16le", "-t", "6", path)
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		sources[d.name] = paritySource{d.name, parityID(10 + i), parityID(20 + i), parityID(30 + i), path, mime, parityHash(raw), int64(len(raw))}
	}
	parityWriteJSON(t, filepath.Join(root, "source-identities-before.json"), sources)
	resolver := func(ctx context.Context, want domain.RenderSource) (string, error) {
		for _, s := range sources {
			if s.ID == want.AssetID {
				b, e := os.ReadFile(s.Path)
				if e != nil {
					return "", e
				}
				if parityHash(b) != want.SHA256 || int64(len(b)) != want.Size {
					return "", fmt.Errorf("test source hash changed")
				}
				return s.Path, nil
			}
		}
		return "", fmt.Errorf("unowned source")
	}
	one := domain.RenderRational{Numerator: 1, Denominator: 1}
	clip := func(name string) parityClip { return parityClip{Source: name, Duration: 3000, Rate: one, Gain: 1} }
	a, b := clip("tone440"), clip("tone880")
	b.Locked = true
	mutedA, mutedB := a, b
	mutedA.Muted = true
	mutedB.Muted = true
	cases := []struct {
		name                      string
		clips                     []parityClip
		want440, want880, want660 float64
		windowStart, windowEnd    float64
		silence                   bool
		gap                       bool
		tail                      bool
		pulse                     bool
		limiter                   bool
	}{
		{name: "covered_two_video_mix", clips: []parityClip{a, b}, want440: .025, want880: .025, windowStart: .5, windowEnd: 1.5},
		{name: "muted_top_retains_lower", clips: []parityClip{a, mutedB}, want440: .025, windowStart: .5, windowEnd: 1.5},
		{name: "muted_lower_retains_top", clips: []parityClip{mutedA, b}, want880: .025, windowStart: .5, windowEnd: 1.5},
		{name: "all_muted_is_real_silence", clips: []parityClip{mutedA, mutedB}, windowStart: .5, windowEnd: 1.5, silence: true},
	}
	for _, gain := range []float64{.5, 1, 2, 4} {
		g := a
		g.Gain = gain
		g.Duration = 2000
		cases = append(cases, struct {
			name                      string
			clips                     []parityClip
			want440, want880, want660 float64
			windowStart, windowEnd    float64
			silence                   bool
			gap                       bool
			tail                      bool
			pulse                     bool
			limiter                   bool
		}{name: "gain_" + strconv.FormatFloat(gain, 'f', 1, 64), clips: []parityClip{g}, want440: .025 * gain, windowStart: .5, windowEnd: 1.5})
	}
	cases = append(cases,
		struct {
			name                      string
			clips                     []parityClip
			want440, want880, want660 float64
			windowStart, windowEnd    float64
			silence                   bool
			gap                       bool
			tail                      bool
			pulse                     bool
			limiter                   bool
		}{name: "source_in_rate_half_gap", clips: []parityClip{{Source: "markers", Start: 500, In: 2500, Duration: 2000, Rate: domain.RenderRational{Numerator: 1, Denominator: 2}, Gain: 1}}, want660: .025, windowStart: 1, windowEnd: 2, gap: true},
		struct {
			name                      string
			clips                     []parityClip
			want440, want880, want660 float64
			windowStart, windowEnd    float64
			silence                   bool
			gap                       bool
			tail                      bool
			pulse                     bool
			limiter                   bool
		}{name: "source_in_rate_two_gap", clips: []parityClip{{Source: "markers", Start: 500, In: 2000, Duration: 1000, Rate: domain.RenderRational{Numerator: 2, Denominator: 1}, Gain: 1}}, want660: .025, windowStart: .7, windowEnd: 1.2, gap: true},
		struct {
			name                      string
			clips                     []parityClip
			want440, want880, want660 float64
			windowStart, windowEnd    float64
			silence                   bool
			gap                       bool
			tail                      bool
			pulse                     bool
			limiter                   bool
		}{name: "ceil_frame_tail", clips: []parityClip{{Source: "tone440", Duration: 2001, Rate: one, Gain: 1}}, want440: .025, windowStart: .5, windowEnd: 1.5, tail: true},
		struct {
			name                      string
			clips                     []parityClip
			want440, want880, want660 float64
			windowStart, windowEnd    float64
			silence                   bool
			gap                       bool
			tail                      bool
			pulse                     bool
			limiter                   bool
		}{name: "limiter_high_gain", clips: []parityClip{{Source: "loud440", Duration: 2000, Rate: one, Gain: 4}}, windowStart: .5, windowEnd: 1.5, limiter: true},
		struct {
			name                      string
			clips                     []parityClip
			want440, want880, want660 float64
			windowStart, windowEnd    float64
			silence                   bool
			gap                       bool
			tail                      bool
			pulse                     bool
			limiter                   bool
		}{name: "impulse_lookahead_and_tail", clips: []parityClip{{Source: "impulses", Duration: 2000, Rate: one, Gain: 1}}, windowStart: .6, windowEnd: 1.6, pulse: true},
	)
	compiler := NewPlanCompiler()
	results := []parityMeasurement{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(root, tc.name)
			if e := os.Mkdir(dir, 0700); e != nil {
				t.Fatal(e)
			}
			snap := paritySnapshot(sources, tc.clips)
			plan, e := compiler.Compile(ctx, snap, Options{Mode: "final", Width: 320, Height: 180}, resolver)
			if e != nil {
				parityWriteJSON(t, filepath.Join(dir, "failure.json"), domain.Row{"stage": "compile", "error": e.Error()})
				t.Fatal(e)
			}
			parityWriteJSON(t, filepath.Join(dir, "plan.json"), plan)
			parityWriteJSON(t, filepath.Join(dir, "snapshot.json"), snap)
			proxyFile, finalFile := filepath.Join(dir, "proxy.m4a"), filepath.Join(dir, "final.mp4")
			proxy, e := RenderAudioPlan(ctx, plan, resolver, proxyFile, compiler)
			if e != nil {
				parityWriteJSON(t, filepath.Join(dir, "failure.json"), domain.Row{"stage": "proxy", "error": e.Error()})
				t.Fatal(e)
			}
			final, e := RenderFromPlan(ctx, plan, resolver, finalFile, compiler)
			if e != nil {
				parityWriteJSON(t, filepath.Join(dir, "failure.json"), domain.Row{"stage": "final", "error": e.Error()})
				t.Fatal(e)
			}
			proxyRaw, samples := parityDecode(t, ctx, proxyFile)
			finalRaw, _ := parityDecode(t, ctx, finalFile)
			proxyAAC, finalAAC := parityAAC(t, ctx, proxyFile), parityAAC(t, ctx, finalFile)
			m := parityMeasurement{Case: tc.name, PlanDigest: plan.PlanDigest, Proxy: proxy, Final: final, ProxyPCMSHA: parityHash(proxyRaw), FinalPCMSHA: parityHash(finalRaw), ProxyAACSHA: parityHash(proxyAAC), FinalAACSHA: parityHash(finalAAC), PCMEqual: bytes.Equal(proxyRaw, finalRaw), AACEqual: bytes.Equal(proxyAAC, finalAAC), DecodedSamples: len(samples), Errors: []string{}}
			m.Amplitude440 = parityTone(samples, tc.windowStart, tc.windowEnd, 440)
			m.Amplitude880 = parityTone(samples, tc.windowStart, tc.windowEnd, 880)
			m.Amplitude660 = parityTone(samples, tc.windowStart, tc.windowEnd, 660)
			m.Peak, _ = parityPeak(samples, 0, float64(plan.Output.AudioSampleCount)/48000)
			check := func(ok bool, message string) {
				if !ok {
					m.Errors = append(m.Errors, message)
				}
			}
			check(m.PCMEqual, "proxy/final actual decoded PCM differs")
			check(m.AACEqual, "proxy/final actual AAC packets differ")
			check(proxy.RenderPlan.PlanDigest == final.RenderPlan.PlanDigest && proxy.RenderPlan.PlanDigest == plan.PlanDigest, "output receipts do not match same plan")
			if !tc.pulse && !tc.limiter && !tc.silence {
				main := max(tc.want440, tc.want880, tc.want660)
				for _, tone := range []struct {
					name      string
					got, want float64
				}{{"440", m.Amplitude440, tc.want440}, {"880", m.Amplitude880, tc.want880}, {"660", m.Amplitude660, tc.want660}} {
					if tone.want > 0 {
						db := 20 * math.Log10(tone.got/tone.want)
						m.GainDBError = max(m.GainDBError, math.Abs(db))
						check(math.Abs(db) <= .25, fmt.Sprintf("tone%s gain error %.6fdB exceeds .25dB", tone.name, db))
					} else {
						check(tone.got < main*.01, fmt.Sprintf("unexpected tone%s %.9f is not below -40dB", tone.name, tone.got))
					}
				}
			}
			if tc.silence {
				check(m.Peak < 1e-7, "all-muted output is audible")
			}
			if tc.gap {
				m.GapPeak, _ = parityPeak(samples, .1, .35)
				check(m.GapPeak < .025*.01, "leading program gap is not silent")
			}
			if tc.tail {
				m.TailPeak, _ = parityPeak(samples, 2.025, 2.039)
				check(plan.Output.OutputDurationTick == 2040, "partial last frame was not padded to 2040ms")
				check(m.TailPeak < .025*.01, "ceil padding tail is not silent below -40dB")
			}
			if tc.limiter {
				check(m.Peak < 1.05 && m.Peak > .8, fmt.Sprintf("actual AAC peak %.6f does not reflect bounded loud limiter output", m.Peak))
			}
			if tc.pulse {
				first, at := parityPeak(samples, .49, .51)
				last, lastAt := parityPeak(samples, 1.995, 2)
				m.FirstImpulseSample = at
				m.LastImpulseSample = lastAt
				m.TailPeak = last
				check(first > .1 && last > .1, "middle or final impulse was lost")
				check(math.Abs(float64(at-24000)) <= 64, fmt.Sprintf("middle impulse moved to %d, expected24000", at))
				check(math.Abs(float64(lastAt-95952)) <= 64, fmt.Sprintf("tail impulse moved to%d, expected95952", lastAt))
			}
			parityWriteJSON(t, filepath.Join(dir, "measurement.json"), m)
			results = append(results, m)
			t.Logf("actual measurement %s", mustParityJSON(m))
			for _, message := range m.Errors {
				t.Error(message)
			}
		})
	}
	parityWriteJSON(t, filepath.Join(root, "measurements.json"), results)
	csvFile, e := os.Create(filepath.Join(root, "measurements.csv"))
	if e != nil {
		t.Fatal(e)
	}
	w := csv.NewWriter(csvFile)
	_ = w.Write([]string{"case", "pcmEqual", "aacEqual", "decodedSamples", "amp440", "amp880", "amp660", "gainErrorDB", "peak", "gapPeak", "tailPeak", "encoderDelay", "padding", "firstImpulseSample", "lastImpulseSample", "errors"})
	for _, m := range results {
		_ = w.Write([]string{m.Case, strconv.FormatBool(m.PCMEqual), strconv.FormatBool(m.AACEqual), strconv.Itoa(m.DecodedSamples), fmt.Sprint(m.Amplitude440), fmt.Sprint(m.Amplitude880), fmt.Sprint(m.Amplitude660), fmt.Sprint(m.GainDBError), fmt.Sprint(m.Peak), fmt.Sprint(m.GapPeak), fmt.Sprint(m.TailPeak), fmt.Sprint(m.Proxy.Audio.EncoderDelaySamples), fmt.Sprint(m.Proxy.Audio.PaddingSamples), fmt.Sprint(m.FirstImpulseSample), fmt.Sprint(m.LastImpulseSample), fmt.Sprint(m.Errors)})
	}
	w.Flush()
	if e = w.Error(); e != nil {
		t.Fatal(e)
	}
	if e = csvFile.Close(); e != nil {
		t.Fatal(e)
	}
	after := map[string]string{}
	for name, s := range sources {
		raw, e := os.ReadFile(s.Path)
		if e != nil {
			t.Fatal(e)
		}
		after[name] = parityHash(raw)
		if after[name] != s.SHA {
			t.Errorf("source %s original bytes changed", name)
		}
	}
	parityWriteJSON(t, filepath.Join(root, "source-identities-after.json"), after)
}
func mustParityJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
