package media

import (
	"context"
	"math/big"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

var audioDetachProbeSlots = make(chan struct{}, 2)

// ProbeClipAudioDetach uses the same supported stream semantics and selection
// order as fixed V2/V3 plans. It neither decodes waveform samples nor changes
// assets, clips, renderer versions, or profiles.
func (s *PlanService) ProbeClipAudioDetach(ctx context.Context, p data.Principal, asset, clip domain.Row) (domain.RenderStream, error) {
	var zero domain.RenderStream
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	select {
	case audioDetachProbeSlots <- struct{}{}:
		defer func() { <-audioDetachProbeSlots }()
	default:
		return zero, domain.E("audio_detach_busy", "正在检查原音，请稍后重试")
	}
	want := domain.RenderSource{AssetID: domain.String(asset, "id"), ProjectID: domain.String(asset, "project_id"), SHA256: domain.String(asset, "sha256"), Size: int64(domain.Number(asset, "size"))}
	if want.Size <= 0 || want.Size > PlanLimits.MaxSourceBytes {
		return zero, domain.E("audio_detach_limit", "原件大小超过当前可检查范围")
	}
	file, e := s.Resolver(p)(ctx, want)
	if e != nil {
		return zero, e
	}
	checkFile := func() error {
		hash, size, e := objectstore.HashFileContext(ctx, file)
		if e != nil {
			return domain.E("source_unavailable", "原件暂时无法读取或检查已取消")
		}
		if hash != want.SHA256 || size != want.Size {
			return domain.E("source_changed", "原件字节与固定来源不一致")
		}
		return nil
	}
	if e = checkFile(); e != nil {
		return zero, e
	}
	streams, image, e := s.Compiler.ProbeSource(ctx, p.WorkspaceID+":"+p.UserID+":"+want.AssetID+":"+want.SHA256, file, domain.String(asset, "mime_type"))
	if e != nil {
		return zero, e
	}
	var video, audio *domain.RenderStream
	for i := range streams {
		v := &streams[i]
		if v.Type == "video" && video == nil {
			video = v
		}
		if v.Type == "audio" && audio == nil {
			audio = v
		}
	}
	if video == nil || image != nil {
		return zero, domain.E("audio_detach_unsupported", "实际原件不是可分离原音的视频")
	}
	if audio == nil {
		return zero, domain.E("audio_detach_no_audio", "这个视频原件没有音轨")
	}
	rate, e := parseRenderRatio(rateText(clip["playback_rate"]))
	if e != nil || rate.Numerator <= 0 {
		return zero, domain.E("audio_detach_unsupported", "播放速率无法精确核验")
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
		return zero, domain.E("audio_detach_unsupported", "片段的源区间或时间基准无效")
	}
	end := new(big.Rat).Quo(new(big.Rat).Add(new(big.Rat).SetInt64(sourceIn), new(big.Rat).Mul(new(big.Rat).SetInt64(duration), ratValue(rate))), big.NewRat(1000, 1))
	for _, stream := range []*domain.RenderStream{video, audio} {
		limit := new(big.Rat).Mul(new(big.Rat).SetInt64(stream.DurationPTS), ratValue(stream.Timebase))
		if end.Cmp(limit) > 0 {
			return zero, domain.E("source_range_exceeded", "片段源区间超出实际视频或音轨范围")
		}
	}
	if e = checkFile(); e != nil {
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

func rateText(v any) string {
	r := domain.DecodeRow(v)
	n, d := domain.Number(r, "numerator"), domain.Number(r, "denominator")
	if !domain.RenderSafeInteger(n) || !domain.RenderSafeInteger(d) || n <= 0 || d <= 0 {
		return ""
	}
	return new(big.Rat).SetFrac(big.NewInt(int64(n)), big.NewInt(int64(d))).RatString()
}
