package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"orafo/internal/domain"
)

// Excludes playlists, concat, devices and network manifests. These demuxers read
// one immutable original; no external media requests are needed for a waveform.
const waveformFormats = "wav,mp3,flac,ogg,mov,matroska,webm,aiff,avi,aac,ac3,eac3,mpc,mpc8,wv,png_pipe,jpeg_pipe"

type waveformProbeStream struct {
	Index    int    `json:"index"`
	Type     string `json:"codec_type"`
	Channels int    `json:"channels"`
	Layout   string `json:"channel_layout"`
	Rate     string `json:"sample_rate"`
	StartPTS int64  `json:"start_pts"`
	Start    string `json:"start_time"`
	Duration string `json:"duration"`
}

func probeWaveform(ctx context.Context, file string, selected *int) (*waveformData, error) {
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", waveformFormats, "-show_entries", "stream=index,codec_type,channels,channel_layout,sample_rate,start_pts,start_time,duration:format=start_time", "-of", "json", file)
	if e != nil {
		if ctx.Err() != nil {
			return nil, domain.E("waveform_unavailable", "波形媒体探测已取消或超时")
		}
		return nil, domain.E("waveform_decode_failed", "素材无法作为支持的音视频原件读取")
	}
	var info struct {
		Streams []waveformProbeStream `json:"streams"`
		Format  struct {
			Start string `json:"start_time"`
		} `json:"format"`
	}
	if json.Unmarshal(raw, &info) != nil || len(info.Streams) > 64 {
		return nil, domain.E("waveform_unsupported", "媒体音轨信息无效或过多")
	}
	sort.Slice(info.Streams, func(i, j int) bool { return info.Streams[i].Index < info.Streams[j].Index })
	d := &waveformData{streams: []domain.WaveformAudioStream{}, silent: true}
	var chosen *waveformProbeStream
	for i := range info.Streams {
		v := &info.Streams[i]
		if v.Type != "audio" {
			continue
		}
		rate, err := strconv.Atoi(v.Rate)
		if err != nil || rate < 1 || rate > 384000 || v.Index < 0 || v.Index > 63 || v.Channels < 1 || v.Channels > 64 {
			return nil, domain.E("waveform_unsupported", "媒体音轨信息不完整")
		}
		d.streams = append(d.streams, domain.WaveformAudioStream{StreamIndex: v.Index, Channels: v.Channels, SampleRate: rate})
		if (selected == nil && chosen == nil) || (selected != nil && *selected == v.Index) {
			chosen = v
		}
	}
	if chosen == nil {
		if selected != nil {
			return nil, domain.E("invalid_waveform_request", "指定音轨不存在或不是音频")
		}
		return d, nil
	}
	if chosen.Channels > 2 || (chosen.Layout != "" && chosen.Layout != "unknown" && chosen.Layout != "mono" && chosen.Layout != "stereo") {
		return nil, domain.E("waveform_unsupported", "波形暂支持单声道或左右立体声，不会自动混合声道")
	}
	// Like the existing renderer's ordinary -i input, FFmpeg subtracts the
	// container start time. MP3/Xing priming can make both stream and container
	// metadata start nonzero while decoded effective sample zero is correct.
	// Preserve true inter-stream offsets; do not reset audio PTS in our filter.
	if chosen.Start != "" && chosen.Start != "N/A" {
		start, err := strconv.ParseFloat(chosen.Start, 64)
		origin := 0.0
		if info.Format.Start != "" && info.Format.Start != "N/A" {
			var originError error
			origin, originError = strconv.ParseFloat(info.Format.Start, 64)
			if originError != nil || math.IsNaN(origin) || math.IsInf(origin, 0) {
				return nil, domain.E("waveform_unsupported", "容器起始时间无法核验")
			}
		}
		if err != nil || math.IsNaN(start) || math.IsInf(start, 0) || start != origin {
			return nil, domain.E("waveform_unsupported", "音轨起始时间无法准确对齐")
		}
	}
	if chosen.Duration != "" && chosen.Duration != "N/A" {
		duration, err := strconv.ParseFloat(chosen.Duration, 64)
		if err != nil || math.IsInf(duration, 0) || math.IsNaN(duration) || duration < 0 {
			return nil, domain.E("waveform_unsupported", "音轨时长无效")
		}
		if duration > 1800 {
			return nil, domain.E("waveform_limit", "波形支持最长 30 分钟音轨")
		}
	}
	index := chosen.Index
	d.selected = &index
	d.channels = chosen.Channels
	return d, nil
}

type waveformPCMWriter struct {
	d       *waveformData
	partial []byte
	limit   int64
	cancel  context.CancelFunc
	err     error
}

