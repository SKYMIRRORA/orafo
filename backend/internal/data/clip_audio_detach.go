package data

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// The verifier is installed only by the server's trusted media adapter. No
// client-supplied proof, MIME declaration, or previous preflight grants a write.
type ClipAudioDetachProbe func(context.Context, Principal, domain.Row, domain.Row) (domain.RenderStream, error)
type clipAudioDetachProbeKey struct{}

func WithClipAudioDetachProbe(ctx context.Context, probe ClipAudioDetachProbe) context.Context {
	return context.WithValue(ctx, clipAudioDetachProbeKey{}, probe)
}
func probeClipAudioDetach(ctx context.Context, p Principal, asset, clip domain.Row) (domain.RenderStream, error) {
	f, ok := ctx.Value(clipAudioDetachProbeKey{}).(ClipAudioDetachProbe)
	if !ok || f == nil {
		return domain.RenderStream{}, domain.E("audio_detach_probe_required", "分离需要重新核验真实原件音轨")
	}
	return f(ctx, p, asset, clip)
}
func audioDetachEligible(clip, track, asset domain.Row) error {
	if clip["kind"] != "media" || track["kind"] != "video" || !strings.HasPrefix(domain.String(asset, "mime_type"), "video/") {
		return domain.E("audio_detach_unsupported", "只有视频轨道上的视频片段可分离原音")
	}
	if track["locked"] == true {
		return domain.E("track_locked", "视频轨道已锁定，请先明确解锁")
	}
	volume := domain.Number(clip, "volume")
	if volume == 0 {
		return domain.E("audio_detach_silent", "当前片段原声音量为 0，调整音量后再分离")
	}
	if math.IsNaN(volume) || math.IsInf(volume, 0) || volume < 0 || volume > 4 {
		return domain.E("invalid_argument", "原片段音量无效")
	}
	if domain.Number(clip, "timebase") != 1000 || domain.Number(clip, "source_timebase") != 1000 {
		return domain.E("unsupported_timebase", "不支持此片段的时间基准，请先换算")
	}
	return nil
}
func (x *commandTx) detachClipAudio() error {
	input, e := payload(x.c, "usageId")
	if e != nil {
		return e
	}
	if e = domain.Required(input, "usageId"); e != nil {
		return e
	}
	clip, e := x.load("clip", domain.String(input, "usageId"), true)
	if e != nil {
		return e
	}
	if e = x.checkUsage(clip); e != nil {
		return e
	}
	track, e := x.timelineTrack(domain.String(clip, "track_id"), true)
	if e != nil {
		return e
	}
	if clip["kind"] != "media" {
		return domain.E("audio_detach_unsupported", "占位片段没有可分离的原音")
	}
	take, e := x.load("take", domain.String(clip, "take_id"), false)
	if e != nil {
		return e
	}
	if take["entity_id"] != clip["entity_id"] {
		return domain.E("scope_mismatch", "素材版本不属于当前片段")
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	if e = audioDetachEligible(clip, track, asset); e != nil {
		return e
	}
	if e = x.validateTimelineClip(clip, track); e != nil {
		return e
	}
	captions, e := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM captions c WHERE project_id=$1 AND branch_id=$2 AND source_anchor->>'usageId'=$3 ORDER BY id`, x.c.ProjectID, x.c.BranchID, clip["id"])
	if e != nil {
		return e
	}
	if len(captions) > 0 {
		if e = x.assertRateCaptionsUnlocked(); e != nil {
			return e
		}
	}
	for _, c := range captions {
		if _, e = x.load("caption", domain.String(c, "id"), true); e != nil {
			return e
		}
	}
	if _, e = probeClipAudioDetach(x.ctx, x.p, asset, clip); e != nil {
		return e
	}
	trackID, usageID := x.timelineNewID("audio-detach-track"), x.timelineNewID("audio-detach-usage")
	var order int64
	if e = x.tx.QueryRow(x.ctx, `SELECT COALESCE(max(sort_order),-1)::bigint+1 FROM tracks WHERE project_id=$1 AND branch_id=$2 AND timeline_id=$3`, x.c.ProjectID, x.c.BranchID, x.project["timeline_id"]).Scan(&order); e != nil {
		return e
	}
	if order > math.MaxInt32 {
		return domain.E("audio_detach_limit", "轨道排序超出可用范围")
	}
	audioTrack := domain.Row{"id": trackID, "timeline_id": x.project["timeline_id"], "name": "分离音轨", "kind": "audio", "sort_order": order, "muted": track["muted"], "locked": false}
	audio := cloneTimelineRow(clip)
	audio["id"] = usageID
	audio["track_id"] = trackID
	audio["revision"] = float64(1)
	audio["visual"] = nil
	if e = x.validateTimelineClip(audio, audioTrack); e != nil {
		return e
	}
	// Order is intentional: undo restores captions before removing their new
	// usage, and removes that usage before its exclusively owned new track.
	if e = x.insert("track", audioTrack); e != nil {
		return e
	}
	if e = x.insert("clip", audio); e != nil {
		return e
	}
	if e = x.update("clip", clip, domain.Row{"volume": float64(0)}); e != nil {
		return e
	}
	for _, c := range captions {
		anchor := cloneTimelineRow(asRow(c["source_anchor"]))
		anchor["usageId"] = usageID
		anchor["usageRevision"] = float64(1)
		if e = x.update("caption", c, domain.Row{"source_anchor": anchor}); e != nil {
			return e
		}
	}
	return nil
}

func (x *commandTx) guardClipAudioDetachUndo(originalCommandID string, changes []domain.Change) error {
	var video, audio, track *domain.Change
	migrated := map[string]domain.Change{}
	for i := range changes {
		c := &changes[i]
		switch {
		case c.ResourceType == "clip" && c.Before != nil && c.After != nil:
			video = c
		case c.ResourceType == "clip" && c.Before == nil && c.After != nil:
			audio = c
		case c.ResourceType == "track" && c.Before == nil && c.After != nil:
			track = c
		case c.ResourceType == "caption" && c.Before != nil && c.After != nil:
			migrated[c.ResourceID] = *c
		default:
			return domain.E("undo_conflict", "原分离记录不完整，不能安全撤销")
		}
	}
	if video == nil || audio == nil || track == nil {
		return domain.E("undo_conflict", "原分离记录缺少片段或音轨")
	}
	// A later volume write owns the field even if it returned to zero. In
	// particular, undoing an earlier detach after a second detach must not
	// restore the video's sound while leaving the second audio usage audible.
	// Project revisions are assigned under the aggregate lock; wall-clock
	// timestamps and whole-clip revisions cannot express this field ownership.
	var originalRevision int64
	if e := x.tx.QueryRow(x.ctx, `SELECT (result->>'projectRevision')::bigint FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, originalCommandID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID).Scan(&originalRevision); e != nil {
		return e
	}
	if originalRevision <= 0 {
		return domain.E("undo_conflict", "原分离记录缺少可核对的写入顺序")
	}
	var laterVolumeWrite bool
	if e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(
		SELECT 1 FROM commands c CROSS JOIN LATERAL jsonb_array_elements(c.changes) change
		WHERE c.workspace_id=$1 AND c.project_id=$2 AND c.branch_id=$3
		AND (c.result->>'projectRevision')::bigint>$4
		AND change->>'resourceType'='clip' AND change->>'resourceId'=$5
		AND (change->'fields' ? 'volume' OR change->'fields' ? '*'))`, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, originalRevision, video.ResourceID).Scan(&laterVolumeWrite); e != nil {
		return e
	}
	if laterVolumeWrite {
		return domain.E("undo_conflict", "原视频音量已有后续修改，不能恢复更早的原声")
	}
	currentVideo, e := x.load("clip", video.ResourceID, false)
	if e != nil {
		return e
	}
	if e = x.checkUsage(currentVideo); e != nil {
		return e
	}
	if e = x.assertTrackUnlocked(domain.String(currentVideo, "track_id")); e != nil {
		return e
	}
	currentAudio, e := x.load("clip", audio.ResourceID, false)
	if e != nil {
		return e
	}
	if e = x.checkUsage(currentAudio); e != nil {
		return e
	}
	if e = x.assertTrackUnlocked(domain.String(currentAudio, "track_id")); e != nil {
		return e
	}
	currentTrack, e := x.timelineTrack(track.ResourceID, false)
	if e != nil {
		return e
	}
	if currentTrack["locked"] == true {
		return domain.E("track_locked", "分离音轨已锁定，不能撤销")
	}
	if currentAudio["revision"] != audio.After["revision"] || currentTrack["revision"] != track.After["revision"] {
		return domain.E("undo_conflict", "分离后的音轨或片段已被继续编辑，请保留现有编辑")
	}
	var count int
	if e = x.tx.QueryRow(x.ctx, `SELECT count(*) FROM clips WHERE project_id=$1 AND branch_id=$2 AND track_id=$3 AND id<>$4`, x.c.ProjectID, x.c.BranchID, track.ResourceID, audio.ResourceID).Scan(&count); e != nil {
		return e
	}
	if count != 0 {
		return domain.E("undo_conflict", "分离音轨已加入其他片段，不能删除")
	}
	captions, e := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM captions c WHERE project_id=$1 AND branch_id=$2 AND source_anchor->>'usageId'=$3 ORDER BY id`, x.c.ProjectID, x.c.BranchID, audio.ResourceID)
	if e != nil {
		return e
	}
	for _, c := range captions {
		if _, ok := migrated[domain.String(c, "id")]; !ok {
			return domain.E("undo_conflict", "分离片段已关联新字幕，不能删除其来源")
		}
	}
	if len(migrated) > 0 {
		if e = x.assertRateCaptionsUnlocked(); e != nil {
			return e
		}
	}
	for id, change := range migrated {
		c, e := x.load("caption", id, false)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(c["source_anchor"], change.After["source_anchor"]) {
			return domain.E("undo_conflict", "字幕来源已被修改，不能覆盖后续编辑")
		}
		restoredAnchor := asRow(change.Before["source_anchor"])
		// Generic post-command invalidation performs this review write atomically.
		// Unlike original inverse fields, this newly needed write requires fresh CAS.
		if restoredAnchor["needsReview"] != true && !captionAnchorMatchesUsage(c, restoredAnchor, currentVideo) {
			if _, e = x.load("caption", id, true); e != nil {
				return e
			}
		}
	}
	return nil
}

