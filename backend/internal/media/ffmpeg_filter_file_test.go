package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the file-valued CLI option without putting a filter graph in argv.
// All inputs are local synthetic lavfi signals, not a user's production media.
func TestFFmpegFilterFileUnicodePathAndLongGraph(t *testing.T) {
	if testing.Short() {
		t.Skip("real FFmpeg file-option regression")
	}
	bin := env("ORAFO_FFMPEG", "ffmpeg")
	if _, err := exec.LookPath(bin); err != nil {
		t.Skipf("explicit FFmpeg gate: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	version, err := exec.CommandContext(ctx, bin, "-version").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(strings.SplitN(string(version), "\n", 2)[0])
	root := t.TempDir()
	if evidence := os.Getenv("ORAFO_FFMPEG_FILTER_FILE_EVIDENCE"); evidence != "" {
		if err := os.Mkdir(evidence, 0700); err != nil {
			t.Fatal("new evidence directory required:", err)
		}
		root = evidence
	}
	root = filepath.Join(root, "滤镜 兼容 path with spaces")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	filters := make([]string, 1000)
	for i := range filters {
		filters[i] = fmt.Sprintf("null@node_%04d_abcdefghijklmnopqrstuvwx", i)
	}
	graph := []byte("[0:v]" + strings.Join(filters, ",") + "[vout];\n[1:a]anull[aout]\n")
	if len(graph) <= 32767 {
		t.Fatal("fixture does not exceed the Windows command-line bound")
	}
	file := filepath.Join(root, "长 图 filter.txt")
	if err := os.WriteFile(file, graph, 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "actual video and audio.mkv")
	fileArgs, err := ffmpegFilterFileArgs(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", "color=c=red:s=16x16:r=25:d=0.08", "-f", "lavfi", "-i", "sine=frequency=317:sample_rate=48000:duration=0.08"}
	args = append(args, fileArgs...)
	args = append(args, "-filter_complex_threads", "1", "-map", "[vout]", "-map", "[aout]", "-c:v", "ffv1", "-c:a", "pcm_s16le", "-t", "0.08", "-f", "matroska", output)
	t.Logf("argv=%q graphBytes=%d graphSHA256=%x", args, len(graph), sha256.Sum256(graph))
	if out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput(); err != nil {
		t.Fatalf("file-valued filter failed: %v: %s", err, out)
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(after, graph) {
		t.Fatal("filter file bytes changed", err)
	}
	video, err := exec.CommandContext(ctx, bin, "-v", "error", "-i", output, "-map", "0:v:0", "-f", "rawvideo", "-pix_fmt", "rgb24", "-").Output()
	if err != nil || len(video) != 16*16*3*2 || video[0] < 200 || video[1] > 30 || video[2] > 30 {
		t.Fatalf("synthetic video changed: bytes=%d err=%v", len(video), err)
	}
	audio, err := exec.CommandContext(ctx, bin, "-v", "error", "-i", output, "-map", "0:a:0", "-f", "s16le", "-").Output()
	if err != nil || len(audio) != 3840*2 || bytes.Equal(audio, make([]byte, len(audio))) {
		t.Fatalf("synthetic audio changed: bytes=%d err=%v", len(audio), err)
	}
	probe, err := Probe(ctx, output)
	if err != nil || len(probe.Streams) != 2 {
		t.Fatal("output is not decodable video and audio", probe, err)
	}
	t.Logf("decodedVideoFrames=2 decodedAudioSamples=3840 duration=%s decodedStreamsSHA256=%x", probe.Format.Duration, sha256.Sum256(append(video, audio...)))
}

func TestFilterFileCapabilityCacheOncePerToolIdentity(t *testing.T) {
	var cache filterFileCapabilityCache
	var calls atomic.Int32
	probe := func(context.Context, string) (string, error) { calls.Add(1); return "-filter_complex_script", nil }
	tool := filterFileTool{"ffmpeg", 10, 20}
	var group sync.WaitGroup
	for i := 0; i < 16; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			option, err := cache.option(context.Background(), tool, probe)
			if err != nil || option != "-filter_complex_script" {
				t.Errorf("old capability changed: %s %v", option, err)
			}
		}()
	}
	group.Wait()
	if calls.Load() != 1 {
		t.Fatal("repeated capability subprocess", calls.Load())
	}
	// A configured path, replacement size or modification time is a new tool.
	for _, changed := range []filterFileTool{{"other-ffmpeg", 10, 20}, {"ffmpeg", 11, 20}, {"ffmpeg", 10, 21}} {
		option, err := cache.option(context.Background(), changed, func(context.Context, string) (string, error) { calls.Add(1); return "-/filter_complex", nil })
		if err != nil || option != "-/filter_complex" {
			t.Fatal("replacement retained stale capability", option, err)
		}
	}
	if calls.Load() != 4 {
		t.Fatal(calls.Load())
	}
}

func TestFilterFileCapabilityFailureOrCancellationNeverCachesFallback(t *testing.T) {
	var cache filterFileCapabilityCache
	tool := filterFileTool{"ffmpeg", 10, 20}
	failed := errors.New("probe failed")
	if _, err := cache.option(context.Background(), tool, func(context.Context, string) (string, error) { return "", failed }); !errors.Is(err, failed) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := cache.option(ctx, tool, func(context.Context, string) (string, error) { cancel(); return "-/filter_complex", nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	called := 0
	option, err := cache.option(context.Background(), tool, func(context.Context, string) (string, error) { called++; return "-filter_complex_script", nil })
	if err != nil || called != 1 || option != "-filter_complex_script" {
		t.Fatal("failed probe was cached", option, called, err)
	}
	if _, err := cache.option(ctx, tool, func(context.Context, string) (string, error) {
		t.Fatal("cancelled caller started a probe")
		return "", nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestFilterFileCapabilityCancelledWaiterDoesNotStopInflightProbe(t *testing.T) {
	var cache filterFileCapabilityCache
	tool := filterFileTool{"ffmpeg", 10, 20}
	started, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var calls atomic.Int32
	probe := func(ctx context.Context, _ string) (string, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return "-/filter_complex", ctx.Err()
	}
	leader := make(chan error, 1)
	go func() { _, err := cache.option(context.Background(), tool, probe); leader <- err }()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	waiter := make(chan error, 1)
	go func() { _, err := cache.option(ctx, tool, probe); waiter <- err }()
	select {
	case err := <-waiter:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Error("waiter ignored its own cancellation", err)
		}
	case <-time.After(time.Second):
		t.Error("cancelled waiter remained blocked behind another caller's probe")
	}
	select {
	case err := <-leader:
		t.Fatal("waiter cancellation stopped inflight leader", err)
	default:
	}
	close(release)
	if err := <-leader; err != nil {
		t.Fatal("inflight success changed", err)
	}
	if _, err := cache.option(context.Background(), tool, probe); err != nil || calls.Load() != 1 {
		t.Fatal("waiter started an extra probe or invalidated success", err, calls.Load())
	}
}

func TestFilterFileCapabilityDifferentToolsProbeIndependently(t *testing.T) {
	var cache filterFileCapabilityCache
	started, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	first := make(chan error, 1)
	go func() {
		_, err := cache.option(context.Background(), filterFileTool{"first", 1, 1}, func(context.Context, string) (string, error) {
			close(started)
			<-release
			return "-filter_complex_script", nil
		})
		first <- err
	}()
	<-started
	second := make(chan error, 1)
	go func() {
		_, err := cache.option(context.Background(), filterFileTool{"second", 1, 1}, func(context.Context, string) (string, error) { return "-/filter_complex", nil })
		second <- err
	}()
	select {
	case err := <-second:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Error("another tool was serialized behind an unrelated probe")
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}

type filterFileObservedContext struct {
	context.Context
	entered chan struct{}
	once    sync.Once
}

func (c *filterFileObservedContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.entered) })
	return c.Context.Done()
}

func TestFilterFileCapabilitySharesInflightFailureWithoutCachingOrRetrying(t *testing.T) {
	var cache filterFileCapabilityCache
	tool := filterFileTool{"ffmpeg", 10, 20}
	started, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	failed := errors.New("capability probe failed")
	var calls atomic.Int32
	probe := func(context.Context, string) (string, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return "", failed
	}
	leader := make(chan error, 1)
	go func() { _, err := cache.option(context.Background(), tool, probe); leader <- err }()
	<-started
	ctx := &filterFileObservedContext{Context: context.Background(), entered: make(chan struct{})}
	waiter := make(chan error, 1)
	go func() { _, err := cache.option(ctx, tool, probe); waiter <- err }()
	select {
	case <-ctx.entered:
	case <-time.After(time.Second):
		t.Fatal("waiter never entered cancellable inflight wait")
	}
	close(release)
	if err := <-leader; !errors.Is(err, failed) {
		t.Fatal(err)
	}
	if err := <-waiter; !errors.Is(err, failed) {
		t.Fatal("waiter retried or hid the failure", err)
	}
	if calls.Load() != 1 {
		t.Fatal("inflight failure caused an implicit probe retry", calls.Load())
	}
	option, err := cache.option(context.Background(), tool, func(context.Context, string) (string, error) { calls.Add(1); return "-/filter_complex", nil })
	if err != nil || option != "-/filter_complex" || calls.Load() != 2 {
		t.Fatal("failed capability was cached", option, err, calls.Load())
	}
}

// The existing long-running Linux delivery acceptance suite remains gated.
// This short library-level synthetic check exercises the file-option transport
// on the current native tool without claiming worker or listening acceptance.
func TestFFmpegFilterFileAudioDelivery1001ms(t *testing.T) {
	if testing.Short() {
		t.Skip("real synthetic audio delivery transport")
	}
	if _, err := exec.LookPath(env("ORAFO_FFMPEG", "ffmpeg")); err != nil {
		t.Skipf("explicit FFmpeg gate: %v", err)
	}
	root := t.TempDir()
	source := filepath.Join(root, "original.wav")
	audioWriteWAV24V1(t, source, 48048, 2, func(i int64, ch int) float64 { return .1 * math.Sin(2*math.Pi*float64(317+ch*211)*float64(i)/48000) })
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	plan, resolve := audioRealPlanV1(t, source, 1001, nil)
	output := filepath.Join(root, "actual.wav")
	report, err := RenderAudioDeliveryV1(context.Background(), plan, resolve, output)
	if err != nil {
		t.Fatal(err)
	}
	got, want := audioReadWAV24V1(t, output), audioReadWAV24V1(t, source)
	if len(got) != len(want) || report.DecodedSamples != 48048 || report.IntendedSamples != 48048 || report.EncoderDelaySamples != 0 || report.PaddingSamples != 0 {
		t.Fatal("sample contract changed", len(got), len(want), report)
	}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1.1/8388608 {
			t.Fatalf("PCM sample %d differs", i)
		}
	}
	after, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(original, after) {
		t.Fatal("original bytes changed", err)
	}
	t.Logf("decodedSamples=%d intendedSamples=%d encoderDelay=%d padding=%d toolProfile=%s", report.DecodedSamples, report.IntendedSamples, report.EncoderDelaySamples, report.PaddingSamples, plan.ExecutionProfile.Digest)
}
