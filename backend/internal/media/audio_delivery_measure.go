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
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

type AudioDeliveryLoudnessV1 struct {
	Version          string   `json:"version"`
	State            string   `json:"state"`
	IntegratedLUFS   *float64 `json:"integratedLufs"`
	LoudnessRangeLU  *float64 `json:"loudnessRangeLu"`
	SamplePeakDBFS   *float64 `json:"samplePeakDbfs"`
	TruePeakDBTP     *float64 `json:"truePeakDbtp"`
	IntegratedStatus string   `json:"integratedStatus"`
	RangeStatus      string   `json:"rangeStatus"`
	PeakStatus       string   `json:"peakStatus"`
}
type AudioDeliveryReportV1 struct {
	Kind                string                    `json:"kind"`
	SchemaVersion       int                       `json:"schemaVersion"`
	PlanDigest          string                    `json:"planDigest"`
	SnapshotDigest      string                    `json:"snapshotDigest"`
	Profile             domain.AudioRenderProfile `json:"profile"`
	Output              PlanOutputProof           `json:"output"`
	SampleRate          int                       `json:"sampleRate"`
	Channels            int                       `json:"channels"`
	ChannelLayout       string                    `json:"channelLayout"`
	BitsPerSample       int                       `json:"bitsPerSample"`
	IntendedSamples     int64                     `json:"intendedSamples"`
	DecodedSamples      int64                     `json:"decodedSamples"`
	EncoderDelaySamples int64                     `json:"encoderDelaySamples"`
	PaddingSamples      int64                     `json:"paddingSamples"`
	DurationTick        int64                     `json:"durationTick"`
	Timebase            int64                     `json:"timebase"`
	SourceStreams       []domain.Row              `json:"sourceStreams"`
	Loudness            AudioDeliveryLoudnessV1   `json:"loudness"`
}

type audioPCMStatsV1 struct {
	carry     []byte
	values    int64
	peak      float64
	nonzero   bool
	maxValues int64
}

func (s *audioPCMStatsV1) Write(p []byte) (int, error) {
	n := len(p)
	p = append(s.carry, p...)
	end := len(p) / 8 * 8
	for i := 0; i < end; i += 8 {
		v := math.Float64frombits(binary.LittleEndian.Uint64(p[i : i+8]))
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1 {
			return 0, fmt.Errorf("invalid PCM amplitude")
		}
		s.values++
		if s.values > s.maxValues {
			return 0, fmt.Errorf("decoded audio exceeds fixed sample budget")
		}
		s.peak = math.Max(s.peak, math.Abs(v))
		s.nonzero = s.nonzero || v != 0
	}
	s.carry = append([]byte{}, p[end:]...)
	return n, nil
}
func finiteAudioNumberV1(s string) (float64, error) {
	v, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid finite loudness value")
	}
	return v, nil
}

var audioMeterSummaryV1 = regexp.MustCompile(`(?s)^\s*Integrated loudness:\s*I:\s*([+-]?[0-9]+(?:\.[0-9]+)?) LUFS\s*Threshold:\s*([+-]?[0-9]+(?:\.[0-9]+)?) LUFS\s*Loudness range:\s*LRA:\s*([+-]?[0-9]+(?:\.[0-9]+)?) LU\s*Threshold:\s*([+-]?[0-9]+(?:\.[0-9]+)?) LUFS\s*LRA low:\s*([+-]?[0-9]+(?:\.[0-9]+)?) LUFS\s*LRA high:\s*([+-]?[0-9]+(?:\.[0-9]+)?) LUFS\s*True peak:\s*Peak:\s*([+-]?[0-9]+(?:\.[0-9]+)?|-inf) dBFS\s*$`)
var audioMeterFooterV1 = regexp.MustCompile(`^\[out#0/null @ (?:0x[0-9a-f]+|[0-9a-f]{16})\] video:0KiB audio:[0-9]+KiB subtitle:0KiB other streams:0KiB global headers:0KiB muxing overhead: unknown$`)
var audioMeterProgressV1 = regexp.MustCompile(`^size=N/A time=(?:[0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{2}|N/A) bitrate=N/A speed=\s*(?:[0-9]+(?:\.[0-9]+)?(?:e[+-][0-9]+)?x|N/A)(?: elapsed=[0-9]+:[0-9]{2}:[0-9]{2}\.[0-9]{2})?$`)

