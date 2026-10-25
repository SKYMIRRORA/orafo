package media

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func ugcLipsyncRun(ctx context.Context, p ugcLipsyncProfile, dir, binary string, args []string) ([]byte, error) {
	cmd, e := ugcLipsyncCommand(ctx, p.Limiter, binary, args)
	if e != nil {
		return nil, e
	}
	cmd.Dir = dir
	cmd.Env = append(referenceEnvironment(dir), "HF_HUB_OFFLINE=1", "TRANSFORMERS_OFFLINE=1", "HF_HUB_DISABLE_TELEMETRY=1", "TOKENIZERS_PARALLELISM=false", "MKL_NUM_THREADS=2", "PYTHONDONTWRITEBYTECODE=1")
	out := &boundedOutput{limit: 256 << 10}
	errout := &boundedOutput{limit: 32 << 10}
	cmd.Stdout = out
	cmd.Stderr = errout
	if e = cmd.Run(); e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, domain.E("media_processing_failed", "口型模型未完成处理：需要全程单人正面人脸、完整引擎和足够资源")
	}
	return out.Bytes(), nil
}
func ugcLipsyncAudioInput(format, file string) ([]string, error) {
	if format != "wav" && format != "mp3" && format != "mov" && format != "aac" && format != "ogg" {
		return nil, domain.E("unsupported_format", "声音原件容器不在口型工具允许范围")
	}
	args := []string{"-protocol_whitelist", "file,pipe", "-format_whitelist", format, "-f", format}
	if format == "mov" {
		args = append(args, "-enable_drefs", "0", "-use_absolute_path", "0")
	}
	return append(args, "-i", file), nil
}

func ugcLipsyncAudioProbe(ctx context.Context, p ugcLipsyncProfile, dir, file, mime string) (UgcLipsyncAudioFacts, error) {
	facts, _, e := ugcLipsyncAudioInspect(ctx, p, dir, file, mime)
	return facts, e
}

