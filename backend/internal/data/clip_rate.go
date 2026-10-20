package data

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func (x *commandTx) assertRateIntervalFree(row domain.Row) error {
	var conflict string
	e := x.tx.QueryRow(x.ctx, `SELECT id::text FROM clips WHERE project_id=$1 AND branch_id=$2 AND track_id=$3 AND id<>$4 AND start_tick < $5 AND start_tick+duration_tick > $6 ORDER BY id LIMIT 1`, x.c.ProjectID, x.c.BranchID, row["track_id"], row["id"], timelineEnd(row), row["start_tick"]).Scan(&conflict)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	return &domain.Error{Code: "clip_overlap", Message: "变速后的片段与同轨片段重叠，请先调整片段位置", Details: domain.Row{"usageIds": []string{domain.String(row, "id"), conflict}}}
}

// Captions currently belong to a timeline, not to a particular caption track.
// Therefore any locked caption track protects their review state as well.
func (x *commandTx) assertRateCaptionsUnlocked() error {
	var locked bool
	if e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM tracks WHERE project_id=$1 AND branch_id=$2 AND timeline_id=$3 AND kind='caption' AND locked)`, x.c.ProjectID, x.c.BranchID, x.project["timeline_id"]).Scan(&locked); e != nil {
		return e
	}
	if locked {
		return domain.E("track_locked", "关联字幕轨道已锁定，不能改变字幕的源时间映射")
	}
	return nil
}

func (x *commandTx) setClipRate() error {
	r, e := payload(x.c, "usageId", "playbackRate")
	if e != nil {
		return e
	}
	if e = domain.Required(r, "usageId", "playbackRate"); e != nil {
		return e
	}
	rate, e := domain.ClipRateFrom(r["playbackRate"])
	if e != nil {
		return e
	}
	before, e := x.load("clip", domain.String(r, "usageId"), true)
	if e != nil {
		return e
	}
	if e = x.checkUsage(before); e != nil {
		return e
	}
	if e = x.assertTrackUnlocked(domain.String(before, "track_id")); e != nil {
		return e
	}
	if before["kind"] != "media" {
		return domain.E("unsupported_rate_media", "只有视频或音频素材片段支持变速")
	}
	take, e := x.load("take", domain.String(before, "take_id"), false)
	if e != nil {
		return e
	}
	if take["entity_id"] != before["entity_id"] {
		return domain.E("scope_mismatch", "片段的素材版本不属于此对象")
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	mime := domain.String(asset, "mime_type")
	if !strings.HasPrefix(mime, "video/") && !strings.HasPrefix(mime, "audio/") {
		return domain.E("unsupported_rate_media", "图片和占位片段不支持变速")
	}
	if domain.Number(before, "timebase") != 1000 || domain.Number(before, "source_timebase") != 1000 {
		return domain.E("unsupported_timebase", "当前变速使用每秒 1000 tick")
	}
	oldRate, e := rateRat(domain.DecodeRow(before["playback_rate"]))
	if e != nil {
		return e
	}
	newRate := big.NewRat(rate.Numerator, rate.Denominator)
	if oldRate.Cmp(newRate) == 0 {
		return domain.E("no_change", "播放速率未改变")
	}
	if before["audio_fades"] != nil {
		return domain.E("audio_fades_retime_required", "先清除淡入淡出，变速后重新设置")
	}
	oldDuration, e := exactTick(before, "duration_tick")
	if e != nil {
		return e
	}
	start, e := exactTick(before, "start_tick")
	if e != nil {
		return e
	}
	duration := new(big.Rat).Quo(new(big.Rat).Mul(new(big.Rat).SetInt64(oldDuration), oldRate), newRate)
	if !duration.IsInt() || !duration.Num().IsInt64() || duration.Sign() <= 0 || duration.Num().Int64() > 9007199254740991-start {
		return domain.E("rate_precision", "保持原源区间时，新的片长无法精确表示为整数毫秒；请调整速率")
	}
	after := cloneTimelineRow(before)
	after["playback_rate"] = domain.Row{"numerator": rate.Numerator, "denominator": rate.Denominator}
	after["duration_tick"] = float64(duration.Num().Int64())
	track, e := x.timelineTrack(domain.String(before, "track_id"), false)
	if e != nil {
		return e
	}
	if e = x.validateTimelineClip(after, track); e != nil {
		return e
	}
	if e = x.assertRateIntervalFree(after); e != nil {
		return e
	}
	// Freeze every review flag that this command will actually change. The
	// shared invalidation pass performs the changes in this same transaction.
	if e = x.guardRateCaptionInvalidation(after); e != nil {
		return e
	}
	return x.update("clip", before, domain.Row{"playback_rate": after["playback_rate"], "duration_tick": after["duration_tick"]})
}

func (x *commandTx) guardRateCaptionInvalidation(after domain.Row) error {
	captions, e := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM captions c WHERE project_id=$1 AND branch_id=$2 AND source_anchor->>'usageId'=$3 ORDER BY id`, x.c.ProjectID, x.c.BranchID, after["id"])
	if e != nil {
		return e
	}
	for _, c := range captions {
		a := asRow(c["source_anchor"])
		if a["needsReview"] == true || captionAnchorMatchesUsage(c, a, after) {
			continue
		}
		if _, e = x.load("caption", domain.String(c, "id"), true); e != nil {
			return e
		}
		if e = x.assertRateCaptionsUnlocked(); e != nil {
			return e
		}
	}
	return nil
}