func sqlDetachRow(r domain.Row) domain.Row {
	out := domain.Row{}
	for k, v := range r {
		out[snake(k)] = v
	}
	return out
}
func detachSnapshotRows(snap domain.Snapshot, usage string) (domain.Row, domain.Row, domain.Row, domain.Row, []domain.Row, error) {
	var clip, track, take, asset domain.Row
	for _, r := range snap.Clips {
		if domain.String(r, "id") == usage {
			clip = sqlDetachRow(r)
		}
	}
	if clip == nil {
		return nil, nil, nil, nil, nil, domain.E("not_found", "片段不存在")
	}
	for _, r := range snap.Tracks {
		if r["id"] == clip["track_id"] {
			track = sqlDetachRow(r)
		}
	}
	for _, r := range snap.Takes {
		if r["id"] == clip["take_id"] {
			take = sqlDetachRow(r)
		}
	}
	if track == nil || take == nil || take["entity_id"] != clip["entity_id"] {
		return nil, nil, nil, nil, nil, domain.E("audio_detach_unsupported", "片段缺少可分离的视频来源")
	}
	for _, r := range snap.Assets {
		if r["id"] == take["asset_id"] {
			asset = sqlDetachRow(r)
		}
	}
	if asset == nil {
		return nil, nil, nil, nil, nil, domain.E("asset_missing", "片段原件不存在")
	}
	if e := audioDetachEligible(clip, track, asset); e != nil {
		return nil, nil, nil, nil, nil, e
	}
	captions := []domain.Row{}
	for _, r := range snap.Captions {
		if asRow(r["sourceAnchor"])["usageId"] == usage {
			captions = append(captions, sqlDetachRow(r))
		}
	}
	sort.Slice(captions, func(i, j int) bool { return domain.String(captions[i], "id") < domain.String(captions[j], "id") })
	if len(captions) > 0 {
		for _, r := range snap.Tracks {
			if r["kind"] == "caption" && r["locked"] == true {
				return nil, nil, nil, nil, nil, domain.E("track_locked", "关联字幕轨道已锁定，不能迁移字幕来源")
			}
		}
	}
	return clip, track, take, asset, captions, nil
}
func (s *Store) ClipAudioDetachCheck(ctx context.Context, p Principal, project, branch, usage string) (domain.Row, error) {
	for _, id := range []string{project, branch, usage} {
		if !domain.ValidID(id) {
			return nil, domain.E("invalid_argument", "需要完整的项目、方案和片段身份")
		}
	}
	snap, e := s.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return nil, e
	}
	clip, track, take, asset, captions, e := detachSnapshotRows(snap, usage)
	if e != nil {
		return nil, e
	}
	audio, e := probeClipAudioDetach(ctx, p, asset, clip)
	if e != nil {
		return nil, e
	}
	fresh, e := s.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return nil, e
	}
	c2, t2, take2, a2, caps2, e := detachSnapshotRows(fresh, usage)
	if e != nil {
		return nil, e
	}
	if !reflect.DeepEqual([]any{clip, track, take, asset, captions}, []any{c2, t2, take2, a2, caps2}) {
		return nil, domain.E("audio_detach_changed", "片段或关联字幕已变化，请重新检查")
	}
	revisions := []domain.Row{}
	for _, c := range captions {
		revisions = append(revisions, domain.Row{"captionId": c["id"], "revision": c["revision"]})
	}
	return domain.Row{"schemaVersion": 1, "type": "clip.audio.detach.check", "workspaceId": p.WorkspaceID, "projectId": project, "branchId": branch, "actorId": p.UserID, "usageId": usage, "entityId": clip["entity_id"], "takeId": take["id"], "assetId": asset["id"], "trackId": track["id"], "timelineId": clip["timeline_id"], "usageRevision": clip["revision"], "trackRevision": track["revision"], "captionRevisions": revisions, "originalVolume": clip["volume"], "sourceSHA256": asset["sha256"], "sourceSize": asset["size"], "newTrackMuted": track["muted"], "audio": domain.Row{"streamIndex": audio.Index, "sampleRate": audio.SampleRate, "channels": audio.Channels}, "startTick": clip["start_tick"], "sourceInTick": clip["source_in_tick"], "durationTick": clip["duration_tick"], "timebase": clip["timebase"], "sourceTimebase": clip["source_timebase"], "playbackRate": clip["playback_rate"], "checkedAt": time.Now().UTC().Format(time.RFC3339Nano)}, nil
}
func (s *Store) ClipAudioDetachCommandReceipt(ctx context.Context, p Principal, project, branch, usage, id string) (domain.Row, error) {
	for _, v := range []string{project, branch, usage, id} {
		if !domain.ValidID(v) {
			return nil, domain.E("invalid_argument", "需要完整的项目、方案、片段和原提交身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type='clip.audio.detach' AND payload->>'usageId'=$6`, id, p.WorkspaceID, project, branch, p.UserID, usage).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "尚未查到原提交回执；保留原提交身份，仅继续核验，不重复分离")
	}
	if e != nil {
		return nil, e
	}
	var result domain.Result
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	if result.CommandID != id || result.BranchID != branch {
		return nil, domain.E("receipt_invalid", "原提交身份不一致")
	}
	var video, audio, track domain.Row
	captionIDs := []string{}
	for _, c := range result.Changes {
		switch {
		case c.ResourceType == "clip" && c.ResourceID == usage && c.Before != nil && c.After != nil:
			if video != nil {
				return nil, domain.E("receipt_invalid", "重复的原片段结果")
			}
			video = c.Before
		case c.ResourceType == "clip" && c.Before == nil && c.After != nil:
			if audio != nil {
				return nil, domain.E("receipt_invalid", "重复的新片段结果")
			}
			audio = c.After
		case c.ResourceType == "track" && c.Before == nil && c.After != nil:
			if track != nil {
				return nil, domain.E("receipt_invalid", "重复的新音轨结果")
			}
			track = c.After
		case c.ResourceType == "caption":
			captionIDs = append(captionIDs, c.ResourceID)
		default:
			return nil, domain.E("receipt_invalid", "原分离回执包含未知修改")
		}
	}
	if video == nil || audio == nil || track == nil || audio["track_id"] != track["id"] || track["kind"] != "audio" {
		return nil, domain.E("receipt_invalid", "原分离回执缺少片段或音轨")
	}
	sort.Strings(captionIDs)
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	return domain.Row{"schemaVersion": 1, "type": "clip.audio.detach", "commandId": id, "workspaceId": p.WorkspaceID, "projectId": project, "branchId": branch, "actorId": p.UserID, "usageId": usage, "audioUsageId": audio["id"], "audioTrackId": track["id"], "originalVolume": video["volume"], "captionIds": captionIDs, "result": result}, nil
}
