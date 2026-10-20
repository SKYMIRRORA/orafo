package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func waveformWAV(t *testing.T, channels int, samples []float32) string {
	t.Helper()
	var b bytes.Buffer
	write := func(v any) {
		if e := binary.Write(&b, binary.LittleEndian, v); e != nil {
			t.Fatal(e)
		}
	}
	b.WriteString("RIFF")
	write(uint32(36 + len(samples)*4))
	b.WriteString("WAVEfmt ")
	write(uint32(16))
	write(uint16(3))
	write(uint16(channels))
	write(uint32(48000))
	write(uint32(48000 * channels * 4))
	write(uint16(channels * 4))
	write(uint16(32))
	b.WriteString("data")
	write(uint32(len(samples) * 4))
	write(samples)
	file := filepath.Join(t.TempDir(), "explicit-float.wav")
	if e := os.WriteFile(file, b.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	return file
}
func waveformFFmpeg(t *testing.T, args ...string) {
	t.Helper()
	c := exec.Command(env("ORAFO_FFMPEG", "ffmpeg"), append([]string{"-hide_banner", "-v", "error", "-nostdin", "-y"}, args...)...)
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("fixture: %v %s", e, b)
	}
}
func waveformWantCode(t *testing.T, e error, code string) {
	t.Helper()
	v, ok := e.(*domain.Error)
	if !ok || v.Code != code {
		t.Fatalf("want %s got %v", code, e)
	}
}
func TestWaveformExactStereoImpulsesLevelsAndPartialRange(t *testing.T) {
	samples := make([]float32, 1025*2)
	samples[0] = .75
	samples[255*2] = -.5
	samples[256*2+1] = .25
	samples[511*2+1] = -.875
	samples[1024*2] = 1.25
	file := waveformWAV(t, 2, samples)
	before, _, _ := objectstore.HashFileContext(context.Background(), file)
	d, e := decodeWaveform(context.Background(), file, nil)
	if e != nil {
		t.Fatal(e)
	}
	if d.samples != 1025 || d.channels != 2 || d.silent {
		t.Fatal(d.samples, d.channels, d.silent)
	}
	q := domain.WaveformRequest{Level: 0, StartBin: 0, BinCount: 4096}
	r := waveformWindow(data.Principal{}, q, domain.WaveformAlgorithmInfo{}, d)
	if !reflect.DeepEqual(r.Channels[0].Min, []float32{-.5, 0, 0, 0, 1.25}) || !reflect.DeepEqual(r.Channels[0].Max, []float32{.75, 0, 0, 0, 1.25}) || !reflect.DeepEqual(r.Channels[1].Min, []float32{0, -.875, 0, 0, 0}) || !reflect.DeepEqual(r.Channels[1].Max, []float32{0, .25, 0, 0, 0}) {
		t.Fatal(r.Channels)
	}
	q.Level = 1
	q.BinCount = 1
	r = waveformWindow(data.Principal{}, q, domain.WaveformAlgorithmInfo{}, d)
	if r.Window.EndSampleExclusive != 512 || r.Channels[0].Min[0] != -.5 || r.Channels[1].Max[0] != .25 {
		t.Fatal(r)
	}
	q.Level = 0
	q.StartBin = 4
	r = waveformWindow(data.Principal{}, q, domain.WaveformAlgorithmInfo{}, d)
	if r.Window.StartSample != 1024 || r.Window.EndSampleExclusive != 1025 || r.Channels[0].Min[0] != 1.25 {
		t.Fatal(r)
	}
	q.StartBin = 50
	r = waveformWindow(data.Principal{}, q, domain.WaveformAlgorithmInfo{}, d)
	if r.Window.StartSample != 1025 || r.Window.EndSampleExclusive != 1025 || r.Window.BinCount != 0 || len(r.Channels[0].Min) != 0 {
		t.Fatal(r)
	}
	after, _, _ := objectstore.HashFileContext(context.Background(), file)
	if before != after {
		t.Fatal("original changed")
	}
}
func TestWaveformSilentLowAmplitudeAndNoAudioAreDistinct(t *testing.T) {
	for _, value := range []float32{0, 1e-12} {
		samples := make([]float32, 1000)
		samples[500] = value
		d, e := decodeWaveform(context.Background(), waveformWAV(t, 1, samples), nil)
		if e != nil {
			t.Fatal(e)
		}
		r := waveformWindow(data.Principal{}, domain.WaveformRequest{Level: 0, BinCount: 4}, domain.WaveformAlgorithmInfo{}, d)
		want := "ready"
		if value == 0 {
			want = "silent"
		}
		if r.State != want || d.peaks[3] != value {
			t.Fatal(r.State, d.peaks)
		}
	}
	file := filepath.Join(t.TempDir(), "actual-video-no-audio.mp4")
	waveformFFmpeg(t, "-f", "lavfi", "-i", "color=black:s=32x32:d=0.12:r=25", "-c:v", "libx264", "-threads", "1", file)
	d, e := decodeWaveform(context.Background(), file, nil)
	if e != nil {
		t.Fatal(e)
	}
	r := waveformWindow(data.Principal{}, domain.WaveformRequest{Level: 8, BinCount: 100}, domain.WaveformAlgorithmInfo{}, d)
	if r.State != "no-audio" || r.StreamIndex != nil || len(r.Channels) != 0 || r.SampleCount != 0 {
		t.Fatal(r)
	}
	zero := 0
	_, e = decodeWaveform(context.Background(), file, &zero)
	waveformWantCode(t, e, "invalid_waveform_request")
}
func TestWaveformCompressedAACAndMP3AgainstIndependentPCMOracle(t *testing.T) {
	samples := make([]float32, 48000*2)
	for i := 0; i < 48000; i++ {
		samples[i*2] = float32(.3 * math.Sin(2*math.Pi*440*float64(i)/48000))
		samples[i*2+1] = float32(.2 * math.Sin(2*math.Pi*880*float64(i)/48000))
	}
	original := waveformWAV(t, 2, samples)
	for _, format := range []struct{ ext, codec string }{{"m4a", "aac"}, {"mp3", "libmp3lame"}} {
		t.Run(format.ext, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "compressed."+format.ext)
			waveformFFmpeg(t, "-i", original, "-c:a", format.codec, "-b:a", "192k", file)
			d, e := decodeWaveform(context.Background(), file, nil)
			if e != nil {
				t.Fatal(e)
			}
			// Independent command has no waveform filter, bucket writer or clock parser.
			raw, e := exec.Command(env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", file, "-map", "0:a:0", "-ar", "48000", "-f", "f32le", "pipe:1").Output()
			if e != nil {
				t.Fatal(e)
			}
			if int64(len(raw)/8) != d.samples || d.samples < 48000 || d.samples > 49152 {
				t.Fatal("priming/tail mismatch", len(raw)/8, d.samples)
			}
			for frame := 0; frame < len(raw)/8; frame += 256 {
				for channel := 0; channel < 2; channel++ {
					lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
					for i := frame; i < min(frame+256, len(raw)/8); i++ {
						v := math.Float32frombits(binary.LittleEndian.Uint32(raw[(i*2+channel)*4:]))
						lo = min(lo, v)
						hi = max(hi, v)
					}
					offset := (frame/256*2 + channel) * 2
					if d.peaks[offset] != lo || d.peaks[offset+1] != hi {
						t.Fatalf("bin %d channel %d differs", frame/256, channel)
					}
				}
			}
		})
	}
}
func TestWaveformExplicitAudioStreamAndDelayedClock(t *testing.T) {
	file := filepath.Join(t.TempDir(), "two-streams.mkv")
	waveformFFmpeg(t, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=0.1", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=0.1", "-map", "0:a", "-map", "1:a", "-c:a", "pcm_s16le", file)
	d, e := decodeWaveform(context.Background(), file, nil)
	if e != nil {
		t.Fatal(e)
	}
	if !d.silent || *d.selected != 0 {
		t.Fatal(d)
	}
	one := 1
	d, e = decodeWaveform(context.Background(), file, &one)
	if e != nil {
		t.Fatal(e)
	}
	if d.silent || *d.selected != 1 || len(d.streams) != 2 {
		t.Fatal(d)
	}
	delayed := filepath.Join(t.TempDir(), "delayed.mp4")
	waveformFFmpeg(t, "-f", "lavfi", "-i", "color=black:s=32x32:d=0.6:r=25", "-itsoffset", "0.25", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=0.2", "-map", "0:v", "-map", "1:a", "-c:v", "libx264", "-threads", "1", "-c:a", "aac", delayed)
	_, e = decodeWaveform(context.Background(), delayed, nil)
	waveformWantCode(t, e, "waveform_unsupported")
}
func waveformFakeService(t *testing.T, file string) (*WaveformService, data.Principal, domain.WaveformRequest, *atomic.Int64) {
	t.Helper()
	hash, size, e := objectstore.HashFileContext(context.Background(), file)
	if e != nil {
		t.Fatal(e)
	}
	p := data.Principal{WorkspaceID: domain.ID(), UserID: domain.ID()}
	q := domain.WaveformRequest{Source: domain.WaveformSource{AssetID: domain.ID(), SHA256: hash, Size: size}, Level: 8, BinCount: 2048}
	calls := &atomic.Int64{}
	s := &WaveformService{active: map[string]bool{}, cache: map[string]waveformCacheEntry{}, authorize: func(ctx context.Context, p data.Principal, id string) (domain.Row, error) {
		return domain.Row{"workspace_id": p.WorkspaceID, "sha256": hash, "size": size}, ctx.Err()
	}, resolve: func(context.Context, data.Principal, string) (string, error) { calls.Add(1); return file, nil }}
	return s, p, q, calls
}
func TestWaveformIdentityAuthorizationCacheAndCancellation(t *testing.T) {
	file := waveformWAV(t, 1, make([]float32, 100))
	s, p, q, calls := waveformFakeService(t, file)
	if _, e := s.Read(context.Background(), p, q); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Read(context.Background(), p, q); e != nil || calls.Load() != 1 {
		t.Fatal("cache miss", e, calls.Load())
	}
	other := p
	other.UserID = domain.ID()
	if _, e := s.Read(context.Background(), other, q); e != nil || calls.Load() != 2 {
		t.Fatal("actor cache isolation", e, calls.Load())
	}
	bad := q
	bad.Source.SHA256 = strings.Repeat("a", 64)
	_, e := s.Read(context.Background(), p, bad)
	waveformWantCode(t, e, "waveform_source_changed")
	oldAuth := s.authorize
	s.authorize = func(context.Context, data.Principal, string) (domain.Row, error) {
		return nil, domain.E("not_found", "revoked")
	}
	_, e = s.Read(context.Background(), p, q)
	waveformWantCode(t, e, "not_found")
	s.authorize = oldAuth
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, e = s.Read(ctx, p, q)
	if e == nil || len(s.active) != 0 {
		t.Fatal("cancel capacity leak", e)
	}
	// An actor revoked between initial authorization and final delivery receives no data/cache.
	s2, p2, q2, _ := waveformFakeService(t, file)
	checks := 0
	authorize := s2.authorize
	s2.authorize = func(ctx context.Context, p data.Principal, id string) (domain.Row, error) {
		checks++
		if checks > 1 {
			return nil, domain.E("not_found", "late revoke")
		}
		return authorize(ctx, p, id)
	}
	_, e = s2.Read(context.Background(), p2, q2)
	waveformWantCode(t, e, "not_found")
	if len(s2.cache) != 0 || len(s2.active) != 0 {
		t.Fatal("late revoked result retained")
	}
	// Correct metadata with wrong actual bytes is rejected before decoding.
	s3, p3, q3, _ := waveformFakeService(t, file)
	q3.Source.SHA256 = strings.Repeat("b", 64)
	s3.authorize = func(context.Context, data.Principal, string) (domain.Row, error) {
		return domain.Row{"workspace_id": p3.WorkspaceID, "sha256": q3.Source.SHA256, "size": q3.Source.Size}, nil
	}
	_, e = s3.Read(context.Background(), p3, q3)
	waveformWantCode(t, e, "waveform_source_changed")
}
func TestWaveformResourceBudgetsAndIncrementalPCM(t *testing.T) {
	d := &waveformData{channels: 2, silent: true}
	ctx, cancel := context.WithCancel(context.Background())
	w := &waveformPCMWriter{d: d, limit: 2, cancel: cancel}
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, []float32{.25, -.5, .75, -1})
	for _, v := range b.Bytes() {
		if _, e := w.Write([]byte{v}); e != nil {
			t.Fatal(e)
		}
	}
	if d.samples != 2 || !reflect.DeepEqual(d.peaks, []float32{.25, .75, -1, -.5}) {
		t.Fatal(d)
	}
	_, e := w.Write(make([]byte, 8))
	waveformWantCode(t, e, "waveform_limit")
	if ctx.Err() == nil {
		t.Fatal("budget did not cancel producer")
	}
	s, p, _, _ := waveformFakeService(t, waveformWAV(t, 1, make([]float32, 1)))
	owner := p.WorkspaceID + ":" + p.UserID
	if e := s.enter(owner); e != nil {
		t.Fatal(e)
	}
	waveformWantCode(t, s.enter(owner), "waveform_busy")
	if e := s.enter("other"); e != nil {
		t.Fatal(e)
	}
	waveformWantCode(t, s.enter("third"), "waveform_busy")
	s.leave(owner)
	if e := s.enter("third"); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 30; i++ {
		s.remember(domain.ID(), &waveformData{peaks: make([]float32, 1<<20)})
	}
	if len(s.cache) > 16 || s.cacheBytes > waveformCacheBudget {
		t.Fatal("unbounded cache")
	}
	for k, v := range s.cache {
		v.at = time.Now().Add(-16 * time.Minute)
		s.cache[k] = v
	}
	s.cached("absent")
	if len(s.cache) != 0 || s.cacheBytes != 0 {
		t.Fatal("expired cache retained")
	}
}
func TestWaveformMalformedAndCanceledInputNeverSilent(t *testing.T) {
	file := filepath.Join(t.TempDir(), "corrupt.wav")
	if e := os.WriteFile(file, []byte("RIFF not audio"), 0600); e != nil {
		t.Fatal(e)
	}
	d, e := decodeWaveform(context.Background(), file, nil)
	if e == nil || d != nil {
		t.Fatal("corruption appeared silent", d, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, e = decodeWaveform(ctx, waveformWAV(t, 1, make([]float32, 100)), nil)
	if e == nil {
		t.Fatal("canceled decode succeeded")
	}
	for _, line := range []string{"[Parsed_ashowinfo_2] n:0 pts:1 pts_time:0.1 fmt:flt channels:1 chlayout:mono rate:48000 nb_samples:100", "[Parsed_ashowinfo_2] n:0 pts:0 pts_time:0 fmt:flt channels:1 chlayout:mono rate:44100 nb_samples:100"} {
		ctx, cancel := context.WithCancel(context.Background())
		clock := &waveformClockWriter{channels: 1, cancel: cancel}
		e := clock.parse([]byte(line))
		waveformWantCode(t, e, "waveform_unsupported")
		if ctx.Err() == nil {
			t.Fatal("clock failure did not cancel")
		}
	}
}

func TestWaveformActiveDecoderCancellationAndRealDurationLimit(t *testing.T) {
	// Small compressed source, large actual sample stream. Probe completes before
	// the cancellation clock starts, so this exercises the running PCM process.
	file := filepath.Join(t.TempDir(), "long-silent.flac")
	waveformFFmpeg(t, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo:d=1800", "-c:a", "flac", "-threads", "1", file)
	d, e := probeWaveform(context.Background(), file, nil)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	var process *exec.Cmd
	got, e := executeWaveformPCM(ctx, d, func(ctx context.Context) *exec.Cmd {
		process = waveformPCMCommand(ctx, file, *d.selected)
		// Pace this real decoder at input sample rate; a fast workstation cannot
		// finish 30 minutes of audio before the two-second cancellation fires.
		for i, arg := range process.Args {
			if arg == "-i" {
				args := append([]string{}, process.Args[:i]...)
				args = append(args, "-re")
				process.Args = append(args, process.Args[i:]...)
				break
			}
		}
		return process
	})
	if e != context.DeadlineExceeded || got != nil || time.Since(start) > 5*time.Second {
		t.Fatal("running process was not stopped promptly", e, time.Since(start))
	}
	if d.samples == 0 {
		t.Fatal("fixture did not reach active PCM decode before cancellation")
	}
	if process.ProcessState == nil || process.ProcessState.Success() {
		t.Fatal("canceled process was not reaped as unsuccessful")
	}
	tooLong := filepath.Join(t.TempDir(), "too-long.flac")
	waveformFFmpeg(t, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=1800.1", "-c:a", "flac", "-threads", "1", tooLong)
	_, e = decodeWaveform(context.Background(), tooLong, nil)
	waveformWantCode(t, e, "waveform_limit")
}

func TestWaveformResampled44100AndRealTimestampGap(t *testing.T) {
	file := filepath.Join(t.TempDir(), "44100.wav")
	waveformFFmpeg(t, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=0.7", "-c:a", "pcm_s16le", file)
	d, e := decodeWaveform(context.Background(), file, nil)
	if e != nil || d.samples != 33600 {
		t.Fatal("44.1kHz resample mismatch", d, e)
	}
	gap := filepath.Join(t.TempDir(), "real-gap.mka")
	// Matroska preserves packet timestamps when samples are removed without
	// resetting PTS. MOV/PCM muxing can flatten those gaps into contiguous audio.
	waveformFFmpeg(t, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=0.3", "-af", "aselect=not(between(t\\,0.1\\,0.2))", "-c:a", "pcm_s16le", gap)
	_, e = decodeWaveform(context.Background(), gap, nil)
	waveformWantCode(t, e, "waveform_unsupported")
}
