package data

import (
	"encoding/json"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strings"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

func cloneTimelineRow(row domain.Row) domain.Row {
	b, _ := json.Marshal(row)
	out := domain.Row{}
	_ = json.Unmarshal(b, &out)
	return out
}
func timelineTick(row domain.Row, key string) int64 { return int64(domain.Number(row, key)) }
func timelineEnd(row domain.Row) int64 {
	return timelineTick(row, "start_tick") + timelineTick(row, "duration_tick")
}
func (x *commandTx) timelineNewID(source string) string {
	return uuid.NewSHA1(uuid.MustParse(x.c.CommandID), []byte("timeline:"+source)).String()
}
func (x *commandTx) checkUsage(row domain.Row) error {
	if x.film != nil && x.film.collect {
		id := domain.String(row, "id")
		if !containsFilmID(x.c.Scope.UsageIDs, id) {
			x.c.Scope.UsageIDs = append(x.c.Scope.UsageIDs, id)
		}
		x.film.read("clip", row)
	}
	if err := x.scoped(domain.String(row, "entity_id")); err != nil {
		return err
	}
	for _, id := range x.c.Scope.UsageIDs {
		if id == domain.String(row, "id") {
			return nil
		}
	}
	return domain.E("scope_mismatch", "受影响的使用位置不在冻结 scope.usageIds 中")
}
func exactSourceAt(row domain.Row, tick int64) (int64, error) {
	ratio, err := rateRat(domain.DecodeRow(row["playback_rate"]))
	if err != nil {
		return 0, err
	}
	delta := new(big.Rat).Mul(new(big.Rat).SetInt64(tick-timelineTick(row, "start_tick")), ratio)
	source := new(big.Rat).Add(new(big.Rat).SetInt64(timelineTick(row, "source_in_tick")), delta)
	if !source.IsInt() || !source.Num().IsInt64() {
		return 0, domain.E("source_precision", "此切点无法精确表示为源 tick，请调整切点或播放速度")
	}
	if source.Sign() < 0 {
		return 0, domain.E("source_range_exceeded", "剪辑入点不能早于源素材开头")
	}
	return source.Num().Int64(), nil
}
func trimTimelineRow(row domain.Row, start, end int64) (domain.Row, error) {
	if start < 0 || end <= start {
		return nil, domain.E("invalid_argument", "修剪需要有效的起止时间")
	}
	source, err := exactSourceAt(row, start)
	if err != nil {
		return nil, err
	}
	out := cloneTimelineRow(row)
	if row["picture_motion"] != nil {
		motion, e := domain.ClipPictureMotionFrom(row["picture_motion"])
		if e != nil {
			return nil, e
		}
		motion, e = domain.TrimClipPictureMotion(motion, timelineTick(row, "duration_tick"), start-timelineTick(row, "start_tick"), end-start)
		if e != nil {
			return nil, e
		}
		out["picture_motion"] = pictureMotionValue(motion)
	}
	if row["audio_fades"] != nil {
		fades, e := domain.ClipAudioFadesFrom(row["audio_fades"])
		if e != nil {
			return nil, e
		}
		fades, e = domain.CropClipAudioFades(fades, timelineTick(row, "duration_tick"), start-timelineTick(row, "start_tick"), end-start)
		if e != nil {
			return nil, e
		}
		out["audio_fades"] = audioFadesValue(fades)
	}
	out["start_tick"] = float64(start)
	out["duration_tick"] = float64(end - start)
	out["source_in_tick"] = float64(source)
	return out, nil
}
func (x *commandTx) timelineTrack(id string, expected bool) (domain.Row, error) {
	row, err := x.load("track", id, expected)
	if err != nil {
		return nil, err
	}
	if row["timeline_id"] != x.project["timeline_id"] {
		return nil, domain.E("scope_mismatch", "轨道不属于当前时间线")
	}
	return row, nil
}
func (x *commandTx) assertTrackUnlocked(id string) error {
	track, err := x.timelineTrack(id, false)
	if err != nil {
		return err
	}
	if track["locked"] == true {
		return domain.E("track_locked", "轨道已锁定，请先明确解锁")
	}
	return nil
}
func (x *commandTx) validateTimelineClip(row domain.Row, track domain.Row) error {
	if e := validateAudioFadesRow(row, track); e != nil {
		return e
	}
	if e := x.validateClipVisual(row); e != nil {
		return e
	}
	if e := x.validateClipPictureMotion(row); e != nil {
		return e
	}
	for _, field := range []string{"start_tick", "source_in_tick", "duration_tick"} {
		if _, err := exactTick(row, field); err != nil {
			return err
		}
	}
	if timelineTick(row, "duration_tick") <= 0 || timelineEnd(row) > 9007199254740991 {
		return domain.E("invalid_argument", "片段时间范围无效")
	}
	if domain.Number(row, "timebase") != 1000 || domain.Number(row, "source_timebase") != 1000 {
		return domain.E("unsupported_timebase", "当前服务使用每秒1000 tick，请先明确换算")
	}
	volume := domain.Number(row, "volume")
	if math.IsNaN(volume) || math.IsInf(volume, 0) || volume < 0 || volume > 4 {
		return domain.E("invalid_argument", "音量必须在0至4之间")
	}
	if _, err := rateRat(domain.DecodeRow(row["playback_rate"])); err != nil {
		return err
	}
	if _, err := x.load("entity", domain.String(row, "entity_id"), false); err != nil {
		return err
	}
	if domain.String(track, "kind") == "caption" {
		return domain.E("track_media_mismatch", "字幕轨道不能放置媒体或占位片段")
	}
	if row["kind"] == "placeholder" {
		if row["take_id"] != nil && row["take_id"] != "" {
			return domain.E("invalid_argument", "占位片段不能携带伪造Take")
		}
		return nil
	}
	if row["kind"] != "media" {
		return domain.E("invalid_argument", "片段类型无效")
	}
	take, err := x.load("take", domain.String(row, "take_id"), false)
	if err != nil {
		return err
	}
	if take["entity_id"] != row["entity_id"] {
		return domain.E("scope_mismatch", "素材版本不属于此片段的对象")
	}
	asset, err := x.load("asset", domain.String(take, "asset_id"), false)
	if err != nil {
		return err
	}
	mime := domain.String(asset, "mime_type")
	kind := domain.String(track, "kind")
	if (kind == "video" && !strings.HasPrefix(mime, "video/") && !strings.HasPrefix(mime, "image/")) || (kind == "audio" && !strings.HasPrefix(mime, "audio/") && !strings.HasPrefix(mime, "video/")) || kind == "caption" {
		return domain.E("track_media_mismatch", "素材类型与目标轨道不兼容")
	}
	return x.sourceBounds(domain.String(row, "take_id"), timelineTick(row, "source_in_tick"), timelineTick(row, "duration_tick"), domain.DecodeRow(row["playback_rate"]))
}
func (x *commandTx) incomingTimelineClip(value any) (domain.Row, error) {
	fields := map[string]bool{}
	for _, key := range []string{"id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate", "volume", "visual", "audioFades", "pictureMotion"} {
		fields[key] = true
	}
	input, ok := value.(map[string]any)
	if !ok {
		return nil, domain.E("invalid_argument", "插入和覆盖需要完整clip对象")
	}
	for key := range input {
		if !fields[key] {
			return nil, domain.E("invalid_argument", "未知clip字段 "+key)
		}
	}
	row := domain.Row{}
	for key, value := range input {
		row[snake(key)] = value
	}
	if !domain.ValidID(domain.String(row, "id")) {
		return nil, domain.E("invalid_argument", "插入片段需要新的稳定usage ID")
	}
	if id := domain.String(row, "timeline_id"); id != "" && id != domain.String(x.project, "timeline_id") {
		return nil, domain.E("scope_mismatch", "插入片段不属于当前时间线")
	}
	row["timeline_id"] = x.project["timeline_id"]
	defaults := domain.Row{"source_in_tick": float64(0), "timebase": float64(1000), "source_timebase": float64(1000), "playback_rate": domain.Row{"numerator": 1, "denominator": 1}, "volume": float64(1)}
	for key, value := range defaults {
		if _, ok := row[key]; !ok {
			row[key] = value
		}
	}
	if row["kind"] == "placeholder" {
		if row["take_id"] != nil && row["take_id"] != "" {
			return nil, domain.E("invalid_argument", "占位片段不能携带素材版本")
		}
		row["take_id"] = nil
	}
	if value, present := row["audio_fades"]; present {
		fades, e := domain.ClipAudioFadesFrom(value)
		if e != nil {
			return nil, e
		}
		row["audio_fades"] = audioFadesValue(fades)
	}
	return row, nil
}

// Plans against current rows inside the aggregate lock, then records all writes in one command.
func (x *commandTx) timelineEdit() error {
	input, err := payload(x.c, "operation", "usageId", "atTick", "startTick", "endTick", "sourceInTick", "trackId", "trackIds", "clip")
	if err != nil {
		return err
	}
	operation := domain.String(input, "operation")
	allowed := map[string][]string{"split": {"usageId", "atTick"}, "trim": {"usageId", "startTick", "endTick"}, "slip": {"usageId", "sourceInTick"}, "move": {"usageId", "startTick", "trackId"}, "delete": {"usageId"}, "rippleDelete": {"startTick", "endTick", "trackIds"}, "insert": {"clip"}, "overwrite": {"clip"}}
	keys, ok := allowed[operation]
	if !ok {
		return domain.E("unsupported_operation", "未知时间线编辑操作")
	}
	keySet := map[string]bool{"operation": true}
	for _, key := range keys {
		keySet[key] = true
	}
	for key := range input {
		if !keySet[key] {
			return domain.E("invalid_argument", "此编辑操作不接受字段 "+key)
		}
	}
	existing, err := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM clips c WHERE project_id=$1 AND timeline_id=$2 ORDER BY start_tick,id FOR UPDATE`, x.c.ProjectID, x.project["timeline_id"])
	if err != nil {
		return err
	}
	old := map[string]domain.Row{}
	next := map[string]domain.Row{}
	for _, row := range existing {
		old[domain.String(row, "id")] = row
		next[domain.String(row, "id")] = cloneTimelineRow(row)
	}
	touchedTracks := map[string]bool{}
	var target domain.Row
	if id := domain.String(input, "usageId"); id != "" {
		target = old[id]
		if target == nil {
			return domain.E("not_found", "片段使用位置不存在")
		}
		touchedTracks[domain.String(target, "track_id")] = true
	}
	needTarget := operation == "split" || operation == "trim" || operation == "slip" || operation == "move" || operation == "delete"
	if target != nil && target["kind"] == "graphic" && operation != "delete" {
		return domain.E("graphic_edit_required", "请从动态包装中调整开始方式、偏移与保持时长")
	}
	if needTarget && target == nil {
		return domain.E("invalid_argument", "操作需要usageId")
	}
	getTick := func(key string) (int64, error) { return exactTick(input, key) }
	switch operation {
	case "split":
		at, e := getTick("atTick")
		if e != nil {
			return e
		}
		if at <= timelineTick(target, "start_tick") || at >= timelineEnd(target) {
			return domain.E("invalid_argument", "拆分点必须在片段内部")
		}
		left, e := trimTimelineRow(target, timelineTick(target, "start_tick"), at)
		if e != nil {
			return e
		}
		right, e := trimTimelineRow(target, at, timelineEnd(target))
		if e != nil {
			return e
		}
		right["id"] = x.timelineNewID(domain.String(target, "id"))
		delete(right, "revision")
		next[domain.String(left, "id")] = left
		next[domain.String(right, "id")] = right
	case "trim":
		start, e := getTick("startTick")
		if e != nil {
			return e
		}
		end, e := getTick("endTick")
		if e != nil {
			return e
		}
		trimmed, e := trimTimelineRow(target, start, end)
		if e != nil {
			return e
		}
		next[domain.String(target, "id")] = trimmed
	case "slip":
		source, e := getTick("sourceInTick")
		if e != nil {
			return e
		}
		next[domain.String(target, "id")]["source_in_tick"] = float64(source)
	case "move":
		start, e := getTick("startTick")
		if e != nil {
			return e
		}
		row := next[domain.String(target, "id")]
		row["start_tick"] = float64(start)
		if track := domain.String(input, "trackId"); track != "" {
			row["track_id"] = track
			touchedTracks[track] = true
		}
	case "delete":
		delete(next, domain.String(target, "id"))
	case "rippleDelete":
		start, e := getTick("startTick")
		if e != nil {
			return e
		}
		end, e := getTick("endTick")
		if e != nil {
			return e
		}
		if end <= start {
			return domain.E("invalid_argument", "波纹删除需要非空范围")
		}
		ids, ok := input["trackIds"].([]any)
		if !ok || len(ids) == 0 || len(ids) > 100 {
			return domain.E("invalid_argument", "请明确波纹影响的轨道")
		}
		for _, id := range ids {
			track, ok := id.(string)
			if !ok || !domain.ValidID(track) {
				return domain.E("invalid_argument", "轨道ID无效")
			}
			touchedTracks[track] = true
		}
		for id, row := range old {
			if row["kind"] == "graphic" {
				continue
			}
			if !touchedTracks[domain.String(row, "track_id")] || timelineEnd(row) <= start {
				continue
			}
			begin, finish := timelineTick(row, "start_tick"), timelineEnd(row)
			if begin >= end {
				next[id]["start_tick"] = float64(begin - (end - start))
				continue
			}
			delete(next, id)
			if begin < start {
				left, e := trimTimelineRow(row, begin, start)
				if e != nil {
					return e
				}
				next[id] = left
			}
			if finish > end {
				right, e := trimTimelineRow(row, end, finish)
				if e != nil {
					return e
				}
				right["start_tick"] = float64(start)
				if begin < start {
					right["id"] = x.timelineNewID(id)
					delete(right, "revision")
				}
				next[domain.String(right, "id")] = right
			}
		}
	case "insert", "overwrite":
		incoming, e := x.incomingTimelineClip(input["clip"])
		if e != nil {
			return e
		}
		id := domain.String(incoming, "id")
		if old[id] != nil {
			return domain.E("idempotency_conflict", "新片段usage ID已存在")
		}
		track := domain.String(incoming, "track_id")
		touchedTracks[track] = true
		start, finish := timelineTick(incoming, "start_tick"), timelineEnd(incoming)
		for id, row := range old {
			if row["kind"] == "graphic" {
				continue
			}
			if domain.String(row, "track_id") != track || timelineEnd(row) <= start {
				continue
			}
			begin, end := timelineTick(row, "start_tick"), timelineEnd(row)
			if operation == "insert" {
				if begin >= start {
					next[id]["start_tick"] = float64(begin + timelineTick(incoming, "duration_tick"))
					continue
				}
				left, e := trimTimelineRow(row, begin, start)
				if e != nil {
					return e
				}
				right, e := trimTimelineRow(row, start, end)
				if e != nil {
					return e
				}
				right["id"] = x.timelineNewID(id)
				right["start_tick"] = float64(start + timelineTick(incoming, "duration_tick"))
				delete(right, "revision")
				next[id] = left
				next[domain.String(right, "id")] = right
			} else {
				if begin >= finish {
					continue
				}
				delete(next, id)
				if begin < start {
					left, e := trimTimelineRow(row, begin, start)
					if e != nil {
						return e
					}
					next[id] = left
				}
				if end > finish {
					right, e := trimTimelineRow(row, finish, end)
					if e != nil {
						return e
					}
					if begin < start {
						right["id"] = x.timelineNewID(id)
						delete(right, "revision")
					}
					next[domain.String(right, "id")] = right
				}
			}
		}
		next[id] = incoming
	}
	tracks := map[string]domain.Row{}
	for id := range touchedTracks {
		track, e := x.timelineTrack(id, true)
		if e != nil {
			return e
		}
		if track["locked"] == true {
			return domain.E("track_locked", "操作涉及已锁定轨道")
		}
		tracks[id] = track
	}
	changed := map[string]bool{}
	for id, before := range old {
		after := next[id]
		if !reflect.DeepEqual(before, after) {
			changed[id] = true
			if e := x.checkUsage(before); e != nil {
				return e
			}
			if _, e := x.load("clip", id, true); e != nil {
				return e
			}
		}
	}
	for id, after := range next {
		if old[id] == nil {
			changed[id] = true
			if e := x.scoped(domain.String(after, "entity_id")); e != nil {
				return e
			}
		}
		if changed[id] {
			track := tracks[domain.String(after, "track_id")]
			if track == nil {
				return domain.E("scope_mismatch", "修改越过指定轨道")
			}
			if e := x.validateTimelineClip(after, track); e != nil {
				return e
			}
		}
	}
	// Existing overlaps on unrelated usages are not repaired implicitly; new/changed intersections fail.
	byTrack := map[string][]domain.Row{}
	for _, row := range next {
		if row["kind"] == "graphic" {
			continue
		}
		byTrack[domain.String(row, "track_id")] = append(byTrack[domain.String(row, "track_id")], row)
	}
	for _, list := range byTrack {
		sort.Slice(list, func(i, j int) bool { return timelineTick(list[i], "start_tick") < timelineTick(list[j], "start_tick") })
		for i, a := range list {
			for _, b := range list[i+1:] {
				if timelineTick(b, "start_tick") >= timelineEnd(a) {
					break
				}
				if changed[domain.String(a, "id")] || changed[domain.String(b, "id")] {
					return &domain.Error{Code: "timeline_overlap", Message: "片段与相邻使用重叠，请改用插入或覆盖", Details: domain.Row{"usageIds": []string{domain.String(a, "id"), domain.String(b, "id")}}}
				}
			}
		}
	}
	ids := []string{}
	for id := range changed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		before, after := old[id], next[id]
		if after == nil {
			if e := x.remove("clip", before); e != nil {
				return e
			}
		} else if before == nil {
			if e := x.insert("clip", after); e != nil {
				return e
			}
		} else {
			patch := domain.Row{}
			for _, key := range []string{"start_tick", "source_in_tick", "duration_tick", "track_id", "playback_rate", "audio_fades", "picture_motion"} {
				if !reflect.DeepEqual(before[key], after[key]) {
					patch[key] = after[key]
				}
			}
			if len(patch) > 0 {
				if e := x.update("clip", before, patch); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
func (x *commandTx) updateTrack() error {
	input, err := payload(x.c, "id", "locked", "muted")
	if err != nil {
		return err
	}
	track, err := x.timelineTrack(domain.String(input, "id"), true)
	if err != nil {
		return err
	}
	patch := domain.Row{}
	for _, key := range []string{"locked", "muted"} {
		if value, exists := input[key]; exists {
			flag, ok := value.(bool)
			if !ok {
				return domain.E("invalid_argument", "轨道开关需为布尔值")
			}
			patch[key] = flag
		}
	}
	return x.update("track", track, patch)
}
func (x *commandTx) deleteCaption() error {
	input, err := payload(x.c, "id")
	if err != nil {
		return err
	}
	caption, err := x.load("caption", domain.String(input, "id"), true)
	if err != nil {
		return err
	}
	return x.remove("caption", caption)
}

// Field-safe undo must also respect protections added after the original edit.
func (x *commandTx) validateTimelineUndo() error {
	changed := map[string]bool{}
	removedTracks := map[string]domain.Row{}
	for _, change := range x.changes {
		if change.ResourceType == "track" && change.After == nil && change.Before != nil {
			removedTracks[change.ResourceID] = change.Before
		}
	}
	for _, change := range x.changes {
		if change.ResourceType != "clip" {
			continue
		}
		if change.After != nil && (change.Before == nil || change.Before["track_id"] != change.After["track_id"] || timelineTick(change.Before, "start_tick") != timelineTick(change.After, "start_tick") || timelineTick(change.Before, "duration_tick") != timelineTick(change.After, "duration_tick")) {
			changed[change.ResourceID] = true
		}
		for _, row := range []domain.Row{change.Before, change.After} {
			if row != nil {
				if removed := removedTracks[domain.String(row, "track_id")]; removed != nil {
					// Atomic undo may remove the track together with all its new
					// usages. Its captured current state still enforces locking.
					if removed["locked"] == true {
						return domain.E("track_locked", "轨道已锁定，不能撤销其中的片段")
					}
					continue
				}
				if err := x.assertTrackUnlocked(domain.String(row, "track_id")); err != nil {
					return err
				}
			}
		}
		if change.After != nil {
			track, err := x.timelineTrack(domain.String(change.After, "track_id"), false)
			if err != nil {
				return err
			}
			if err = x.validateTimelineClip(change.After, track); err != nil {
				return err
			}
		}
	}
	if len(changed) == 0 {
		return nil
	}
	clips, err := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM clips c WHERE project_id=$1 ORDER BY track_id,start_tick`, x.c.ProjectID)
	if err != nil {
		return err
	}
	for i, a := range clips {
		for _, b := range clips[i+1:] {
			if a["track_id"] != b["track_id"] {
				continue
			}
			if timelineTick(b, "start_tick") >= timelineEnd(a) {
				break
			}
			if changed[domain.String(a, "id")] || changed[domain.String(b, "id")] {
				return domain.E("undo_conflict", "原位置已有新的片段，撤销不能覆盖新的时间线编排")
			}
		}
	}
	return nil
}