func (w *waveformPCMWriter) fail(code, message string) error {
	w.err = domain.E(code, message)
	w.cancel()
	return w.err
}
func (w *waveformPCMWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	n := len(p)
	frameBytes := w.d.channels * 4
	if len(w.partial) > 0 {
		need := frameBytes - len(w.partial)
		if need > len(p) {
			w.partial = append(w.partial, p...)
			return n, nil
		}
		w.partial = append(w.partial, p[:need]...)
		if e := w.frame(w.partial); e != nil {
			return 0, e
		}
		w.partial = w.partial[:0]
		p = p[need:]
	}
	for len(p) >= frameBytes {
		if e := w.frame(p[:frameBytes]); e != nil {
			return 0, e
		}
		p = p[frameBytes:]
	}
	if len(p) > 0 {
		w.partial = append(w.partial, p...)
	}
	return n, nil
}
func (w *waveformPCMWriter) frame(p []byte) error {
	if w.d.samples >= w.limit {
		return w.fail("waveform_limit", "实际解码音轨超过 30 分钟上限")
	}
	newBin := w.d.samples%domain.WaveformBaseSamples == 0
	if newBin {
		w.d.peaks = append(w.d.peaks, make([]float32, w.d.channels*2)...)
	}
	at := (len(w.d.peaks) - w.d.channels*2)
	for ch := 0; ch < w.d.channels; ch++ {
		v := math.Float32frombits(binary.LittleEndian.Uint32(p[ch*4 : ch*4+4]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return w.fail("waveform_decode_failed", "解码音频包含非有限采样")
		}
		if v != 0 {
			w.d.silent = false
		}
		if newBin {
			w.d.peaks[at+ch*2] = v
			w.d.peaks[at+ch*2+1] = v
		} else {
			w.d.peaks[at+ch*2] = min(w.d.peaks[at+ch*2], v)
			w.d.peaks[at+ch*2+1] = max(w.d.peaks[at+ch*2+1], v)
		}
	}
	w.d.samples++
	return nil
}

var waveformFrameLine = regexp.MustCompile(` n:(\d+) pts:(-?\d+) pts_time:[^ ]+ fmt:flt channels:(\d+) chlayout:[^ ]+ rate:(\d+) nb_samples:(\d+)`)

type waveformClockWriter struct {
	line     []byte
	bytes    int64
	samples  int64
	frames   int64
	channels int
	cancel   context.CancelFunc
	err      error
}

func (w *waveformClockWriter) fail(code, message string) error {
	w.err = domain.E(code, message)
	w.cancel()
	return w.err
}
func (w *waveformClockWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	n := len(p)
	w.bytes += int64(n)
	if w.bytes > 64<<20 {
		return 0, w.fail("waveform_limit", "音频时间戳记录超出读取预算")
	}
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			end = len(p)
		}
		w.line = append(w.line, p[:end]...)
		if len(w.line) > 8192 {
			return 0, w.fail("waveform_limit", "音频探测记录过长")
		}
		if end == len(p) {
			break
		}
		if e := w.parse(w.line); e != nil {
			return 0, e
		}
		w.line = w.line[:0]
		p = p[end+1:]
	}
	return n, nil
}
func (w *waveformClockWriter) parse(line []byte) error {
	if !bytes.Contains(line, []byte("Parsed_ashowinfo_")) || !bytes.Contains(line, []byte(" n:")) {
		return nil
	}
	m := waveformFrameLine.FindSubmatch(line)
	if m == nil {
		return w.fail("waveform_unsupported", "解码时间戳无法核验")
	}
	values := make([]int64, 5)
	for i := range values {
		v, e := strconv.ParseInt(string(m[i+1]), 10, 64)
		if e != nil {
			return w.fail("waveform_unsupported", "解码时间戳无效")
		}
		values[i] = v
	}
	if values[0] != w.frames || values[1] != w.samples || values[2] != int64(w.channels) || values[3] != domain.WaveformSampleRate || values[4] < 1 {
		return w.fail("waveform_unsupported", "音轨存在时间跳跃或起点偏移，不能绘制连续波形")
	}
	if values[4] > domain.WaveformMaxSamples-w.samples {
		return w.fail("waveform_limit", "实际解码音轨超过 30 分钟上限")
	}
	w.frames++
	w.samples += values[4]
	return nil
}
func decodeWaveform(ctx context.Context, file string, selected *int) (*waveformData, error) {
	d, e := probeWaveform(ctx, file, selected)
	if e != nil || d.selected == nil {
		return d, e
	}
	return decodeWaveformPCM(ctx, file, d)
}

func decodeWaveformPCM(ctx context.Context, file string, d *waveformData) (*waveformData, error) {
	return executeWaveformPCM(ctx, d, func(ctx context.Context) *exec.Cmd { return waveformPCMCommand(ctx, file, *d.selected) })
}

func waveformPCMCommand(ctx context.Context, file string, stream int) *exec.Cmd {
	return exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-hide_banner", "-nostdin", "-v", "info", "-xerror", "-err_detect", "explode", "-protocol_whitelist", "file,pipe", "-format_whitelist", waveformFormats, "-threads", "1", "-i", file, "-map", "0:"+strconv.Itoa(stream), "-vn", "-sn", "-dn", "-filter_threads", "1", "-af", "aresample=48000:async=0,aformat=sample_fmts=flt,ashowinfo", "-threads", "1", "-f", "f32le", "pipe:1")
}

// Separate process construction from bounded execution so cancellation can be
// verified with a deliberately paced real decoder, independent of host speed.
// Production callers always use the fixed waveformPCMCommand above.
func executeWaveformPCM(ctx context.Context, d *waveformData, command func(context.Context) *exec.Cmd) (*waveformData, error) {
	decodeCtx, done := context.WithCancel(ctx)
	defer done()
	pcm := &waveformPCMWriter{d: d, limit: domain.WaveformMaxSamples, cancel: done}
	clock := &waveformClockWriter{channels: d.channels, cancel: done}
	cmd := command(decodeCtx)
	cmd.Stdout = pcm
	cmd.Stderr = clock
	cmd.WaitDelay = 2 * time.Second
	e := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if pcm.err != nil {
		return nil, pcm.err
	}
	if clock.err != nil {
		return nil, clock.err
	}
	if len(strings.TrimSpace(string(clock.line))) > 0 {
		if err := clock.parse(clock.line); err != nil {
			return nil, err
		}
	}
	if e != nil {
		return nil, domain.E("waveform_decode_failed", "音轨解码失败，未生成波形")
	}
	if len(pcm.partial) != 0 || d.samples < 1 || clock.frames < 1 || d.samples != clock.samples {
		return nil, domain.E("waveform_decode_failed", "音轨采样或时间戳不完整，未生成波形")
	}
	return d, nil
}
