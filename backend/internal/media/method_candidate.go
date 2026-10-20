package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type MethodVideoFactsV1 struct {
	Width               int    `json:"width"`
	Height              int    `json:"height"`
	DurationMS          int64  `json:"durationMs"`
	DecodedFrames       int64  `json:"decodedFrames"`
	AudioStreams        int    `json:"audioStreams"`
	DecodedAudioSamples int64  `json:"decodedAudioSamples,omitempty"`
	AudioPCMSHA256      string `json:"audioPcmSha256,omitempty"`
}

// Decode only the already-authorized immutable bytes supplied by the caller.
// The demuxer/protocol allowlists exclude playlists and external references;
// the complete video and every included audio stream must decode successfully.
func CheckMethodVideoBytes(ctx context.Context, raw []byte, width, height int, durationMS int64, requestedSeconds int) (MethodVideoFactsV1, error) {
	return checkMethodVideoBytes(ctx, raw, width, height, durationMS, int64(requestedSeconds)*1000, 60000, 30000, 0, 90*time.Second, requestedSeconds >= 1 && requestedSeconds <= 15)
}

// Whole-film verification uses the original checked render duration/frames,
// never a candidate-generation duration control or a current timeline guess.
func CheckMethodRenderedVideoBytes(ctx context.Context, raw []byte, output domain.RenderOutput, durationMS int64) (MethodVideoFactsV1, error) {
	out, e := checkMethodVideoBytes(ctx, raw, output.Width, output.Height, durationMS, output.OutputDurationTick, 3600000, 90000, output.AudioSampleCount, 10*time.Minute, output.Timebase == 1000 && output.FrameRate == (domain.RenderRational{Numerator: 25, Denominator: 1}) && output.FrameCount > 0 && output.AudioSampleCount == output.OutputDurationTick*48)
	if e != nil {
		return out, e
	}
	if out.DecodedFrames != output.FrameCount || out.AudioStreams != 1 {
		return out, domain.E("method_package_invalid", "实际成片帧数或声音流与固定计划不一致")
	}
	return out, nil
}
func checkMethodVideoBytes(ctx context.Context, raw []byte, width, height int, durationMS, requestedMS, maxDuration, maxFrames, expectedAudioSamples int64, timeout time.Duration, validRequest bool) (MethodVideoFactsV1, error) {
	out := MethodVideoFactsV1{}
	invalid := func(msg string) (MethodVideoFactsV1, error) { return out, domain.E("method_candidate_invalid", msg) }
	if len(raw) == 0 || len(raw) > 256<<20 || width < 16 || height < 16 || width > 5760 || height > 5760 || durationMS < 1 || durationMS > maxDuration || !validRequest {
		return invalid("实际视频大小、时长或画面尺寸超出可核验范围")
	}
	dir, e := os.MkdirTemp("", "orafo-method-video-")
	if e != nil {
		return out, e
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "candidate.bin")
	if e = os.WriteFile(file, raw, 0600); e != nil {
		return out, e
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	formats := "mov,matroska,webm"
	args := []string{"-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", formats, "-count_frames", "-show_entries", "stream=codec_type,width,height,nb_read_frames,avg_frame_rate:format=duration", "-of", "json", file}
	b, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), args...)
	if e != nil {
		return invalid("原视频无法完整读取或解码超时")
	}
	var doc struct {
		Streams []struct {
			Kind   string `json:"codec_type"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
			Frames string `json:"nb_read_frames"`
			Rate   string `json:"avg_frame_rate"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if json.Unmarshal(b, &doc) != nil || len(doc.Streams) < 1 || len(doc.Streams) > 4 {
		return invalid("视频流资料不完整或包含未支持的附加流")
	}
	value, ok := new(big.Rat).SetString(doc.Format.Duration)
	if !ok || value.Sign() <= 0 {
		return invalid("实际视频缺少明确时长")
	}
	value.Mul(value, big.NewRat(1000, 1))
	ms := new(big.Int).Quo(value.Num(), value.Denom())
	if !ms.IsInt64() || ms.Int64() != durationMS {
		return invalid("原视频时长与登记原件不一致")
	}
	out.DurationMS = durationMS
	videos := 0
	frameMS := int64(0)
	for _, s := range doc.Streams {
		switch s.Kind {
		case "video":
			videos++
			n, e := strconv.ParseInt(s.Frames, 10, 64)
			rate, ok := new(big.Rat).SetString(s.Rate)
			if e != nil || n < 1 || n > maxFrames || !ok || rate.Sign() <= 0 || s.Width != width || s.Height != height {
				return invalid("视频实际帧或画面尺寸与候选资料不一致")
			}
			one := new(big.Rat).Quo(big.NewRat(1000, 1), rate)
			frameMS = new(big.Int).Quo(new(big.Int).Add(one.Num(), new(big.Int).Sub(one.Denom(), big.NewInt(1))), one.Denom()).Int64()
			if frameMS < 1 || frameMS > 1000 {
				return invalid("视频实际帧率不在可核验范围")
			}
			out.Width = s.Width
			out.Height = s.Height
			out.DecodedFrames = n
		case "audio":
			out.AudioStreams++
		default:
			return invalid("候选带有未支持的附加流，未忽略其内容")
		}
	}
	if videos != 1 || out.AudioStreams > 2 {
		return invalid("本次候选需要一个明确画面流")
	}
	diff := durationMS - requestedMS
	if diff < 0 {
		diff = -diff
	}
	if diff > frameMS {
		return invalid("实际视频长度与本次明确制作时长不一致")
	}
	command := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-nostdin", "-v", "error", "-xerror", "-err_detect", "explode", "-protocol_whitelist", "file,pipe", "-format_whitelist", formats, "-i", file, "-map", "0:v:0", "-map", "0:a?", "-f", "null", "-")
	command.Stdout = io.Discard
	command.Stderr = io.Discard
	if e = command.Run(); e != nil {
		return invalid("候选视频或声音无法完整解码")
	}
	if expectedAudioSamples > 0 {
		counter := &byteCounter{}
		hash := sha256.New()
		pcm := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-nostdin", "-v", "error", "-xerror", "-err_detect", "explode", "-protocol_whitelist", "file,pipe", "-format_whitelist", formats, "-i", file, "-map", "0:a:0", "-vn", "-ar", "48000", "-ac", "2", "-f", "f32le", "-")
		pcm.Stdout = io.MultiWriter(counter, hash)
		pcm.Stderr = io.Discard
		if e = pcm.Run(); e != nil || counter.n%8 != 0 || counter.n/8 < expectedAudioSamples || counter.n/8-expectedAudioSamples > 2048 {
			return invalid("实际成片声音采样数与固定计划不一致")
		}
		out.DecodedAudioSamples = counter.n / 8
		out.AudioPCMSHA256 = hex.EncodeToString(hash.Sum(nil))
	}
	if ctx.Err() != nil {
		return invalid("视频核验已取消或超时")
	}
	return out, nil
}

func MethodVideoMIME(mime string) bool {
	return mime == "video/mp4" || mime == "video/webm" || strings.EqualFold(mime, "video/quicktime")
}
