package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"orafo/internal/domain"
)

type boundedOutput struct {
	bytes.Buffer
	limit int
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, fmt.Errorf("bounded subprocess output exceeded")
	}
	return b.Buffer.Write(p)
}
func probeCommand(ctx context.Context, bin string, args ...string) ([]byte, error) {
	var b boundedOutput
	b.limit = 256 << 10
	c := exec.CommandContext(ctx, bin, args...)
	c.Stdout = &b
	c.Stderr = io.Discard
	if e := c.Run(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}

type probeMemo struct {
	streams []domain.RenderStream
	image   *domain.RenderImage
	at      time.Time
}
type PlanCompiler struct {
	mu         sync.Mutex
	memo       map[string]probeMemo
	probeSlots chan struct{}
	profile    domain.RenderExecutionProfile
	profileV4  domain.RenderExecutionProfile
	profileV5  domain.RenderExecutionProfileV5
}

func NewPlanCompiler() *PlanCompiler {
	return &PlanCompiler{memo: map[string]probeMemo{}, probeSlots: make(chan struct{}, 2)}
}
func (c *PlanCompiler) Profile(ctx context.Context) (domain.RenderExecutionProfile, error) {
	c.mu.Lock()
	p := c.profile
	c.mu.Unlock()
	if p.Digest != "" {
		return p, nil
	}
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	a, e := probeCommand(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-version")
	if e != nil {
		return p, domain.E("render_plan_unavailable", "FFmpeg 执行器不可用")
	}
	b, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-version")
	if e != nil {
		return p, domain.E("render_plan_unavailable", "媒体探测器不可用")
	}
	p = domain.RenderExecutionProfile{ID: "ffmpeg-timeline-v2", RendererVersion: domain.RenderEngineVersion, ProbeSchemaVersion: 1, FFmpegBuildDigest: domain.RenderDigest(string(a)), FFprobeBuildDigest: domain.RenderDigest(string(b)), CaptionEngineVersion: "orafo-caption-style-v1"}
	p.Digest = domain.RenderProfileDigest(p)
	c.mu.Lock()
	c.profile = p
	c.mu.Unlock()
	return p, nil
}
func parseRenderRatio(s string) (domain.RenderRational, error) {
	s = strings.ReplaceAll(s, ":", "/")
	r, ok := new(big.Rat).SetString(s)
	if !ok || !r.Num().IsInt64() || !r.Denom().IsInt64() {
		return domain.RenderRational{}, fmt.Errorf("invalid rational")
	}
	v := domain.RenderRational{Numerator: r.Num().Int64(), Denominator: r.Denom().Int64()}
	if !domain.RenderSafeInteger(float64(v.Numerator)) || !domain.RenderSafeInteger(float64(v.Denominator)) || v.Denominator <= 0 {
		return v, fmt.Errorf("unsafe rational")
	}
	return v, nil
}
func ratValue(v domain.RenderRational) *big.Rat {
	return new(big.Rat).SetFrac(big.NewInt(v.Numerator), big.NewInt(v.Denominator))
}
func (c *PlanCompiler) ProbeSource(ctx context.Context, key, path, mime string) ([]domain.RenderStream, *domain.RenderImage, error) {
	key += ":" + mime
	c.mu.Lock()
	cached, ok := c.memo[key]
	c.mu.Unlock()
	if ok && time.Since(cached.at) < 15*time.Minute {
		return append([]domain.RenderStream{}, cached.streams...), cached.image, nil
	}
	select {
	case c.probeSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	defer func() { <-c.probeSlots }()
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-show_streams", "-show_format", "-of", "json", path)
	if e != nil {
		return nil, nil, domain.E("render_plan_unavailable", "实际原件媒体探测失败或超时")
	}
	var d struct {
		Streams []struct {
			Index      int    `json:"index"`
			CodecType  string `json:"codec_type"`
			CodecName  string `json:"codec_name"`
			TimeBase   string `json:"time_base"`
			StartPTS   int64  `json:"start_pts"`
			DurationTS int64  `json:"duration_ts"`
			Duration   string `json:"duration"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
			Layout     string `json:"channel_layout"`
			Width      int    `json:"width"`
			Height     int    `json:"height"`
			FrameRate  string `json:"avg_frame_rate"`
			SideData   []struct {
				Type     string  `json:"side_data_type"`
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
			Tags        map[string]string `json:"tags"`
			Disposition struct {
				Attached int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if e = json.Unmarshal(raw, &d); e != nil {
		return nil, nil, domain.E("render_plan_unavailable", "媒体探测结果无法完整读取")
	}
	out := []domain.RenderStream{}
	var img *domain.RenderImage
	image := strings.HasPrefix(mime, "image/")
	if image && mime != "image/png" && mime != "image/jpeg" {
		return nil, nil, domain.E("render_plan_unsupported", "此版本计划仅支持静态 PNG/JPEG 图片；未忽略动画或图形构成")
	}
	for _, s := range d.Streams {
		if s.CodecType != "audio" && s.CodecType != "video" {
			continue
		}
		if s.Disposition.Attached != 0 && !image {
			continue
		}
		for _, side := range s.SideData {
			if side.Type == "Display Matrix" || side.Rotation != 0 {
				return nil, nil, domain.E("render_plan_unsupported", "原件带有方向变换，本版不静默猜测画面变换")
			}
		}
		if rotation := s.Tags["rotate"]; rotation != "" && rotation != "0" {
			return nil, nil, domain.E("render_plan_unsupported", "原件方向变换暂不支持")
		}
		tb, er := parseRenderRatio(s.TimeBase)
		if er != nil || tb.Numerator <= 0 || s.Index < 0 || s.StartPTS != 0 {
			return nil, nil, domain.E("render_plan_unsupported", "媒体流时间基准或非零起始时间当前不能精确预览")
		}
		v := domain.RenderStream{Index: s.Index, Type: s.CodecType, Codec: s.CodecName, Timebase: tb, StartPTS: s.StartPTS, DurationPTS: s.DurationTS, Width: s.Width, Height: s.Height}
		if s.CodecType == "video" && (s.Width < 1 || s.Height < 1 || s.Width > 16384 || s.Height > 16384) {
			return nil, nil, domain.E("render_plan_unsupported", "原件画面尺寸超出本版可核验范围")
		}
		if image {
			if s.CodecType != "video" || (mime == "image/png" && s.CodecName != "png") || (mime == "image/jpeg" && s.CodecName != "mjpeg") {
				return nil, nil, domain.E("render_plan_unsupported", "图片包含动画或不匹配的实际编码")
			}
			img = &domain.RenderImage{Format: strings.TrimPrefix(mime, "image/"), Static: true, Width: s.Width, Height: s.Height, Orientation: 1}
		}
		if !image && v.DurationPTS <= 0 {
			duration := s.Duration
			if duration == "" || duration == "N/A" {
				duration = d.Format.Duration
			}
			dr, er := parseRenderRatio(duration)
			if er != nil {
				return nil, nil, domain.E("render_plan_unsupported", "媒体流缺少可核验的时长")
			}
			r := new(big.Rat).Quo(ratValue(dr), ratValue(tb))
			n := new(big.Int).Quo(r.Num(), r.Denom())
			if !n.IsInt64() {
				return nil, nil, domain.E("render_plan_unsupported", "媒体时长溢出")
			}
			v.DurationPTS = n.Int64()
		}
		if s.CodecType == "audio" {
			v.SampleRate, _ = strconv.Atoi(s.SampleRate)
			v.Channels = s.Channels
			v.ChannelLayout = s.Layout
			if v.ChannelLayout == "" {
				if v.Channels == 1 {
					v.ChannelLayout = "mono"
				} else if v.Channels == 2 {
					v.ChannelLayout = "stereo"
				}
			}
			if v.SampleRate <= 0 || v.SampleRate > 192000 || (v.Channels != 1 && v.Channels != 2) || (v.ChannelLayout != "mono" && v.ChannelLayout != "stereo") {
				return nil, nil, domain.E("render_plan_unsupported", "当前计划仅支持明确的单声道或双声道媒体流")
			}
		}
		if s.CodecType == "video" {
			if fr, er := parseRenderRatio(s.FrameRate); er == nil && fr.Numerator > 0 {
				v.FrameRate = &fr
			}
		}
		if !image && v.DurationPTS <= 0 {
			return nil, nil, domain.E("render_plan_unsupported", "媒体流时长无效")
		}
		if !domain.RenderSafeInteger(float64(v.DurationPTS)) {
			return nil, nil, domain.E("render_plan_unsupported", "媒体时长不能精确表示")
		}
		out = append(out, v)
		if len(out) > 64 {
			return nil, nil, domain.E("render_plan_limit", "原件超过 64 条媒体流预算，未返回部分流")
		}
	}
	if len(out) == 0 {
		return nil, nil, domain.E("render_plan_unsupported", "原件没有受支持的可解码媒体流")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	c.mu.Lock()
	if len(c.memo) >= 256 {
		var oldest string
		var at time.Time
		for k, v := range c.memo {
			if oldest == "" || v.at.Before(at) {
				oldest = k
				at = v.at
			}
		}
		delete(c.memo, oldest)
	}
	c.memo[key] = probeMemo{out, img, time.Now()}
	c.mu.Unlock()
	return append([]domain.RenderStream{}, out...), img, nil
}
