package media

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"orafo/internal/domain"
)

func videoEnhancementRun(ctx context.Context, p videoEnhancementProfile, dir, binary string, args []string) ([]byte, error) {
	c, e := videoEnhancementCommand(ctx, p.Limiter, binary, args)
	if e != nil {
		return nil, e
	}
	c.Dir = dir
	c.Env = referenceEnvironment(dir)
	c.Env = append(c.Env, "LP_NUM_THREADS=2")
	out := &boundedOutput{limit: 256 << 10}
	errout := &boundedOutput{limit: 32 << 10}
	c.Stdout = out
	c.Stderr = errout
	if e = c.Run(); e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, domain.E("media_probe_failed", "视频处理未完成，请查看原任务；原片未被替换")
	}
	return out.Bytes(), nil
}

func videoEnhancementProbe(ctx context.Context, p videoEnhancementProfile, dir, file string) (VideoEnhancementFacts, error) {
	var out VideoEnhancementFacts
	a := []string{"-v", "error", "-max_alloc", "134217728", "-threads", "1", "-protocol_whitelist", "file,pipe", "-format_whitelist", referenceFormats, "-i", file, "-count_frames", "-show_streams", "-show_format", "-of", "json"}
	b, e := videoEnhancementRun(ctx, p, dir, p.FFprobe, a)
	if e != nil {
		return out, e
	}
	var doc struct {
		Streams []struct {
			Kind     string            `json:"codec_type"`
			Codec    string            `json:"codec_name"`
			Width    int               `json:"width"`
			Height   int               `json:"height"`
			Frames   string            `json:"nb_read_frames"`
			FPS      string            `json:"avg_frame_rate"`
			Rate     string            `json:"r_frame_rate"`
			Duration string            `json:"duration"`
			Start    string            `json:"start_time"`
			SAR      string            `json:"sample_aspect_ratio"`
			Field    string            `json:"field_order"`
			Color    string            `json:"color_transfer"`
			PixFmt   string            `json:"pix_fmt"`
			Tags     map[string]string `json:"tags"`
			SideData []struct {
				Rotation int `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
	}
	if json.Unmarshal(b, &doc) != nil || len(doc.Streams) < 1 || len(doc.Streams) > 2 {
		return out, domain.E("unsupported_format", "视频需要一条画面和至多一条音轨")
	}
	videos := 0
	for _, st := range doc.Streams {
		if st.Kind == "audio" {
			out.AudioStreams++
			if st.Codec != "aac" && st.Codec != "mp3" {
				return out, domain.E("unsupported_format", "当前仅支持原样保留AAC或MP3音轨")
			}
			continue
		}
		if st.Kind != "video" {
			return out, domain.E("unsupported_format", "视频包含未支持的附加流")
		}
		videos++
		if st.Width < 16 || st.Height < 16 || st.Width%2 != 0 || st.Height%2 != 0 || st.Width > 3840 || st.Height > 3840 || int64(st.Width)*int64(st.Height) > 8294400 {
			return out, domain.E("file_too_large", "视频尺寸需为偶数且不超过4K画面像素数")
		}
		if st.SAR != "1:1" || (st.Field != "" && st.Field != "unknown" && st.Field != "progressive") || (st.Tags["rotate"] != "" && st.Tags["rotate"] != "0") {
			return out, domain.E("unsupported_format", "当前需要方形像素、无旋转的逐行视频")
		}
		for _, side := range st.SideData {
			if side.Rotation != 0 {
				return out, domain.E("unsupported_format", "请先显式处理视频旋转方向")
			}
		}
		if st.Color == "smpte2084" || st.Color == "arib-std-b67" || strings.Contains(st.PixFmt, "10") || strings.Contains(st.PixFmt, "12") {
			return out, domain.E("unsupported_format", "当前AI视频处理只支持8位SDR，不会静默转成HDR或改色")
		}
		n, d, e := videoEnhancementFPS(st.FPS)
		if e != nil || st.FPS != st.Rate {
			return out, domain.E("unsupported_format", "当前仅支持明确恒定帧率的视频")
		}
		frames, e := strconv.Atoi(st.Frames)
		dur, er := strconv.ParseFloat(st.Duration, 64)
		start, se := strconv.ParseFloat(st.Start, 64)
		if e != nil || er != nil || se != nil || frames < 2 || frames > 1800 || math.IsNaN(dur) || math.IsInf(dur, 0) || dur <= 0 || dur > 30 || math.Abs(start) > 0.001 || float64(n)/float64(d) > 60 || math.Abs(float64(frames)*float64(d)/float64(n)-dur) > 0.05 {
			return out, domain.E("unsupported_format", "仅支持起点为0、30秒内、2至1800帧的恒定帧率原片")
		}
		out.Width = st.Width
		out.Height = st.Height
		out.Frames = frames
		out.FPSNumerator = n
		out.FPSDenominator = d
		out.DurationMS = int64(math.Round(dur * 1000))
	}
	if videos != 1 || out.AudioStreams > 1 {
		return out, domain.E("unsupported_format", "视频流数量无效")
	}
	return out, nil
}

func videoEnhancementFPS(s string) (int, int, error) {
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid fps")
	}
	n, e := strconv.Atoi(parts[0])
	d, er := strconv.Atoi(parts[1])
	if e != nil || er != nil || n < 1 || d < 1 || n > 1000000 || d > 1000000 {
		return 0, 0, fmt.Errorf("invalid fps")
	}
	return n, d, nil
}

func videoEnhancementTarget(op VideoEnhancementOperation) (VideoEnhancementFacts, error) {
	f := op.SourceFacts
	if int64(f.Width)*int64(f.Height) > 2073600 {
		return f, domain.E("file_too_large", "当前处理输入不超过1080p画面像素数")
	}
	if op.Kind == VideoSmoothing {
		if float64(op.TargetFPS) <= float64(f.FPSNumerator)/float64(f.FPSDenominator) {
			return f, domain.E("invalid_argument", "目标帧率必须高于原片帧率")
		}
		f.Frames = int(math.Round(float64(f.DurationMS) * float64(op.TargetFPS) / 1000))
		f.FPSNumerator = op.TargetFPS
		f.FPSDenominator = 1
	} else {
		f.Width *= op.Scale
		f.Height *= op.Scale
	}
	if f.Width > 3840 || f.Height > 3840 || int64(f.Width)*int64(f.Height) > 8294400 || f.Frames > 1800 || int64(f.Width)*int64(f.Height)*int64(f.Frames) > 2_000_000_000 {
		return f, domain.E("file_too_large", "输出超过4K、1800帧或本次总像素处理上限")
	}
	return f, nil
}

func videoEnhancementFrames(dir string, want VideoEnhancementFacts) (int, error) {
	entries, e := os.ReadDir(dir)
	if e != nil {
		return 0, e
	}
	if len(entries) != want.Frames {
		return 0, domain.E("media_probe_failed", "AI引擎未交付完整帧序列")
	}
	first := 0
	if len(entries) > 0 && entries[0].Name() == "00000001.png" {
		first = 1
	}
	for i, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || entry.Name() != fmt.Sprintf("%08d.png", i+first) {
			return 0, domain.E("media_probe_failed", "AI帧序列不连续或包含意外文件")
		}
		f, e := os.Open(filepath.Join(dir, entry.Name()))
		if e != nil {
			return 0, e
		}
		info, e := f.Stat()
		if e != nil || info.Size() > 100<<20 {
			f.Close()
			return 0, domain.E("file_too_large", "AI帧大小超出限制")
		}
		cfg, e := png.DecodeConfig(f)
		f.Close()
		if e != nil || cfg.Width != want.Width || cfg.Height != want.Height {
			return 0, domain.E("media_probe_failed", "AI帧实际尺寸与批准目标不符")
		}
	}
	return first, nil
}

func videoEnhancementEngineArgs(p videoEnhancementProfile, op VideoEnhancementOperation, in, out string, target VideoEnhancementFacts) []string {
	if op.Kind == VideoSmoothing {
		return []string{"-i", in, "-o", out, "-m", p.Models, "-n", strconv.Itoa(target.Frames), "-f", "%08d.png", "-j", "1:1:1"}
	}
	return []string{"-i", in, "-o", out, "-m", p.Models, "-n", p.Model, "-s", strconv.Itoa(op.Scale), "-f", "png", "-t", "128", "-j", "1:1:1"}
}

func videoEnhancementAudioHash(ctx context.Context, p videoEnhancementProfile, dir, file string) (string, error) {
	b, e := videoEnhancementRun(ctx, p, dir, p.FFmpeg, []string{"-v", "error", "-nostdin", "-protocol_whitelist", "file,pipe", "-i", file, "-map", "0:a:0", "-c", "copy", "-f", "hash", "-hash", "sha256", "-"})
	if e != nil {
		return "", e
	}
	s := strings.TrimSpace(string(b))
	if !strings.HasPrefix(s, "SHA256=") || len(s) != 71 {
		return "", domain.E("media_probe_failed", "音轨原件校验未完成")
	}
	return s, nil
}

func videoEnhancementRender(ctx context.Context, p videoEnhancementProfile, op VideoEnhancementOperation, dir, input string) (string, VideoEnhancementFacts, error) {
	target, e := videoEnhancementTarget(op)
	if e != nil {
		return "", target, e
	}
	in, out := filepath.Join(dir, "input-frames"), filepath.Join(dir, "ai-frames")
	for _, d := range []string{in, out} {
		if e = os.Mkdir(d, 0700); e != nil {
			return "", target, e
		}
	}
	_, e = videoEnhancementRun(ctx, p, dir, p.FFmpeg, []string{"-v", "error", "-nostdin", "-max_alloc", "134217728", "-threads", "1", "-protocol_whitelist", "file,pipe", "-noautorotate", "-i", input, "-map", "0:v:0", "-fps_mode", "passthrough", "-start_number", "0", "-frames:v", strconv.Itoa(op.SourceFacts.Frames), filepath.Join(in, "%08d.png")})
	if e != nil {
		return "", target, e
	}
	if _, e = videoEnhancementFrames(in, op.SourceFacts); e != nil {
		return "", target, e
	}
	if _, e = videoEnhancementRun(ctx, p, dir, p.Binary, videoEnhancementEngineArgs(p, op, in, out, target)); e != nil {
		return "", target, e
	}
	first, e := videoEnhancementFrames(out, target)
	if e != nil {
		return "", target, e
	}
	file := filepath.Join(dir, "output.mp4")
	fps := fmt.Sprintf("%d/%d", target.FPSNumerator, target.FPSDenominator)
	a := []string{"-v", "error", "-nostdin", "-threads", "1", "-protocol_whitelist", "file,pipe", "-framerate", fps, "-start_number", strconv.Itoa(first), "-i", filepath.Join(out, "%08d.png"), "-i", input, "-map", "0:v:0", "-map", "1:a:0?", "-map_metadata", "-1", "-vf", "setsar=1", "-c:v", "libx264", "-threads", "1", "-preset", "medium", "-crf", "18", "-pix_fmt", "yuv420p", "-c:a", "copy", "-frames:v", strconv.Itoa(target.Frames), "-movflags", "+faststart", file}
	if _, e = videoEnhancementRun(ctx, p, dir, p.FFmpeg, a); e != nil {
		return "", target, e
	}
	actual, e := videoEnhancementProbe(ctx, p, dir, file)
	if e != nil {
		return "", target, e
	}
	if actual.Width != target.Width || actual.Height != target.Height || actual.Frames != target.Frames || actual.FPSNumerator*target.FPSDenominator != target.FPSNumerator*actual.FPSDenominator || actual.AudioStreams != target.AudioStreams || math.Abs(float64(actual.DurationMS-op.SourceFacts.DurationMS)) > math.Max(60, 2000/float64(op.SourceFacts.FPSNumerator)*float64(op.SourceFacts.FPSDenominator)) {
		return "", actual, domain.E("media_probe_failed", "实际输出尺寸、帧率、时长或音轨与固定目标不符")
	}
	if actual.AudioStreams > 0 {
		src, er := videoEnhancementAudioHash(ctx, p, dir, input)
		if er != nil {
			return "", actual, er
		}
		dst, er := videoEnhancementAudioHash(ctx, p, dir, file)
		if er != nil {
			return "", actual, er
		}
		if src != dst {
			return "", actual, domain.E("media_probe_failed", "输出音轨与原片编码字节不一致")
		}
	}
	if _, e = videoEnhancementRun(ctx, p, dir, p.FFmpeg, []string{"-v", "error", "-xerror", "-nostdin", "-threads", "1", "-protocol_whitelist", "file,pipe", "-i", file, "-map", "0:v:0", "-f", "null", "-"}); e != nil {
		return "", actual, e
	}
	return file, actual, nil
}
