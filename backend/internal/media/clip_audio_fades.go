package media

import (
	"context"
	"fmt"
	"math/big"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"time"
)

var audioFadesProbeSlots = make(chan struct{}, 2)

// ProbeClipAudioFades checks the actual authorized immutable source and the
// renderer-selected first audio stream. Muting and zero clip gain do not
// change whether a real source supports an envelope.
func (s *PlanService) ProbeClipAudioFades(ctx context.Context, p data.Principal, asset, clip domain.Row) (domain.RenderStream, error) {
	var zero domain.RenderStream
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	select {
	case audioFadesProbeSlots <- struct{}{}:
		defer func() { <-audioFadesProbeSlots }()
	default:
		return zero, domain.E("audio_fades_busy", "正在检查原音，请稍后重试")
	}
	want := domain.RenderSource{AssetID: domain.String(asset, "id"), ProjectID: domain.String(asset, "project_id"), SHA256: domain.String(asset, "sha256"), Size: int64(domain.Number(asset, "size"))}
	if want.Size <= 0 || want.Size > PlanLimits.MaxSourceBytes {
		return zero, domain.E("audio_fades_limit", "原件大小超过当前可检查范围")
	}
	file, e := s.Resolver(p)(ctx, want)
	if e != nil {
		return zero, e
	}
	check := func() error {
		hash, size, e := objectstore.HashFileContext(ctx, file)
		if e != nil {
			return domain.E("source_unavailable", "原件无法读取或检查已取消")
		}
		if hash != want.SHA256 || size != want.Size {
			return domain.E("source_changed", "原件字节与固定来源不一致")
		}
		return nil
	}
	if e = check(); e != nil {
		return zero, e
	}
	streams, image, e := s.Compiler.ProbeSource(ctx, "audio-fades:"+p.WorkspaceID+":"+p.UserID+":"+want.AssetID+":"+want.SHA256+fmt.Sprint(":", want.Size), file, domain.String(asset, "mime_type"))
	if e != nil {
		return zero, e
	}
	if image != nil {
		return zero, domain.E("audio_fades_unsupported", "图片没有可设置淡入淡出的真实音轨")
	}
	var audio *domain.RenderStream
	for i := range streams {
		if streams[i].Type == "audio" {
			audio = &streams[i]
			break
		}
	}
	if audio == nil {
		return zero, domain.E("audio_fades_no_audio", "这个原件没有音轨")
	}
	rate, e := parseRenderRatio(rateText(clip["playback_rate"]))
	if e != nil || rate.Numerator <= 0 {
		return zero, domain.E("audio_fades_unsupported", "播放速率无法精确核验")
	}
	sourceIn, e := planInt(clip, "source_in_tick")
	if e != nil {
		return zero, e
	}
	duration, e := planInt(clip, "duration_tick")
	if e != nil {
		return zero, e
	}
	if sourceIn < 0 || duration <= 0 || domain.Number(clip, "source_timebase") != 1000 || domain.Number(clip, "timebase") != 1000 {
		return zero, domain.E("audio_fades_unsupported", "片段的源区间或时间基准无效")
	}
	end := new(big.Rat).Quo(new(big.Rat).Add(new(big.Rat).SetInt64(sourceIn), new(big.Rat).Mul(new(big.Rat).SetInt64(duration), ratValue(rate))), big.NewRat(1000, 1))
	limit := new(big.Rat).Mul(new(big.Rat).SetInt64(audio.DurationPTS), ratValue(audio.Timebase))
	if end.Cmp(limit) > 0 {
		return zero, domain.E("source_range_exceeded", "片段源区间超出实际音轨范围")
	}
	if e = check(); e != nil {
		return zero, e
	}
	if _, e = s.Resolver(p)(ctx, want); e != nil {
		return zero, e
	}
	if e = ctx.Err(); e != nil {
		return zero, e
	}
	return *audio, nil
}
