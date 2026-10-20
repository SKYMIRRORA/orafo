package media

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AudioDeliveryProfileV1 verifies the exact tool build and required capabilities.
// It does not cache across an executable replacement.
func AudioDeliveryProfileV1(ctx context.Context) (domain.AudioRenderProfile, error) {
	var p domain.AudioRenderProfile
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	ff := env("ORAFO_FFMPEG", "ffmpeg")
	fp := env("ORAFO_FFPROBE", "ffprobe")
	a, e := probeCommand(ctx, ff, "-version")
	if e != nil {
		return p, e
	}
	b, e := probeCommand(ctx, fp, "-version")
	if e != nil {
		return p, e
	}
	filters, e := probeCommand(ctx, ff, "-hide_banner", "-filters")
	if e != nil {
		return p, e
	}
	available := map[string]bool{}
	for _, line := range strings.Split(string(filters), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			available[fields[1]] = true
		}
	}
	for _, name := range []string{"atrim", "aresample", "pan", "atempo", "volume", "aeval", "amix", "alimiter", "ebur128", "astats", "anullsrc", "apad", "asetpts", "adelay"} {
		if !available[name] {
			return p, domain.E("audio_render_unavailable", "音频执行工具缺少能力："+name)
		}
	}
	encoder, e := probeCommand(ctx, ff, "-hide_banner", "-h", "encoder=pcm_s24le")
	if e != nil || !strings.Contains(string(encoder), "pcm_s24le") {
		return p, domain.E("audio_render_unavailable", "PCM24 编码器不可用")
	}
	meter, e := probeCommand(ctx, ff, "-hide_banner", "-h", "filter=ebur128")
	if e != nil || !strings.Contains(string(meter), "true") {
		return p, domain.E("audio_render_unavailable", "真实峰值测量不可用")
	}
	p = domain.AudioRenderProfile{ID: domain.AudioRenderProfileV1, RendererVersion: domain.AudioRenderEngineV1, ProbeSchemaVersion: 1, FFmpegBuildDigest: domain.RenderDigest(string(a)), FFprobeBuildDigest: domain.RenderDigest(string(b)), MeasurementVersion: "orafo-ebur128-measure-v1", EncodingPolicy: "pcm-s24le-no-dither-v1"}
	p.Digest = domain.AudioRenderProfileDigestV1(p)
	return p, nil
}

// ProbeAudioDeliverySourceV1 consumes only audio stream facts. A video display
// matrix, pixel geometry or subtitle font cannot change this audio-only proof.
func ProbeAudioDeliverySourceV1(ctx context.Context, source domain.RenderSource, file string) (domain.RenderSource, error) {
	zero := domain.RenderSource{}
	if !domain.ValidID(source.AssetID) || !domain.ValidID(source.ProjectID) || !domain.ValidSHA256(source.SHA256) || source.Size <= 0 || source.Size > 4<<30 || (!strings.HasPrefix(source.MIMEType, "audio/") && !strings.HasPrefix(source.MIMEType, "video/")) {
		return zero, domain.E("audio_render_unsupported", "音频原件身份无效")
	}
	sum, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return zero, e
	}
	if sum != source.SHA256 || size != source.Size {
		return zero, domain.E("source_changed", "原件字节与音频计划不同")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-select_streams", "a", "-show_streams", "-of", "json", file)
	if e != nil {
		return zero, e
	}
	var data struct {
		Streams []struct {
			Index      int    `json:"index"`
			Type       string `json:"codec_type"`
			Codec      string `json:"codec_name"`
			Timebase   string `json:"time_base"`
			Start      *int64 `json:"start_pts"`
			Duration   *int64 `json:"duration_ts"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
			Layout     string `json:"channel_layout"`
		} `json:"streams"`
	}
	if e = json.Unmarshal(raw, &data); e != nil || data.Streams == nil || len(data.Streams) > 64 {
		return zero, domain.E("audio_render_unsupported", "音频流事实不完整")
	}
	source.Streams = []domain.RenderStream{}
	source.Image = nil
	for _, st := range data.Streams {
		tb, e := parseRenderRatio(st.Timebase)
		rate, er := strconv.Atoi(st.SampleRate)
		start := int64(0)
		if st.Start != nil {
			start = *st.Start
		}
		if e != nil || er != nil || tb.Numerator <= 0 || st.Type != "audio" || st.Codec == "" || st.Index < 0 || st.Index > 63 || start != 0 || st.Duration == nil || *st.Duration <= 0 || !domain.RenderSafeInteger(float64(*st.Duration)) || rate < 1 || rate > 192000 || (st.Channels != 1 && st.Channels != 2) {
			return zero, domain.E("audio_render_unsupported", "音频流缺少精确零起点/时长或受支持声道")
		}
		layout := st.Layout
		if layout == "" {
			if st.Channels == 1 {
				layout = "mono"
			} else {
				layout = "stereo"
			}
		}
		if (st.Channels == 1 && layout != "mono") || (st.Channels == 2 && layout != "stereo") {
			return zero, domain.E("audio_render_unsupported", "音频声道布局不受支持")
		}
		source.Streams = append(source.Streams, domain.RenderStream{Index: st.Index, Type: "audio", Codec: st.Codec, Timebase: tb, StartPTS: start, DurationPTS: *st.Duration, SampleRate: rate, Channels: st.Channels, ChannelLayout: layout})
	}
	sort.Slice(source.Streams, func(i, j int) bool { return source.Streams[i].Index < source.Streams[j].Index })
	for i := 1; i < len(source.Streams); i++ {
		if source.Streams[i].Index == source.Streams[i-1].Index {
			return zero, fmt.Errorf("duplicate audio stream index")
		}
	}
	if len(source.Streams) == 0 && strings.HasPrefix(source.MIMEType, "audio/") {
		return zero, domain.E("audio_render_unsupported", "音频原件没有音频流")
	}
	source.ProbeDigest = domain.AudioRenderProbeDigestV1(source)
	return source, nil
}