func ugcLipsyncAudioInspect(ctx context.Context, p ugcLipsyncProfile, dir, file, mime string) (UgcLipsyncAudioFacts, string, error) {
	var result UgcLipsyncAudioFacts
	if mime != "audio/wav" && mime != "audio/x-wav" && mime != "audio/mpeg" && mime != "audio/mp4" && mime != "audio/aac" && mime != "audio/ogg" {
		return result, "", domain.E("unsupported_format", "声音原件类型不在口型工具允许范围")
	}
	// Existing imports can label M4A or ADTS AAC as audio/mpeg. Probe only a
	// closed demuxer set, then force the actual inspected container on decode.
	// ffprobe accepts MOV's disabled dref options even for another demuxer.
	args := []string{"-v", "error", "-max_alloc", "134217728", "-threads", "1", "-protocol_whitelist", "file,pipe", "-format_whitelist", "wav,mp3,mov,aac,ogg", "-enable_drefs", "0", "-use_absolute_path", "0", "-i", file, "-show_streams", "-show_format", "-of", "json"}
	raw, e := ugcLipsyncRun(ctx, p, dir, p.FFprobe, args)
	if e != nil {
		return result, "", e
	}
	var doc struct {
		Streams []struct {
			Type     string `json:"codec_type"`
			Rate     string `json:"sample_rate"`
			Channels int    `json:"channels"`
			Duration string `json:"duration"`
			Start    string `json:"start_time"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			Name     string `json:"format_name"`
		} `json:"format"`
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Streams) != 1 || doc.Streams[0].Type != "audio" {
		return result, "", domain.E("unsupported_format", "声音原件必须只包含一条音轨")
	}
	format := strings.Split(doc.Format.Name, ",")[0]
	if _, e := ugcLipsyncAudioInput(format, file); e != nil {
		return result, "", e
	}
	st := doc.Streams[0]
	dur, e := strconv.ParseFloat(st.Duration, 64)
	if e != nil {
		dur, e = strconv.ParseFloat(doc.Format.Duration, 64)
	}
	rate, er := strconv.Atoi(st.Rate)
	if e != nil || er != nil || math.IsNaN(dur) || math.IsInf(dur, 0) || dur < .1 || dur > 10 || rate < 8000 || rate > 192000 || st.Channels < 1 || st.Channels > 2 {
		return result, "", domain.E("unsupported_format", "声音限0.1至10秒、单声道或双声道、8至192kHz")
	}
	if st.Start != "" && st.Start != "N/A" {
		start, e := strconv.ParseFloat(st.Start, 64)
		if e != nil || math.Abs(start) > .1 {
			return result, "", domain.E("unsupported_format", "声音时间戳需从0开始")
		}
	}
	return UgcLipsyncAudioFacts{DurationMS: int64(math.Round(dur * 1000)), SampleRate: rate, Channels: st.Channels}, format, nil
}
func ugcLipsyncTarget(op UgcLipsyncOperation) error {
	f := op.VideoFacts
	if f.Width*f.Height > 921600 || f.FPSDenominator != 1 || f.FPSNumerator < 1 || f.FPSNumerator > 30 || f.Frames < 2 || f.Frames > 300 || f.DurationMS < 100 || f.DurationMS > 10000 {
		return domain.E("file_too_large", "本地口型同步限10秒、720p像素数、1至30整数帧率与至多300帧")
	}
	if math.Abs(float64(f.DurationMS-op.AudioFacts.DurationMS)) > 100 {
		return domain.E("invalid_argument", "声音与视频时长需在100毫秒内一致，请先明确编辑材料")
	}
	return nil
}
func ugcLipsyncRender(ctx context.Context, p ugcLipsyncProfile, op UgcLipsyncOperation, dir, video, audio string) (string, VideoEnhancementFacts, error) {
	target := op.VideoFacts
	target.AudioStreams = 1
	if e := ugcLipsyncTarget(op); e != nil {
		return "", target, e
	}
	wav := filepath.Join(dir, "inference.wav")
	ai := filepath.Join(dir, "musetalk.mp4")
	aac := filepath.Join(dir, "sound.m4a")
	output := filepath.Join(dir, "output.mp4")
	duration := fmt.Sprintf("%.3f", float64(op.VideoFacts.DurationMS)/1000)
	_, audioFormat, e := ugcLipsyncAudioInspect(ctx, p, dir, audio, op.Audio.MIMEType)
	if e != nil {
		return "", target, e
	}
	audioInput, e := ugcLipsyncAudioInput(audioFormat, audio)
	if e != nil {
		return "", target, e
	}
	audioArgs := append([]string{"-v", "error", "-nostdin", "-threads", "1"}, audioInput...)
	wavArgs := append(append([]string{}, audioArgs...), "-map", "0:a:0", "-ac", "1", "-ar", "16000", "-af", "apad", "-t", duration, "-c:a", "pcm_s16le", wav)
	if _, e := ugcLipsyncRun(ctx, p, dir, p.FFmpeg, wavArgs); e != nil {
		return "", target, e
	}
	report, e := ugcLipsyncRun(ctx, p, dir, p.Python, []string{p.Script, "--models", p.Models, "--video", video, "--audio", wav, "--output", ai})
	if e != nil {
		return "", target, e
	}
	lines := strings.Split(strings.TrimSpace(string(report)), "\n")
	var neural struct {
		Engine      string  `json:"engine"`
		Frames      int     `json:"frames"`
		Width       int     `json:"width"`
		Height      int     `json:"height"`
		FPS         float64 `json:"fps"`
		AudioDriven bool    `json:"audioDriven"`
	}
	if len(lines) == 0 || json.Unmarshal([]byte(lines[len(lines)-1]), &neural) != nil || neural.Engine != p.Engine || !neural.AudioDriven || neural.Frames != target.Frames || neural.Width != target.Width || neural.Height != target.Height || math.Abs(neural.FPS-float64(target.FPSNumerator)/float64(target.FPSDenominator)) > .001 {
		return "", target, domain.E("media_processing_failed", "口型模型没有返回与固定目标一致的逐帧神经推理回执")
	}
	// The source sound is encoded once explicitly, then copied into the final
	// MP4. The stream hash proves that the mux did not substitute the old audio.
	aacArgs := append(append([]string{}, audioArgs...), "-map", "0:a:0", "-af", "apad", "-t", duration, "-c:a", "aac", "-ar", "48000", "-ac", "2", "-b:a", "128k", aac)
	if _, e := ugcLipsyncRun(ctx, p, dir, p.FFmpeg, aacArgs); e != nil {
		return "", target, e
	}
	if _, e := ugcLipsyncRun(ctx, p, dir, p.FFmpeg, []string{"-v", "error", "-nostdin", "-threads", "1", "-protocol_whitelist", "file,pipe", "-i", ai, "-i", aac, "-map", "0:v:0", "-map", "1:a:0", "-map_metadata", "-1", "-vf", "setsar=1", "-c:v", "libx264", "-threads", "1", "-preset", "medium", "-crf", "18", "-pix_fmt", "yuv420p", "-c:a", "copy", "-frames:v", strconv.Itoa(target.Frames), "-movflags", "+faststart", output}); e != nil {
		return "", target, e
	}
	actual, e := videoEnhancementProbe(ctx, p.videoEnhancementProfile, dir, output)
	if e != nil {
		return "", target, e
	}
	if actual != target {
		return "", actual, domain.E("media_processing_failed", "口型结果的画面帧数、尺寸、帧率、时长或声音数量与固定目标不同")
	}
	before, e := videoEnhancementAudioHash(ctx, p.videoEnhancementProfile, dir, aac)
	if e != nil {
		return "", actual, e
	}
	after, e := videoEnhancementAudioHash(ctx, p.videoEnhancementProfile, dir, output)
	if e != nil || before != after {
		return "", actual, domain.E("media_processing_failed", "输出没有保留本次明确选择的声音")
	}
	st, e := os.Stat(output)
	if e != nil || st.Size() < 1 || st.Size() > 100<<20 {
		return "", actual, domain.E("file_too_large", "口型输出超出100MiB上限")
	}
	if _, e = ugcLipsyncRun(ctx, p, dir, p.FFmpeg, []string{"-v", "error", "-xerror", "-nostdin", "-threads", "1", "-protocol_whitelist", "file,pipe", "-i", output, "-map", "0:v:0", "-map", "0:a:0", "-f", "null", "-"}); e != nil {
		return "", actual, e
	}
	return output, actual, nil
}