// Rate undo uses the existing field-safe inverse but first applies the same
// scope, track and interval protections to the inverse timing change.
func (x *commandTx) guardClipRateUndo(changes []domain.Change) error {
	for _, c := range changes {
		if c.ResourceType == "caption" {
			if e := x.assertRateCaptionsUnlocked(); e != nil {
				return e
			}
			continue
		}
		if c.ResourceType != "clip" || c.Before == nil || c.After == nil {
			continue
		}
		current, e := x.load("clip", c.ResourceID, false)
		if e != nil {
			return e
		}
		if e = x.checkUsage(current); e != nil {
			return e
		}
		if e = x.assertTrackUnlocked(domain.String(current, "track_id")); e != nil {
			return e
		}
		restored := cloneTimelineRow(current)
		for _, field := range c.Fields {
			restored[field] = c.Before[field]
		}
		track, e := x.timelineTrack(domain.String(restored, "track_id"), false)
		if e != nil {
			return e
		}
		if e = x.validateTimelineClip(restored, track); e != nil {
			return e
		}
		if e = x.assertRateIntervalFree(restored); e != nil {
			return e
		}
		// Captions may have been created or re-aligned after the original rate
		// command. Their new invalidation is a fresh write, not part of the saved
		// inverse, and therefore needs its own current revision and lock checks.
		if e = x.guardRateCaptionInvalidation(restored); e != nil {
			return e
		}
	}
	return nil
}

func (s *Store) ClipRateCommandReceipt(ctx context.Context, p Principal, project, branch, usage, id string) (domain.Row, error) {
	for _, v := range []string{project, branch, usage, id} {
		if !domain.ValidID(v) {
			return nil, domain.E("invalid_argument", "需要完整的项目、方案、片段与原提交身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type='clip.rate.set' AND payload->>'usageId'=$6`, id, p.WorkspaceID, project, branch, p.UserID, usage).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "尚未查到原提交回执；不代表请求未到达。保留原提交身份，仅继续核验。")
	}
	if e != nil {
		return nil, e
	}
	var result domain.Result
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	if result.CommandID != id || result.BranchID != branch {
		return nil, domain.E("receipt_invalid", "原提交回执身份不一致")
	}
	var saved domain.Row
	for _, c := range result.Changes {
		if c.ResourceType == "clip" && c.ResourceID == usage {
			if saved != nil {
				return nil, domain.E("receipt_invalid", "原提交包含重复片段修改")
			}
			saved = c.After
		}
	}
	if saved == nil {
		return nil, domain.E("receipt_invalid", "原提交缺少片段结果")
	}
	rate, e := domain.ClipRateFrom(saved["playback_rate"])
	if e != nil {
		return nil, e
	}
	duration, e := exactTick(saved, "duration_tick")
	if e != nil || duration <= 0 {
		return nil, domain.E("receipt_invalid", "原提交片长无效")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	return domain.Row{"schemaVersion": 1, "commandId": id, "type": "clip.rate.set", "workspaceId": p.WorkspaceID, "projectId": project, "branchId": branch, "actorId": p.UserID, "usageId": usage, "playbackRate": rate, "durationTick": duration, "result": result}, nil
}
