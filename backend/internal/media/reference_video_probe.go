package media

import (
	"encoding/json"
	"math/big"
	"orafo/internal/domain"
	"strconv"
	"strings"
)

const referenceFormats = "mov,matroska,webm"

func referenceProbeArgs(file string) []string {
	return []string{"-v", "error", "-max_alloc", "134217728", "-threads", "1", "-protocol_whitelist", "file,pipe", "-format_whitelist", referenceFormats, "-i", file}
}
func (r *referenceRunner) metadata(file string) (ReferenceVideoFactsV1, error) {
	var out ReferenceVideoFactsV1
	args := referenceProbeArgs(file)
	args = append(args, "-show_streams", "-show_format", "-of", "json")
	b := &boundedOutput{limit: 256 << 10}
	if e := r.run(r.ffprobe, args, b); e != nil {
		return out, e
	}
	var doc struct {
		Streams []struct {
			Index      int               `json:"index"`
			Kind       string            `json:"codec_type"`
			Width      int               `json:"width"`
			Height     int               `json:"height"`
			TimeBase   string            `json:"time_base"`
			SAR        string            `json:"sample_aspect_ratio"`
			FieldOrder string            `json:"field_order"`
			StartPTS   *int64            `json:"start_pts"`
			DurationTS *int64            `json:"duration_ts"`
			Tags       map[string]string `json:"tags"`
			SideData   []struct {
				Kind     string `json:"side_data_type"`
				Rotation int    `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
	}
	if json.Unmarshal(b.Bytes(), &doc) != nil || len(doc.Streams) < 1 || len(doc.Streams) > 3 {
		return out, referenceError("invalid_media", "视频流资料无效")
	}
	videos := 0
	for _, s := range doc.Streams {
		switch s.Kind {
		case "audio":
			out.AudioStreams++
		case "video":
			videos++
			out.Width = s.Width
			out.Height = s.Height
			out.VideoStreamIndex = s.Index
			if s.Width < 16 || s.Height < 16 || s.Width > 1920 || s.Height > 1920 || int64(s.Width)*int64(s.Height) > 2073600 {
				return out, referenceError("unsupported", "视频原生尺寸超出本地分析范围")
			}
			if s.SAR != "1:1" && s.SAR != "1/1" {
				return out, referenceError("unsupported", "当前仅支持方形像素视频")
			}
			if s.FieldOrder != "progressive" && s.FieldOrder != "unknown" && s.FieldOrder != "" {
				return out, referenceError("unsupported", "当前不支持交错视频")
			}
			if s.Tags["rotate"] != "" && s.Tags["rotate"] != "0" {
				return out, referenceError("unsupported", "当前不支持旋转视频")
			}
			for _, d := range s.SideData {
				if d.Kind == "Display Matrix" || d.Rotation != 0 {
					return out, referenceError("unsupported", "当前不支持显示矩阵或旋转视频")
				}
			}
			tb, e := parseRenderRatio(s.TimeBase)
			if e != nil || tb.Numerator < 1 || tb.Denominator < 1 || tb.Numerator > 1000000000 || tb.Denominator > 1000000000 {
				return out, referenceError("unsupported", "缺少精确视频时间基准")
			}
			out.TimeBase = tb
			if s.StartPTS == nil {
				return out, referenceError("unsupported", "缺少明确起始PTS")
			}
			out.OriginPTS = *s.StartPTS
			if s.DurationTS != nil && (!referenceDurationOK(*s.DurationTS, tb)) {
				return out, referenceError("budget_exceeded", "原视频时长超过120秒")
			}
		default:
			return out, referenceError("unsupported", "当前不支持视频与音轨之外的媒体流")
		}
	}
	if videos != 1 || out.AudioStreams > 2 {
		return out, referenceError("unsupported", "需要一条视频与零至两条音轨")
	}
	return out, nil
}
func referenceDurationOK(ticks int64, tb domain.RenderRational) bool {
	if ticks <= 0 {
		return false
	}
	a := new(big.Int).Mul(big.NewInt(ticks), big.NewInt(tb.Numerator))
	b := new(big.Int).Mul(big.NewInt(120), big.NewInt(tb.Denominator))
	return a.Cmp(b) <= 0
}
func referenceInt(m map[string]string, key string) (int64, error) {
	s, ok := m[key]
	if !ok {
		return 0, referenceError("unsupported", "逐帧记录缺少真实PTS、时长或画面参数")
	}
	v, e := strconv.ParseInt(s, 10, 64)
	if e != nil || v < -9007199254740991 || v > 9007199254740991 {
		return 0, referenceError("unsupported", "逐帧整数值无效")
	}
	return v, nil
}
func (r *referenceRunner) probeFrames(file string, out *ReferenceVideoFactsV1) error {
	args := referenceProbeArgs(file)
	args = append(args, "-show_frames", "-select_streams", "v:0", "-show_entries", "frame=pts,best_effort_timestamp,duration,width,height,interlaced_frame,repeat_pict:frame_side_data=rotation", "-of", "compact=p=0:nk=0")
	lines := &referenceLines{each: func(line string) error {
		if strings.TrimSpace(line) == "" {
			return nil
		}
		m := map[string]string{}
		for _, f := range strings.Split(line, "|") {
			if f == "" {
				continue
			}
			kv := strings.SplitN(f, "=", 2)
			if len(kv) != 2 {
				return referenceError("unsupported", "无法映射逐帧记录")
			}
			if _, ok := m[kv[0]]; ok {
				return referenceError("unsupported", "逐帧记录字段重复")
			}
			m[kv[0]] = kv[1]
		}
		pts, e := referenceInt(m, "pts")
		if e != nil {
			return e
		}
		best, e := referenceInt(m, "best_effort_timestamp")
		if e != nil || pts != best {
			return referenceError("unsupported", "解码PTS与原PTS不同")
		}
		duration, e := referenceInt(m, "duration")
		if e != nil || duration < 1 {
			return referenceError("unsupported", "缺少正数帧时长")
		}
		w, e := referenceInt(m, "width")
		if e != nil {
			return e
		}
		h, e := referenceInt(m, "height")
		if e != nil {
			return e
		}
		if int(w) != out.Width || int(h) != out.Height || m["interlaced_frame"] != "0" || m["repeat_pict"] != "0" || m["rotation"] != "" {
			return referenceError("unsupported", "逐帧尺寸、重复场或旋转不受支持")
		}
		i := len(out.Frames)
		if i >= r.budget.MaxFrames || int64(i+1)*int64(out.Width)*int64(out.Height)*3 > r.budget.MaxDecodedPixels {
			return referenceError("budget_exceeded", "完整三遍解码超过固定帧数或总像素预算")
		}
		if (i == 0 && pts != out.OriginPTS) || (i > 0 && pts <= out.Frames[i-1].PTS) || pts+duration > 9007199254740991 {
			return referenceError("unsupported", "PTS不是严格递增或起始映射不明确")
		}
		if !referenceDurationOK(pts+duration-out.OriginPTS, out.TimeBase) {
			return referenceError("budget_exceeded", "原视频实际帧范围超过120秒")
		}
		out.Frames = append(out.Frames, ReferenceVideoFrameV1{Index: i, PTS: pts, PacketDurationTick: duration})
		return nil
	}}
	if e := r.run(r.ffprobe, args, lines); e != nil {
		return e
	}
	if e := lines.finish(); e != nil {
		return e
	}
	n := len(out.Frames)
	if n == 0 {
		return referenceError("invalid_media", "没有可解码视频帧")
	}
	for i := range out.Frames {
		if i+1 < n {
			out.Frames[i].DisplayDurationTick = out.Frames[i+1].PTS - out.Frames[i].PTS
		} else {
			out.Frames[i].DisplayDurationTick = out.Frames[i].PacketDurationTick
		}
	}
	last := out.Frames[n-1]
	out.EndPTS = last.PTS + last.DisplayDurationTick
	return nil
}
func referenceDecodeArgs(file string) []string {
	return []string{"-nostdin", "-v", "error", "-xerror", "-err_detect", "explode", "-max_alloc", "134217728", "-copyts", "-threads", "1", "-filter_threads", "1", "-filter_complex_threads", "1", "-noautorotate", "-protocol_whitelist", "file,pipe", "-format_whitelist", referenceFormats, "-i", file, "-map", "0:v:0", "-an", "-sn", "-dn", "-c:v", "rawvideo", "-threads", "1", "-pix_fmt", "rgb24", "-enc_time_base", "demux", "-fps_mode", "passthrough"}
}
func (r *referenceRunner) frameHashes(file string, out *ReferenceVideoFactsV1) error {
	args := append(referenceDecodeArgs(file), "-f", "framehash", "-hash", "sha256", "pipe:1")
	i := 0
	tbSeen := false
	lines := &referenceLines{each: func(line string) error {
		if strings.HasPrefix(line, "#tb 0: ") {
			tb, e := parseRenderRatio(strings.TrimPrefix(line, "#tb 0: "))
			if e != nil || tb != out.TimeBase {
				return referenceError("unsupported", "RGB解码时间基准发生变化")
			}
			tbSeen = true
			return nil
		}
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			return nil
		}
		p := strings.Split(line, ",")
		if len(p) != 6 || !tbSeen || i >= len(out.Frames) {
			return referenceError("invalid_media", "RGB帧manifest与原帧数量不一致")
		}
		for j := range p {
			p[j] = strings.TrimSpace(p[j])
		}
		pts, e := strconv.ParseInt(p[2], 10, 64)
		size, es := strconv.ParseInt(p[4], 10, 64)
		if p[0] != "0" || e != nil || es != nil || pts != out.Frames[i].PTS || size != int64(out.Width)*int64(out.Height)*3 || len(p[5]) != 64 {
			return referenceError("invalid_media", "RGB解码PTS或帧大小不一致")
		}
		out.Frames[i].RGBSHA256 = p[5]
		i++
		return nil
	}}
	if e := r.run(r.ffmpeg, args, lines); e != nil {
		return e
	}
	if e := lines.finish(); e != nil {
		return e
	}
	if i != len(out.Frames) {
		return referenceError("invalid_media", "RGB帧manifest不完整")
	}
	return nil
}