// parseAudioMeterV1 accepts exactly one complete pinned-format summary. Meter
// floors, silence and insufficient programme length are represented by nulls.
func parseAudioMeterV1(log string, stats audioPCMStatsV1, samples int64) (AudioDeliveryLoudnessV1, error) {
	r := AudioDeliveryLoudnessV1{Version: "orafo-ebur128-measure-v1", State: "measured", IntegratedStatus: "measured", RangeStatus: "measured", PeakStatus: "measured"}
	if len(log) > 256<<10 || strings.Count(log, "Summary:") != 1 {
		return r, fmt.Errorf("missing or ambiguous loudness summary")
	}
	tail := strings.SplitN(log, "Summary:", 2)[1]
	// This pinned FFmpeg build prints its null-output totals after the meter.
	// Linux builds print 0x addresses; Windows builds print sixteen hex digits.
	// FFmpeg 8.1 additionally prints the elapsed diagnostic on its progress line.
	// Permit only these exact diagnostic forms; arbitrary trailing text and
	// another partial summary remain failures.
	lines := strings.Split(strings.TrimSpace(tail), "\n")
	if len(lines) > 0 && audioMeterProgressV1.MatchString(strings.TrimSpace(lines[len(lines)-1])) {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > 0 && audioMeterFooterV1.MatchString(strings.TrimSpace(lines[len(lines)-1])) {
		lines = lines[:len(lines)-1]
	}
	tail = strings.Join(lines, "\n")
	parts := audioMeterSummaryV1.FindStringSubmatch(tail)
	if len(parts) != 8 {
		return r, fmt.Errorf("incomplete loudness summary")
	}
	nums := make([]float64, 6)
	for i := range nums {
		v, e := finiteAudioNumberV1(parts[i+1])
		if e != nil || v < -200 || v > 200 {
			return r, fmt.Errorf("invalid loudness measurement")
		}
		nums[i] = v
	}
	if nums[2] < 0 || nums[2] > 200 {
		return r, fmt.Errorf("invalid loudness range")
	}
	if !stats.nonzero {
		if parts[7] != "-inf" {
			return r, fmt.Errorf("silent PCM has contradictory true peak")
		}
		r.State = "silent"
		r.IntegratedStatus = "silent"
		r.RangeStatus = "silent"
		r.PeakStatus = "silent"
		return r, nil
	}
	tp, e := finiteAudioNumberV1(parts[7])
	if e != nil || tp < -200 || tp > 20 || stats.peak <= 0 {
		return r, fmt.Errorf("invalid true peak")
	}
	sp := 20 * math.Log10(stats.peak)
	if tp+0.15 < sp {
		return r, fmt.Errorf("true peak below measured sample peak")
	}
	r.SamplePeakDBFS = &sp
	r.TruePeakDBTP = &tp
	if samples < 19200 {
		r.State = "too-short"
		r.IntegratedStatus = "too-short"
	} else if nums[0] <= -69.95 {
		r.State = "below-gate"
		r.IntegratedStatus = "below-gate"
	} else {
		v := nums[0]
		r.IntegratedLUFS = &v
	}
	if samples < 144000 {
		r.RangeStatus = "too-short"
	} else if r.IntegratedLUFS == nil {
		r.RangeStatus = "below-gate"
	} else {
		v := nums[2]
		r.LoudnessRangeLU = &v
	}
	return r, nil
}

// MeasureAudioDeliveryOutputV1 validates the final encoded file. It does not
// infer measurements from a source waveform, preview proxy, or plan amplitude.
func MeasureAudioDeliveryOutputV1(ctx context.Context, p domain.AudioRenderPlanV1, file string) (AudioDeliveryReportV1, error) {
	var r AudioDeliveryReportV1
	if e := domain.ValidateAudioRenderPlanV1(p); e != nil {
		return r, e
	}
	current, e := AudioDeliveryProfileV1(ctx)
	if e != nil {
		return r, e
	}
	if current.Digest != p.ExecutionProfile.Digest {
		return r, domain.E("audio_render_unavailable", "固定音频测量环境已变化")
	}
	sum, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return r, e
	}
	if size <= 0 || size > AudioDeliveryMaxOutputBytesV1 {
		return r, domain.E("audio_render_limit", "音频成品超出 1 GiB 文件限额")
	}
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-show_streams", "-show_format", "-of", "json", file)
	if e != nil {
		return r, e
	}
	var d struct {
		Streams []struct {
			Type     string `json:"codec_type"`
			Codec    string `json:"codec_name"`
			Rate     string `json:"sample_rate"`
			Channels int    `json:"channels"`
			Layout   string `json:"channel_layout"`
			Bits     int    `json:"bits_per_sample"`
			RawBits  string `json:"bits_per_raw_sample"`
			Duration int64  `json:"duration_ts"`
			Timebase string `json:"time_base"`
			Start    int64  `json:"start_pts"`
		} `json:"streams"`
		Format struct {
			Name string `json:"format_name"`
		} `json:"format"`
	}
	if json.Unmarshal(raw, &d) != nil || len(d.Streams) != 1 || d.Format.Name != "wav" {
		return r, fmt.Errorf("output is not a single-stream WAV")
	}
	st := d.Streams[0]
	if st.Type != "audio" || st.Codec != "pcm_s24le" || st.Rate != "48000" || st.Channels != 2 || (st.Layout != "" && st.Layout != "stereo") || st.Bits != 24 || (st.RawBits != "" && st.RawBits != "24") || st.Timebase != "1/48000" || st.Start != 0 || st.Duration != p.Output.AudioSampleCount {
		return r, fmt.Errorf("output audio metadata differs from fixed PCM contract")
	}
	stats := audioPCMStatsV1{maxValues: p.Output.AudioSampleCount * 2}
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-nostdin", "-v", "error", "-i", file, "-map", "0:a:0", "-vn", "-c:a", "pcm_f64le", "-f", "f64le", "-")
	stderr := &boundedOutput{limit: 256 << 10}
	cmd.Stdout = &stats
	cmd.Stderr = stderr
	if e = cmd.Run(); e != nil {
		return r, fmt.Errorf("PCM validation failed: %w: %s", e, stderr.String())
	}
	if len(stats.carry) != 0 || stats.values != p.Output.AudioSampleCount*2 {
		return r, fmt.Errorf("PCM sample count differs from fixed plan")
	}
	meter := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-nostdin", "-hide_banner", "-nostats", "-loglevel", "info", "-i", file, "-map", "0:a:0", "-af", "ebur128=peak=true:framelog=verbose", "-f", "null", "-")
	meter.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	log := &boundedOutput{limit: 256 << 10}
	meter.Stderr = log
	if e = meter.Run(); e != nil {
		return r, fmt.Errorf("loudness measurement failed: %w: %s", e, log.String())
	}
	loudness, e := parseAudioMeterV1(log.String(), stats, p.Output.AudioSampleCount)
	if e != nil {
		return r, e
	}
	finalSum, finalSize, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return r, e
	}
	if sum != finalSum || size != finalSize {
		return r, domain.E("source_changed", "音频文件在验证期间发生变化")
	}
	r = AudioDeliveryReportV1{Kind: "audio-delivery-report", SchemaVersion: 1, PlanDigest: p.PlanDigest, SnapshotDigest: p.Scope.SnapshotDigest, Profile: p.ExecutionProfile, Output: PlanOutputProof{SHA256: sum, Size: size, Codec: "pcm_s24le", Container: "wav"}, SampleRate: 48000, Channels: 2, ChannelLayout: "stereo", BitsPerSample: 24, IntendedSamples: p.Output.AudioSampleCount, DecodedSamples: stats.values / 2, DurationTick: p.Output.ProgramDurationTick, Timebase: 1000, SourceStreams: []domain.Row{}, Loudness: loudness}
	for _, a := range p.Audio.Contributors {
		r.SourceStreams = append(r.SourceStreams, domain.Row{"usageId": a.UsageID, "assetId": a.SourceAssetID, "streamIndex": a.StreamIndex, "muted": a.Muted, "gainLinear": a.GainLinear})
	}
	return r, nil
}
