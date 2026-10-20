package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func pictureMotionValue(v *domain.ClipPictureMotion) any {
	if v == nil {
		return nil
	}
	return domain.DecodeRow(v)
}

func (x *commandTx) validateClipPictureMotion(row domain.Row) error {
	motion, e := domain.ClipPictureMotionFrom(row["picture_motion"])
	if e != nil || motion == nil {
		return e
	}
	visual, e := domain.ClipVisualFrom(row["visual"])
	if e != nil {
		return e
	}
	track, e := x.timelineTrack(domain.String(row, "track_id"), false)
	if e != nil {
		return e
	}
	take, e := x.load("take", domain.String(row, "take_id"), false)
	if e != nil {
		return e
	}
	if take["entity_id"] != row["entity_id"] {
		return domain.E("scope_mismatch", "图片运动来源不属于此使用位置")
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	rate, e := rateRat(domain.DecodeRow(row["playback_rate"]))
	if e != nil {
		return e
	}
	return domain.ValidateClipPictureMotionUse(motion, visual, domain.String(row, "kind"), domain.String(track, "kind"), domain.String(asset, "mime_type"), timelineTick(row, "duration_tick"), timelineTick(row, "timebase"), timelineTick(row, "source_timebase"), rate.Num().Cmp(rate.Denom()) == 0)
}

func (x *commandTx) setClipPictureMotion() error {
	r, e := payload(x.c, "usageId", "visual", "pictureMotion")
	if e != nil {
		return e
	}
	visualRaw, visualPresent := r["visual"]
	motionRaw, motionPresent := r["pictureMotion"]
	if !visualPresent || !motionPresent {
		return domain.E("picture_motion_invalid", "必须明确提交完整画面和运动设置，或显式 null")
	}
	visual, e := domain.ClipVisualFrom(visualRaw)
	if e != nil {
		return e
	}
	motion, e := domain.ClipPictureMotionFrom(motionRaw)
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
	after := cloneTimelineRow(before)
	var value any
	if visual != nil {
		value = domain.DecodeRow(visual)
	}
	after["visual"], after["picture_motion"] = value, pictureMotionValue(motion)
	if e = x.validateClipVisual(after); e != nil {
		return e
	}
	if e = x.validateClipPictureMotion(after); e != nil {
		return e
	}
	if reflect.DeepEqual(before["visual"], after["visual"]) && reflect.DeepEqual(before["picture_motion"], after["picture_motion"]) {
		return domain.E("no_change", "画面和运动设置未改变")
	}
	return x.update("clip", before, domain.Row{"visual": after["visual"], "picture_motion": after["picture_motion"]})
}

// An old upsert may move a usage or adjust gain, but cannot invent a different
// retained window or overwrite motion through an omitted/partial old payload.
func (x *commandTx) guardPictureMotionUpsert(old, effective domain.Row, explicit bool) error {
	if old != nil {
		if explicit && !reflect.DeepEqual(old["picture_motion"], effective["picture_motion"]) {
			return domain.E("picture_motion_edit_required", "请用图片运动原子命令保存或清除运动")
		}
		if old["picture_motion"] != nil {
			for _, key := range []string{"visual", "duration_tick", "source_in_tick", "playback_rate"} {
				if !reflect.DeepEqual(old[key], effective[key]) {
					return domain.E("picture_motion_edit_required", "已有图片运动，请使用原子设置或明确的时间线裁剪操作")
				}
			}
		}
	}
	return x.validateClipPictureMotion(effective)
}

// This also covers generic inverse commands, branch copies and restored rows.
func (x *commandTx) guardPictureMotionChanges() error {
	for _, change := range x.changes {
		if change.ResourceType != "clip" || change.After == nil {
			continue
		}
		checker := x
		// branch.create records its new branch rows before restoring the
		// command's source branch. Validate those rows in their recorded branch.
		if x.c.Type == "branch.create" && domain.String(change.After, "branch_id") != x.c.BranchID {
			copy := *x
			copy.c.BranchID = domain.String(change.After, "branch_id")
			copy.project = cloneTimelineRow(x.project)
			copy.project["timeline_id"] = change.After["timeline_id"]
			checker = &copy
		}
		if e := checker.validateClipPictureMotion(change.After); e != nil {
			return e
		}
	}
	return nil
}

func validateArchiveClipPictureMotion(snap domain.Snapshot) error {
	for _, row := range snap.Clips {
		if e := domain.ValidateClipPictureMotionForClip(snap, row); e != nil {
			return e
		}
	}
	return nil
}

func (x *commandTx) guardPictureMotionUndo(id, kind string, changes []domain.Change) error {
	for _, change := range changes {
		if change.ResourceType != "clip" || change.Before == nil || change.After == nil {
			continue
		}
		current, e := x.load("clip", change.ResourceID, false)
		if e != nil {
			return e
		}
		if kind == "clip.picture-motion.set" {
			if e = x.checkUsage(current); e != nil {
				return e
			}
			if e = x.assertTrackUnlocked(domain.String(current, "track_id")); e != nil {
				return e
			}
			var later bool
			e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM commands c CROSS JOIN LATERAL jsonb_array_elements(c.changes) change WHERE c.workspace_id=$1 AND c.project_id=$2 AND c.branch_id=$3 AND (c.result->>'projectRevision')::bigint>(SELECT (result->>'projectRevision')::bigint FROM commands WHERE id=$4) AND change->>'resourceType'='clip' AND change->>'resourceId'=$5 AND (change->'fields' ?| ARRAY['visual','picture_motion','duration_tick','playback_rate','*']))`, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, id, change.ResourceID).Scan(&later)
			if e != nil {
				return e
			}
			if later {
				return domain.E("undo_conflict", "画面或运动窗口已有后续修改，不能覆盖后来的设置")
			}
		} else if current["picture_motion"] != nil {
			for _, key := range []string{"visual", "duration_tick", "playback_rate", "source_in_tick"} {
				if !reflect.DeepEqual(change.Before[key], change.After[key]) && !reflect.DeepEqual(current["picture_motion"], change.After["picture_motion"]) {
					return domain.E("undo_conflict", "片段已有后来保存的运动，不能隐式修改其轨迹")
				}
			}
		}
	}
	return nil
}

func (s *Store) ClipPictureMotionCommandReceipt(ctx context.Context, p Principal, project, branch, usage, id string) (domain.Row, error) {
	for _, v := range []string{project, branch, usage, id} {
		if !domain.ValidID(v) {
			return nil, domain.E("invalid_argument", "需要完整的项目、方案、使用位置和原提交身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw, payloadRaw []byte
	e := s.Pool.QueryRow(ctx, `SELECT result,payload FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type='clip.picture-motion.set' AND payload->>'usageId'=$6`, id, p.WorkspaceID, project, branch, p.UserID, usage).Scan(&raw, &payloadRaw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "尚未查到原提交回执；保留原身份，仅继续核验")
	}
	if e != nil {
		return nil, e
	}
	bad := func() (domain.Row, error) {
		return nil, domain.E("receipt_invalid", "原图片运动回执不完整或身份不一致")
	}
	var result domain.Result
	var payload domain.Row
	if json.Unmarshal(raw, &result) != nil || json.Unmarshal(payloadRaw, &payload) != nil {
		return bad()
	}
	if result.CommandID != id || result.BranchID != branch || len(result.Changes) != 1 {
		return bad()
	}
	change := result.Changes[0]
	if change.ResourceType != "clip" || change.ResourceID != usage || change.Before == nil || change.After == nil || len(change.Fields) == 0 {
		return bad()
	}
	for _, field := range change.Fields {
		if field != "visual" && field != "picture_motion" {
			return bad()
		}
	}
	if change.Before["id"] != usage || change.After["id"] != usage || change.Before["project_id"] != project || change.After["project_id"] != project {
		return bad()
	}
	if _, ok := payload["visual"]; !ok {
		return bad()
	}
	if _, ok := payload["pictureMotion"]; !ok {
		return bad()
	}
	if !reflect.DeepEqual(payload["visual"], change.After["visual"]) || !reflect.DeepEqual(payload["pictureMotion"], change.After["picture_motion"]) {
		return bad()
	}
	before, e := exactTick(change.Before, "revision")
	if e != nil || before < 1 {
		return bad()
	}
	after, e := exactTick(change.After, "revision")
	if e != nil || after != before+1 {
		return bad()
	}
	duration, e := exactTick(change.After, "duration_tick")
	if e != nil {
		return bad()
	}
	visual, e := domain.ClipVisualFrom(payload["visual"])
	if e != nil {
		return bad()
	}
	motion, e := domain.ClipPictureMotionFrom(payload["pictureMotion"])
	if e != nil || domain.ValidateClipPictureMotion(motion, visual, duration) != nil {
		return bad()
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	return domain.Row{"schemaVersion": 1, "commandId": id, "type": "clip.picture-motion.set", "workspaceId": p.WorkspaceID, "projectId": project, "branchId": branch, "actorId": p.UserID, "usageId": usage, "visual": payload["visual"], "pictureMotion": payload["pictureMotion"], "usageRevision": after, "durationTick": duration, "result": result}, nil
}
