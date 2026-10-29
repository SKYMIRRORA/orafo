package data

import (
	"math"
	"math/big"
	"orafo/internal/domain"
	"strings"
)

func exactTick(r domain.Row, k string) (int64, error) {
	v, ok := r[k].(float64)
	if !ok || v < 0 || v > 9007199254740991 || math.Trunc(v) != v {
		return 0, domain.E("invalid_argument", k+" 必须为非负安全整数 tick")
	}
	return int64(v), nil
}
func rateRat(rate domain.Row) (*big.Rat, error) {
	n, d := domain.Number(rate, "numerator"), domain.Number(rate, "denominator")
	if n <= 0 || d <= 0 || n > 1000000 || d > 1000000 || math.Trunc(n) != n || math.Trunc(d) != d {
		return nil, domain.E("invalid_argument", "播放速率需要有效的正整数比")
	}
	return new(big.Rat).SetFrac64(int64(n), int64(d)), nil
}
func (x *commandTx) sourceBounds(takeID string, in, duration int64, rate domain.Row) error {
	ratio, e := rateRat(rate)
	if e != nil {
		return e
	}
	if in < 0 || duration <= 0 {
		return domain.E("source_range_exceeded", "片段使用的源范围无效")
	}
	take, e := x.load("take", takeID, false)
	if e != nil {
		return e
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	if strings.HasPrefix(domain.String(asset, "mime_type"), "image/") {
		return nil
	}
	length := int64(domain.Number(asset, "duration_ms"))
	if length <= 0 {
		return domain.E("source_duration_unknown", "素材没有经过核验的时长，不能建立时间剪辑")
	}
	out := new(big.Rat).Add(new(big.Rat).SetInt64(in), new(big.Rat).Mul(new(big.Rat).SetInt64(duration), ratio))
	if in < 0 || duration <= 0 || out.Cmp(new(big.Rat).SetInt64(length)) > 0 {
		return domain.E("source_range_exceeded", "片段使用的源范围超出真实素材时长")
	}
	return nil
}
func (x *commandTx) replaceTake() error {
	r, e := payload(x.c, "usageId", "oldTakeId", "newTakeId", "sourceMap", "mediaReview")
	if e != nil {
		return e
	}
	if e = domain.Required(r, "usageId", "oldTakeId", "newTakeId", "sourceMap"); e != nil {
		return e
	}
	clip, e := x.load("clip", domain.String(r, "usageId"), true)
	if e != nil {
		return e
	}
	if e = x.scoped(domain.String(clip, "entity_id")); e != nil {
		return e
	}
	if e = x.assertTrackUnlocked(domain.String(clip, "track_id")); e != nil {
		return e
	}
	if clip["kind"] != "media" || clip["take_id"] != r["oldTakeId"] {
		return domain.E("replacement_base_conflict", "旧 Take 与当前使用位置不一致")
	}
	if r["newTakeId"] == r["oldTakeId"] {
		return domain.E("no_change", "新旧 Take 相同")
	}
	take, e := x.load("take", domain.String(r, "newTakeId"), false)
	if e != nil {
		return e
	}
	if take["entity_id"] != clip["entity_id"] {
		return domain.E("scope_mismatch", "新 Take 必须属于当前创作对象")
	}
	sourceMap, ok := r["sourceMap"].(map[string]any)
	if !ok {
		return domain.E("invalid_argument", "sourceMap 必须是对象")
	}
	for k := range sourceMap {
		if k != "oldStartTick" && k != "oldEndTick" && k != "newStartTick" && k != "newEndTick" && k != "evidence" {
			return domain.E("invalid_argument", "未知源映射字段 "+k)
		}
	}
	evidence := strings.TrimSpace(domain.String(sourceMap, "evidence"))
	if evidence == "" || len(evidence) > 4000 {
		return domain.E("invalid_argument", "需要明确的源时间对应依据")
	}
	oldStart, e := exactTick(sourceMap, "oldStartTick")
	if e != nil {
		return e
	}
	oldEnd, e := exactTick(sourceMap, "oldEndTick")
	if e != nil {
		return e
	}
	newStart, e := exactTick(sourceMap, "newStartTick")
	if e != nil {
		return e
	}
	newEnd, e := exactTick(sourceMap, "newEndTick")
	if e != nil {
		return e
	}
	if oldEnd <= oldStart || newEnd <= newStart {
		return domain.E("invalid_argument", "源时间映射必须单调且范围非空")
	}
	oldIn, duration := int64(domain.Number(clip, "source_in_tick")), int64(domain.Number(clip, "duration_tick"))
	oldRate, e := rateRat(domain.DecodeRow(clip["playback_rate"]))
	if e != nil {
		return e
	}
	oldOut := new(big.Rat).Add(new(big.Rat).SetInt64(oldIn), new(big.Rat).Mul(new(big.Rat).SetInt64(duration), oldRate))
	if oldIn < oldStart || oldOut.Cmp(new(big.Rat).SetInt64(oldEnd)) > 0 {
		return domain.E("source_map_incomplete", "时间映射未覆盖当前片段实际使用的全部源范围")
	}
	scale := new(big.Rat).SetFrac64(newEnd-newStart, oldEnd-oldStart)
	newIn := new(big.Rat).Add(new(big.Rat).SetInt64(newStart), new(big.Rat).Mul(new(big.Rat).SetInt64(oldIn-oldStart), scale))
	if !newIn.IsInt() || !newIn.Num().IsInt64() {
		return domain.E("source_map_precision", "映射后的入点不能精确表示为当前时间基准，请调整映射边界")
	}
	newRate := new(big.Rat).Mul(oldRate, scale)
	if !newRate.Num().IsInt64() || !newRate.Denom().IsInt64() {
		return domain.E("invalid_argument", "源映射比例超限")
	}
	rate := domain.Row{"numerator": newRate.Num().Int64(), "denominator": newRate.Denom().Int64()}
	if e = x.sourceBounds(domain.String(r, "newTakeId"), newIn.Num().Int64(), duration, rate); e != nil {
		return e
	}
	if e = x.sourceBounds(domain.String(r, "oldTakeId"), oldStart, oldEnd-oldStart, domain.Row{"numerator": 1, "denominator": 1}); e != nil {
		return e
	}
	if e = x.sourceBounds(domain.String(r, "newTakeId"), newStart, newEnd-newStart, domain.Row{"numerator": 1, "denominator": 1}); e != nil {
		return e
	}
	next := cloneTimelineRow(clip)
	next["take_id"] = r["newTakeId"]
	next["source_in_tick"], next["playback_rate"] = newIn.Num().Int64(), rate
	if e = x.validateClipVisual(next); e != nil {
		return e
	}
	if e = x.validateClipPictureMotion(next); e != nil {
		return e
	}
	if e = x.validateClipAudioFades(next); e != nil {
		return e
	}
	if next["audio_fades"] != nil {
		if e = x.checkUsage(clip); e != nil {
			return e
		}
		if e = x.probeAudioFadesUse(next); e != nil {
			return e
		}
	}
	if e = x.guardMediaCandidateReviewUse(r, clip, newIn.Num().Int64(), duration, rate); e != nil {
		return e
	}
	if e = x.update("clip", clip, domain.Row{"take_id": r["newTakeId"], "source_in_tick": newIn.Num().Int64(), "playback_rate": rate}); e != nil {
		return e
	}
	return x.insert("clipReplacement", domain.Row{"clip_id": clip["id"], "old_take_id": r["oldTakeId"], "new_take_id": r["newTakeId"], "base_revision": clip["revision"], "source_map": sourceMap, "evidence": evidence, "command_id": x.c.CommandID, "created_by": x.p.UserID})
}
