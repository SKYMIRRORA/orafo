package data

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func (x *commandTx) validateClipVisual(row domain.Row) error {
	v, e := domain.ClipVisualFrom(row["visual"])
	if e != nil || v == nil {
		return e
	}
	track, e := x.timelineTrack(domain.String(row, "track_id"), false)
	if e != nil {
		return e
	}
	if row["kind"] != "media" {
		return domain.ValidateClipVisualUse(v, domain.String(row, "kind"), domain.String(track, "kind"), "")
	}
	take, e := x.load("take", domain.String(row, "take_id"), false)
	if e != nil {
		return e
	}
	if take["entity_id"] != row["entity_id"] {
		return domain.E("scope_mismatch", "画面片段的素材版本不属于此对象")
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	return domain.ValidateClipVisualUse(v, domain.String(row, "kind"), domain.String(track, "kind"), domain.String(asset, "mime_type"))
}

func (x *commandTx) setClipVisual() error {
	r, e := payload(x.c, "usageId", "visual")
	if e != nil {
		return e
	}
	value, present := r["visual"]
	if !present {
		return domain.E("invalid_clip_visual", "必须明确提交完整画面设置或 null")
	}
	if _, e = domain.ClipVisualFrom(value); e != nil {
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
	if before["picture_motion"] != nil {
		return domain.E("picture_motion_edit_required", "已有图片运动，请使用画面和运动原子设置")
	}
	after := cloneTimelineRow(before)
	after["visual"] = value
	if e = x.validateClipVisual(after); e != nil {
		return e
	}
	return x.update("clip", before, domain.Row{"visual": value})
}

// ClipVisualCommandReceipt reads only the current actor's exact original
// operation. Later clip deletion does not erase a committed receipt.
func (s *Store) ClipVisualCommandReceipt(ctx context.Context, p Principal, project, branch, usage, id string) (domain.Row, error) {
	for _, v := range []string{project, branch, usage, id} {
		if !domain.ValidID(v) {
			return nil, domain.E("invalid_argument", "需要完整的项目、方案、片段与原提交身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw, visual []byte
	e := s.Pool.QueryRow(ctx, `SELECT result,payload->'visual' FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type='clip.visual.set' AND payload->>'usageId'=$6`, id, p.WorkspaceID, project, branch, p.UserID, usage).Scan(&raw, &visual)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "尚未查到原提交回执；不代表请求未到达。保留原提交身份，仅继续核验。")
	}
	if e != nil {
		return nil, e
	}
	var result domain.Result
	var value any
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	if e = json.Unmarshal(visual, &value); e != nil {
		return nil, e
	}
	if _, e = domain.ClipVisualFrom(value); e != nil {
		return nil, e
	}
	if result.CommandID != id || result.BranchID != branch {
		return nil, domain.E("receipt_invalid", "原提交回执身份不一致")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	return domain.Row{"schemaVersion": 1, "commandId": id, "type": "clip.visual.set", "workspaceId": p.WorkspaceID, "projectId": project, "branchId": branch, "actorId": p.UserID, "usageId": usage, "visual": value, "result": result}, nil
}

func validateArchiveClipVisuals(v domain.Snapshot) error {
	tracks, takes, assets := map[string]domain.Row{}, map[string]domain.Row{}, map[string]domain.Row{}
	for _, r := range v.Tracks {
		tracks[domain.String(r, "id")] = r
	}
	for _, r := range v.Takes {
		takes[domain.String(r, "id")] = r
	}
	for _, r := range v.Assets {
		assets[domain.String(r, "id")] = r
	}
	for _, r := range v.Clips {
		visual, e := domain.ClipVisualFrom(r["visual"])
		if e != nil {
			return e
		}
		if visual == nil {
			continue
		}
		take := takes[domain.String(r, "takeId")]
		if take == nil || take["entityId"] != r["entityId"] {
			return domain.E("invalid_archive", "画面片段的素材版本引用不一致")
		}
		asset, track := assets[domain.String(take, "assetId")], tracks[domain.String(r, "trackId")]
		if e = domain.ValidateClipVisualUse(visual, domain.String(r, "kind"), domain.String(track, "kind"), domain.String(asset, "mimeType")); e != nil {
			return e
		}
	}
	return nil
}
