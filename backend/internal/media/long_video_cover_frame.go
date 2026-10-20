package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image/png"
	"math/big"
	"os/exec"
	"reflect"
	"regexp"
	"strconv"
	"time"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// This local media primitive neither publishes an Asset nor approves a cover.
// Its caller must obtain current branch authority and bind the original cut.
type LongVideoCoverFrameV1 struct {
	SchemaVersion       int    `json:"schemaVersion"`
	SourceSHA256        string `json:"sourceSHA256"`
	SourceBytes         int64  `json:"sourceBytes"`
	RequestedSourceTick int64  `json:"requestedSourceTick"`
	ActualFramePTS      int64  `json:"actualFramePTS"`
	Timebase            string `json:"timebase"`
	AllowedStartTick    int64  `json:"allowedStartTick"`
	AllowedEndTick      int64  `json:"allowedEndTick"`
	Width               int    `json:"width"`
	Height              int    `json:"height"`
	SHA256              string `json:"sha256"`
	Size                int    `json:"size"`
	DecoderSHA256       string `json:"decoderSHA256"`
	DecoderLogSHA256    string `json:"decoderLogSHA256"`
	PNG                 []byte `json:"-"`
}

var longVideoFrameTimebase = regexp.MustCompile(`config in time_base: ([0-9]+/[0-9]+)`)
var longVideoFramePTS = regexp.MustCompile(`n:\s*0\s+pts:\s*(-?[0-9]+)\s+pts_time:`)
var longVideoFrameSlots = make(chan struct{}, 1)

func ExtractLongVideoCoverFrame(ctx context.Context, file string, source domain.LongVideoMethodSourceV1, tick, start, end int64) (out LongVideoCoverFrameV1, err error) {
	if tick < start || tick >= end || start < 0 || end > source.Media.DurationTick || source.Media.Timebase != 1000 || source.Media.StartTick != 0 || source.Media.EndTick != source.Media.DurationTick {
		return out, domain.E("long_video_cover_invalid", "封面选帧须处于实际采用的原片区间内")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	select {
	case longVideoFrameSlots <- struct{}{}:
		defer func() { <-longVideoFrameSlots }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	proof, e := CheckLongVideoSourceFile(ctx, source.Media, source.Proof.Size, file)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(proof, source.Proof) || int64(proof.Width)*int64(proof.Height) > 32000000 {
		return out, domain.E("long_video_source_changed", "原片实际媒体证明已变化或超出选帧像素预算")
	}
	decoder, e := exec.LookPath(env("ORAFO_FFMPEG", "ffmpeg"))
	if e != nil {
		return out, e
	}
	decoderSHA, _, e := objectstore.HashFileContext(ctx, decoder)
	if e != nil {
		return out, e
	}
	var pixels, logs boundedOutput
	pixels.limit = 32 << 20
	logs.limit = 256 << 10
	// Accurate input seeking keeps original timestamps with copyts. showinfo is
	// part of the same decode producing the PNG, not an independent guessed PTS.
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "info", "-threads", "1", "-filter_threads", "1", "-copyts", "-ss", strconv.FormatFloat(float64(tick)/1000, 'f', 3, 64), "-protocol_whitelist", "file,pipe", "-format_whitelist", "mov,matroska,webm", "-noautorotate", "-i", file, "-map", "0:v:0", "-an", "-sn", "-dn", "-vf", "showinfo", "-frames:v", "1", "-vsync", "0", "-threads:v", "1", "-c:v", "png", "-pix_fmt", "rgba", "-f", "image2pipe", "pipe:1"}
	cmd := exec.CommandContext(ctx, decoder, args...)
	cmd.Stdout = &pixels
	cmd.Stderr = &logs
	if e = cmd.Run(); e != nil {
		return out, domain.E("long_video_cover_decode_failed", "原片选帧未完成，不能记为封面文件")
	}
	tbMatch, ptsMatch := longVideoFrameTimebase.FindSubmatch(logs.Bytes()), longVideoFramePTS.FindSubmatch(logs.Bytes())
	if len(tbMatch) != 2 || len(ptsMatch) != 2 {
		return out, domain.E("long_video_cover_unverifiable", "实际解码帧时间缺失")
	}
	tb, ok := new(big.Rat).SetString(string(tbMatch[1]))
	pts, e := strconv.ParseInt(string(ptsMatch[1]), 10, 64)
	if !ok || tb.Sign() <= 0 || e != nil || pts < 0 {
		return out, domain.E("long_video_cover_unverifiable", "实际解码帧时间基无效")
	}
	actual := new(big.Rat).Mul(tb, new(big.Rat).SetInt64(pts))
	actual.Mul(actual, new(big.Rat).SetInt64(1000))
	if actual.Cmp(new(big.Rat).SetInt64(tick)) < 0 || actual.Cmp(new(big.Rat).SetInt64(end)) >= 0 {
		return out, domain.E("long_video_cover_unverifiable", "实际帧不在所选原片切口内")
	}
	config, e := png.DecodeConfig(bytes.NewReader(pixels.Bytes()))
	if e != nil || config.Width != proof.Width || config.Height != proof.Height {
		return out, domain.E("long_video_cover_unverifiable", "实际帧尺寸已变化，不能按旧尺寸分配图像内存")
	}
	img, e := png.Decode(bytes.NewReader(pixels.Bytes()))
	if e != nil || img.Bounds().Dx() != proof.Width || img.Bounds().Dy() != proof.Height {
		return out, domain.E("long_video_cover_unverifiable", "实际选帧PNG未完整解码或尺寸不同")
	}
	sourceSHA, n, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return out, e
	}
	afterDecoder, _, e := objectstore.HashFileContext(ctx, decoder)
	if e != nil {
		return out, e
	}
	if sourceSHA != source.Media.SHA256 || n != source.Proof.Size || afterDecoder != decoderSHA {
		return out, domain.E("long_video_source_changed", "原片或固定解码器在选帧过程中变化")
	}
	digest := func(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
	out = LongVideoCoverFrameV1{SchemaVersion: 1, SourceSHA256: sourceSHA, SourceBytes: n, RequestedSourceTick: tick, ActualFramePTS: pts, Timebase: string(tbMatch[1]), AllowedStartTick: start, AllowedEndTick: end, Width: proof.Width, Height: proof.Height, SHA256: digest(pixels.Bytes()), Size: pixels.Len(), DecoderSHA256: decoderSHA, DecoderLogSHA256: digest(logs.Bytes()), PNG: append([]byte(nil), pixels.Bytes()...)}
	return out, nil
}
