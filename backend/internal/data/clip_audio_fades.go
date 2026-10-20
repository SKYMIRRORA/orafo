package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type ClipAudioFadesProbe func(context.Context, Principal, domain.Row, domain.Row) (domain.RenderStream, error)
type clipAudioFadesProbeKey struct{}

func WithClipAudioFadesProbe(ctx context.Context, p ClipAudioFadesProbe) context.Context {
	return context.WithValue(ctx, clipAudioFadesProbeKey{}, p)
}
func probeClipAudioFades(ctx context.Context, p Principal, asset, clip domain.Row) (domain.RenderStream, error) {
	f, ok := ctx.Value(clipAudioFadesProbeKey{}).(ClipAudioFadesProbe)
	if !ok || f == nil {
		return domain.RenderStream{}, domain.E("audio_fades_probe_required", "保存前需要核验真实原件音轨")
	}
	return f(ctx, p, asset, clip)
}
func audioFadesValue(v *domain.ClipAudioFades) any {
	if v == nil {
		return nil
	}
	return domain.DecodeRow(v)
}
func validateAudioFadesRow(row, track domain.Row) error {
	v, e := domain.ClipAudioFadesFrom(row["audio_fades"])
	if e != nil {
		return e
	}
	return domain.ValidateClipAudioFadesUse(v, domain.String(row, "kind"), domain.String(track, "kind"), timelineTick(row, "duration_tick"), timelineTick(row, "timebase"), timelineTick(row, "source_timebase"))
}
func (x *commandTx) validateClipAudioFades(row domain.Row) error {
	if row["audio_fades"] == nil {
		return nil
	}
	track, e := x.timelineTrack(domain.String(row, "track_id"), false)
	if e != nil {
		return e
	}
	return validateAudioFadesRow(row, track)
}
func (x *commandTx) probeAudioFadesUse(row domain.Row) error {
	take, e := x.load("take", domain.String(row, "take_id"), false)
	if e != nil {
		return e
	}
	if take["entity_id"] != row["entity_id"] {
		return domain.E("scope_mismatch", "素材版本不属于此片段")
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	_, e = probeClipAudioFades(x.ctx, x.p, asset, row)
	return e
}
func (x *commandTx) setClipAudioFades() error {
	r, e := payload(x.c, "usageId", "audioFades")
	if e != nil {
		return e
	}
	value, ok := r["audioFades"]
	if !ok {
		return domain.E("invalid_audio_fades", "必须明确提交淡入淡出或 null")
	}
	before, e := x.load("clip", domain.String(r, "usageId"), true)
	if e != nil {
		return e
	}
	if e = x.checkUsage(before); e != nil {
		return e
	}
	track, e := x.timelineTrack(domain.String(before, "track_id"), true)
	if e != nil {
		return e
	}
	if track["locked"] == true {
		return domain.E("track_locked", "音轨已锁定，请先明确解锁")
	}
	if before["kind"] != "media" || track["kind"] != "audio" {
		return domain.E("audio_fades_unsupported", "淡入淡出只用于独立音轨上的媒体片段")
	}
	v, e := domain.NewClipAudioFades(value, timelineTick(before, "duration_tick"))
	if e != nil {
		return e
	}
	after := cloneTimelineRow(before)
	after["audio_fades"] = audioFadesValue(v)
	if e = validateAudioFadesRow(after, track); e != nil {
		return e
	}
	old, e := domain.ClipAudioFadesFrom(before["audio_fades"])
	if e != nil {
		return e
	}
	if reflect.DeepEqual(old, v) {
		return domain.E("no_change", "淡入淡出没有变化")
	}
	if v != nil {
		if e = x.probeAudioFadesUse(after); e != nil {
			return e
		}
	}
	return x.update("clip", before, domain.Row{"audio_fades": audioFadesValue(v)})
}

// Existing clients may omit the field but cannot bypass crop/rate semantics by
// replacing timing or by supplying a different full envelope on an old usage.
func (x *commandTx) guardAudioFadesUpsert(old, effective domain.Row, explicit bool) error {
	if old != nil {
		a, e := domain.ClipAudioFadesFrom(old["audio_fades"])
		if e != nil {
			return e
		}
		b, e := domain.ClipAudioFadesFrom(effective["audio_fades"])
		if e != nil {
			return e
		}
		if explicit && !reflect.DeepEqual(a, b) {
			return domain.E("audio_fades_command_required", "请使用淡入淡出设置保存或清除现有片段包络")
		}
		if a != nil {
			if e = x.checkUsage(old); e != nil {
				return e
			}
			for _, key := range []string{"source_in_tick", "duration_tick"} {
				if domain.Number(old, key) != domain.Number(effective, key) {
					return domain.E("audio_fades_edit_required", "带淡入淡出的片段请使用修剪或滑移操作；变速前先清除淡入淡出")
				}
			}
			ar, e := rateRat(domain.DecodeRow(old["playback_rate"]))
			if e != nil {
				return e
			}
			br, e := rateRat(domain.DecodeRow(effective["playback_rate"]))
			if e != nil {
				return e
			}
			if ar.Cmp(br) != 0 {
				return domain.E("audio_fades_retime_required", "先清除淡入淡出，变速后重新设置")
			}
		}
	}
	return x.validateClipAudioFades(effective)
}
func (x *commandTx) guardClipAudioFadesUndo(id string, changes []domain.Change) error {
	if len(changes) != 1 || changes[0].ResourceType != "clip" || changes[0].Before == nil || changes[0].After == nil || !reflect.DeepEqual(changes[0].Fields, []string{"audio_fades"}) {
		return domain.E("undo_conflict", "原淡入淡出记录不完整")
	}
	usage := changes[0].ResourceID
	current, e := x.load("clip", usage, false)
	if e != nil {
		return e
	}
	if e = x.checkUsage(current); e != nil {
		return e
	}
	if e = x.assertTrackUnlocked(domain.String(current, "track_id")); e != nil {
		return e
	}
	var revision int64
	if e = x.tx.QueryRow(x.ctx, `SELECT (result->>'projectRevision')::bigint FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, id, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID).Scan(&revision); e != nil {
		return e
	}
	if revision <= 0 {
		return domain.E("undo_conflict", "原操作缺少可核对的写入顺序")
	}
	var later bool
	// Duration is part of the retained window even when a right trim leaves
	// the envelope JSON byte-identical. A clear followed by a faster rate must
	// not restore a shorter prefix of the old envelope just because it fits.
	// Take replacement (and its inverse) preserves programme duration and may
	// change source rate as an explicit source mapping; it does not retime the
	// local envelope. Moves, gain and slip are likewise independent.
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(
 SELECT 1 FROM commands c CROSS JOIN LATERAL jsonb_array_elements(c.changes) change
 WHERE c.workspace_id=$1 AND c.project_id=$2 AND c.branch_id=$3
 AND (c.result->>'projectRevision')::bigint>$4
 AND change->>'resourceType'='clip' AND change->>'resourceId'=$5
 AND (change->'fields' ? 'audio_fades' OR change->'fields' ? '*'
 OR (change->'before'->'duration_tick') IS DISTINCT FROM (change->'after'->'duration_tick')
 OR (change->'fields' ? 'playback_rate'
 AND (change->'before'->'playback_rate'->>'numerator')::numeric*(change->'after'->'playback_rate'->>'denominator')::numeric
 IS DISTINCT FROM (change->'after'->'playback_rate'->>'numerator')::numeric*(change->'before'->'playback_rate'->>'denominator')::numeric
 AND c.type<>'clip.replaceTake'
 AND NOT (c.type='command.undo' AND EXISTS(SELECT 1 FROM commands original
 WHERE original.id::text=c.payload->>'commandId' AND original.workspace_id=c.workspace_id
 AND original.project_id=c.project_id AND original.branch_id=c.branch_id AND original.type='clip.replaceTake')))))`, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, revision, usage).Scan(&later); e != nil {
		return e
	}
	if later {
		return domain.E("undo_conflict", "淡入淡出或片段时长、速度已有后续修改，不能覆盖后来的包络")
	}
	restored := cloneTimelineRow(current)
	restored["audio_fades"] = changes[0].Before["audio_fades"]
	if e = x.validateClipAudioFades(restored); e != nil {
		return domain.E("undo_conflict", "片段范围已变化，不能恢复原淡入淡出")
	}
	return nil
}
func validateArchiveClipAudioFades(snap domain.Snapshot) error {
	tracks := map[string]domain.Row{}
	for _, r := range snap.Tracks {
		tracks[domain.String(r, "id")] = sqlDetachRow(r)
	}
	for _, r := range snap.Clips {
		if e := validateAudioFadesRow(sqlDetachRow(r), tracks[domain.String(r, "trackId")]); e != nil {
			return e
		}
	}
	return nil
}

// An older duration/rate operation cannot silently resize an envelope authored
// after that operation. Inverting an original enveloped trim remains valid.
func (x *commandTx) guardAudioFadesTimingUndo(kind string, changes []domain.Change) error {
	for _, c := range changes {
		if c.ResourceType != "clip" || c.Before == nil || c.After == nil {
			continue
		}
		changedDuration := domain.Number(c.Before, "duration_tick") != domain.Number(c.After, "duration_tick")
		if kind != "clip.rate.set" && !changedDuration {
			continue
		}
		current, e := x.load("clip", c.ResourceID, false)
		if e != nil {
			return e
		}
		if current["audio_fades"] != nil && (kind == "clip.rate.set" || c.After["audio_fades"] == nil) {
			return domain.E("undo_conflict", "片段已有淡入淡出；请先清除，撤销时间修改后再重新设置")
		}
	}
	return nil
}
func audioFadesSnapshotRows(snap domain.Snapshot, usage string) (domain.Row, domain.Row, domain.Row, domain.Row, error) {
	var clip, track, take, asset domain.Row
	for _, r := range snap.Clips {
		if r["id"] == usage {
			clip = sqlDetachRow(r)
		}
	}
	if clip == nil {
		return nil, nil, nil, nil, domain.E("not_found", "片段不存在")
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
	if track == nil || take == nil || take["entity_id"] != clip["entity_id"] || clip["kind"] != "media" || track["kind"] != "audio" {
		return nil, nil, nil, nil, domain.E("audio_fades_unsupported", "淡入淡出只用于有真实来源的独立音频片段")
	}
	for _, r := range snap.Assets {
		if r["id"] == take["asset_id"] {
			asset = sqlDetachRow(r)
		}
	}
	if asset == nil {
		return nil, nil, nil, nil, domain.E("asset_missing", "片段原件不存在")
	}
	if track["locked"] == true {
		return nil, nil, nil, nil, domain.E("track_locked", "音轨已锁定，请先明确解锁")
	}
	if e := validateAudioFadesRow(clip, track); e != nil {
		return nil, nil, nil, nil, e
	}
	return clip, track, take, asset, nil
}
func (s *Store) ClipAudioFadesCheck(ctx context.Context, p Principal, project, branch, usage string) (domain.Row, error) {
	for _, id := range []string{project, branch, usage} {
		if !domain.ValidID(id) {
			return nil, domain.E("invalid_argument", "需要完整的项目、方案和片段身份")
		}
	}
	snap, e := s.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return nil, e
	}
	clip, track, take, asset, e := audioFadesSnapshotRows(snap, usage)
	if e != nil {
		return nil, e
	}
	audio, e := probeClipAudioFades(ctx, p, asset, clip)
	if e != nil {
		return nil, e
	}
	fresh, e := s.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return nil, e
	}
	c2, t2, take2, a2, e := audioFadesSnapshotRows(fresh, usage)
	if e != nil {
		return nil, e
	}
	if !reflect.DeepEqual([]any{clip, track, take, asset}, []any{c2, t2, take2, a2}) {
		return nil, domain.E("audio_fades_changed", "片段或音轨已变化，请重新检查")
	}
	v, e := domain.ClipAudioFadesFrom(clip["audio_fades"])
	if e != nil {
		return nil, e
	}
	return domain.Row{"schemaVersion": 1, "workspaceId": p.WorkspaceID, "projectId": project, "branchId": branch, "usageId": usage, "entityId": clip["entity_id"], "takeId": take["id"], "assetId": asset["id"], "trackId": track["id"], "usageRevision": clip["revision"], "trackRevision": track["revision"], "startTick": clip["start_tick"], "sourceInTick": clip["source_in_tick"], "durationTick": clip["duration_tick"], "timebase": clip["timebase"], "sourceTimebase": clip["source_timebase"], "playbackRate": clip["playback_rate"], "volume": clip["volume"], "trackMuted": track["muted"], "audioFades": audioFadesValue(v), "sourceSHA256": asset["sha256"], "sourceSize": asset["size"], "audio": domain.Row{"streamIndex": audio.Index, "sampleRate": audio.SampleRate, "channels": audio.Channels}}, nil
}
func (s *Store) ClipAudioFadesCommandReceipt(ctx context.Context, p Principal, project, branch, usage, id string) (domain.Row, error) {
	for _, v := range []string{project, branch, usage, id} {
		if !domain.ValidID(v) {
			return nil, domain.E("invalid_argument", "需要完整的项目、方案、片段和原提交身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type='clip.audio.fades.set' AND payload->>'usageId'=$6`, id, p.WorkspaceID, project, branch, p.UserID, usage).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "尚未查到原提交回执；保留原提交身份，仅继续核验")
	}
	if e != nil {
		return nil, e
	}
	var result domain.Result
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	if result.CommandID != id || result.BranchID != branch || len(result.Changes) != 1 {
		return nil, domain.E("receipt_invalid", "原淡入淡出回执身份不一致")
	}
	c := result.Changes[0]
	if c.ResourceType != "clip" || c.ResourceID != usage || c.Before == nil || c.After == nil || !reflect.DeepEqual(c.Fields, []string{"audio_fades"}) {
		return nil, domain.E("receipt_invalid", "原回执修改范围不一致")
	}
	v, e := domain.ClipAudioFadesFrom(c.After["audio_fades"])
	if e != nil {
		return nil, e
	}
	duration, e := exactTick(c.After, "duration_tick")
	if e != nil {
		return nil, e
	}
	if _, e = domain.ResolveClipAudioFadesSamples(v, duration); e != nil {
		return nil, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	return domain.Row{"schemaVersion": 1, "commandId": id, "type": "clip.audio.fades.set", "workspaceId": p.WorkspaceID, "projectId": project, "branchId": branch, "actorId": p.UserID, "usageId": usage, "durationTick": duration, "audioFades": audioFadesValue(v), "result": result}, nil
}
