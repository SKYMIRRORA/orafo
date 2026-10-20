package data

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

func graphicRow(value any) domain.Row {
	raw, _ := json.Marshal(value)
	out := domain.Row{}
	_ = json.Unmarshal(raw, &out)
	return out
}
func graphicNotFound(err error) bool {
	var de *domain.Error
	return errors.As(err, &de) && de.Code == "not_found"
}

// Read the exact source and usage in the current command transaction. A missing
// target is an orphan; DB/permission errors never become a terminal orphan.
func (x *commandTx) graphicSource(a domain.GraphicAnchorV1) (*domain.GraphicSourceViewV1, *domain.GraphicUsageViewV1, error) {
	if a.Source == nil {
		return nil, nil, nil
	}
	v := a.Source
	t, err := x.load("transcript", v.TranscriptID, false)
	if graphicNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	doc, source, err := decodeTranscript(t)
	if err != nil {
		return nil, nil, err
	}
	if err = validateTranscript(doc, source); err != nil {
		return nil, nil, err
	}
	var segment *domain.TranscriptSegment
	for i := range doc.Segments {
		if doc.Segments[i].ID == v.SegmentID {
			segment = &doc.Segments[i]
			break
		}
	}
	if segment == nil {
		return nil, nil, nil
	}
	s := &domain.GraphicSourceViewV1{Alignment: segment.Alignment, TranscriptID: v.TranscriptID, TranscriptRevision: int64(domain.Number(t, "revision")), SegmentID: segment.ID, SegmentText: segment.Text, SourceStartTick: segment.StartTick, SourceEndTick: segment.EndTick, TakeID: source.TakeID, AssetID: source.AssetID, AssetSHA256: source.SHA256}
	c, err := x.load("clip", v.UsageID, false)
	if graphicNotFound(err) {
		return s, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	rate := domain.DecodeRow(c["playback_rate"])
	u := &domain.GraphicUsageViewV1{ID: domain.String(c, "id"), Revision: int64(domain.Number(c, "revision")), TakeID: domain.String(c, "take_id"), Kind: domain.String(c, "kind"), StartTick: timelineTick(c, "start_tick"), DurationTick: timelineTick(c, "duration_tick"), SourceInTick: timelineTick(c, "source_in_tick"), Timebase: timelineTick(c, "timebase"), SourceTimebase: timelineTick(c, "source_timebase"), PlaybackRate: domain.RenderRational{Numerator: int64(domain.Number(rate, "numerator")), Denominator: int64(domain.Number(rate, "denominator"))}}
	return s, u, nil
}

func (x *commandTx) applyGraphicClip() error {
	p, err := domain.DecodeGraphicClipApplyV1(x.c.Payload)
	if err != nil {
		return err
	}
	if _, err = x.load("timeline", domain.String(x.project, "timeline_id"), true); err != nil {
		return err
	}
	if err = x.scoped(p.DesignEntityID); err != nil {
		return err
	}
	if !containsFilmID(x.c.Scope.UsageIDs, p.ClipID) {
		return domain.E("scope_mismatch", "包装使用位置必须在 scope.usageIds 中")
	}
	track, err := x.load("track", p.TrackID, false)
	if p.CreateTrack {
		if err == nil {
			return domain.E("revision_conflict", "新增画面轨道的身份已被使用")
		}
		if !graphicNotFound(err) {
			return err
		}
		if revision, ok := x.c.ExpectedRevisions[p.TrackID]; !ok || revision != 0 {
			return domain.E("revision_required", "首次画面轨道必须明确独立身份与版本零")
		}
		var exists bool
		if err = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM tracks WHERE project_id=$1 AND branch_id=$2 AND timeline_id=$3 AND kind IN ('video','image'))`, x.c.ProjectID, x.c.BranchID, x.project["timeline_id"]).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return domain.E("revision_conflict", "作品已有画面轨道，请核对最新作品后保存包装")
		}
	} else {
		if err != nil {
			return err
		}
		if kind := domain.String(track, "kind"); kind != "video" && kind != "image" {
			return domain.E("invalid_argument", "动态包装需要画面轨道")
		}
		if domain.String(track, "timeline_id") != domain.String(x.project, "timeline_id") {
			return domain.E("scope_mismatch", "包装轨道不属于当前时间线")
		}
		if err = x.assertTrackUnlocked(p.TrackID); err != nil {
			return err
		}
	}
	prior, err := x.load("clip", p.ClipID, true)
	creating := graphicNotFound(err)
	if err != nil && !creating {
		return err
	}
	if p.CreateTrack && !creating {
		return domain.E("invalid_argument", "只有首次新建包装可以创建首条画面轨道")
	}

	if creating {
		if expected, ok := x.c.ExpectedRevisions[p.ClipID]; !ok || expected != 0 {
			return domain.E("revision_required", "新包装使用位置必须明确版本零")
		}
		if expected, ok := x.c.ExpectedRevisions[p.DesignEntityID]; !ok || expected != 0 {
			return domain.E("revision_required", "新包装设计必须使用独立身份与版本零")
		}
		if _, e := x.load("entity", p.DesignEntityID, false); e == nil {
			return domain.E("scope_mismatch", "首次包装必须使用独立设计，不能改写已有设计")
		} else if !graphicNotFound(e) {
			return e
		}
	} else {
		if prior["kind"] != "graphic" || domain.String(prior, "entity_id") != p.DesignEntityID {
			return domain.E("scope_mismatch", "原使用位置不是这份包装设计")
		}
		if err = x.assertTrackUnlocked(domain.String(prior, "track_id")); err != nil {
			return err
		}
		if _, err = domain.GraphicClipFrom(prior["graphic"]); err != nil {
			return err
		}
	}
	source, usage, err := x.graphicSource(p.Anchor)
	if err != nil {
		return err
	}
	resolution := domain.ResolveGraphicAnchorV1(p.Anchor, source, usage)
	if resolution.State != "resolved" {
		e := domain.E("graphic_anchor_review_required", resolution.Reason)
		e.Details = resolution
		return e
	}
	if a := p.Anchor.Source; a != nil {
		if source.TranscriptRevision != a.TranscriptRevision || usage.Revision != a.UsageRevision {
			return domain.E("revision_conflict", "对白或使用位置已更新，请重新核对后保存包装")
		}
		asset, e := x.load("asset", a.AssetID, false)
		if e != nil {
			return e
		}
		take, e := x.load("take", a.TakeID, false)
		if e != nil {
			return e
		}
		if domain.String(asset, "sha256") != a.AssetSHA256 || domain.String(take, "asset_id") != a.AssetID {
			return domain.E("graphic_source_changed", "对白原件与所选版本不一致")
		}
		a.LastResolvedStartTick = resolution.StartTick
	}
	properties := graphicRow(p.Document)
	if err = domain.ValidateEntityProperties("design", properties); err != nil {
		return err
	}
	if err = x.propertyRefs(p.DesignEntityID, properties); err != nil {
		return err
	}
	for _, layer := range p.Document.Elements {
		if layer.AssetID != nil {
			asset, e := x.load("asset", *layer.AssetID, false)
			if e != nil {
				return e
			}
			if !strings.HasPrefix(domain.String(asset, "mime_type"), "image/") {
				return domain.E("invalid_argument", "包装图片层需要原图片资产")
			}
		}
	}
	if p.CreateTrack {
		var order int64
		if err = x.tx.QueryRow(x.ctx, `SELECT COALESCE(max(sort_order)::bigint,-1)+1 FROM tracks WHERE project_id=$1 AND branch_id=$2 AND timeline_id=$3`, x.c.ProjectID, x.c.BranchID, x.project["timeline_id"]).Scan(&order); err != nil {
			return err
		}
		if order > 2147483647 {
			return domain.E("invalid_argument", "轨道顺序已达上限")
		}
		if err = x.insert("track", domain.Row{"id": p.TrackID, "timeline_id": x.project["timeline_id"], "name": "动态包装", "kind": "video", "sort_order": order, "locked": false, "muted": false}); err != nil {
			return err
		}
	}
	if creating {
		if err = x.insert("entity", domain.Row{"id": p.DesignEntityID, "type": "design", "title": p.Title, "content": "", "properties": properties}); err != nil {
			return err
		}
		boardID := uuid.NewSHA1(uuid.MustParse(x.c.CommandID), []byte("graphic-design-board-item")).String()
		if err = x.insert("boardItem", domain.Row{"id": boardID, "board_id": x.project["board_id"], "entity_id": p.DesignEntityID, "x": 0, "y": 0}); err != nil {
			return err
		}
	} else {
		entity, e := x.load("entity", p.DesignEntityID, true)
		if e != nil {
			return e
		}
		if entity["type"] != "design" {
			return domain.E("scope_mismatch", "包装实体必须为原可编辑设计")
		}
		if err = x.update("entity", entity, domain.Row{"title": p.Title, "properties": properties}); err != nil {
			return err
		}
	}
	entity, err := x.load("entity", p.DesignEntityID, false)
	if err != nil {
		return err
	}
	g := domain.GraphicClipV1{Version: 1, MotionModel: domain.GraphicMotionModelV1, Design: domain.GraphicDesignReferenceV1{EntityID: p.DesignEntityID, Revision: int64(domain.Number(entity, "revision")), DocumentDigest: domain.RenderDigest(p.Document), Document: p.Document}, TitleLayerID: p.TitleLayerID, SubtitleLayerID: p.SubtitleLayerID, Timing: p.Timing, Anchor: p.Anchor, Resolution: resolution}
	if err = g.Validate(); err != nil {
		return err
	}
	row := domain.Row{"timeline_id": x.project["timeline_id"], "entity_id": p.DesignEntityID, "take_id": nil, "kind": "graphic", "track_id": p.TrackID, "start_tick": resolution.StartTick, "source_in_tick": 0, "duration_tick": p.Timing.DurationTick, "source_timebase": 1000, "timebase": 1000, "playback_rate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 0, "visual": nil, "audio_fades": nil, "picture_motion": nil, "graphic": graphicRow(g)}
	if creating {
		row["id"] = p.ClipID
		return x.insert("clip", row)
	}
	return x.update("clip", prior, row)
}
