package data

import (
	"github.com/google/uuid"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

// Authoritative SQL rows, never accepted from an HTTP caller. Preview and the
// locked command compile this same pure input loaded from the database.
type paperExistingInput struct {
	Scope                                          domain.PaperExistingScope
	Source                                         domain.PaperExistingSource
	Document                                       domain.TranscriptDocument
	Clips, Tracks, Captions, Transcripts, Entities []domain.Row
}

func paperExistingPosition(r domain.Row) domain.PaperExistingPosition {
	end, _ := exactSourceAt(r, timelineEnd(r)) // validated exact before producing any effect
	return domain.PaperExistingPosition{UsageID: domain.String(r, "id"), TrackID: domain.String(r, "track_id"), StartTick: timelineTick(r, "start_tick"), EndTick: timelineEnd(r), SourceStartTick: timelineTick(r, "source_in_tick"), SourceEndTick: end}
}
func paperExistingUnitRate(r domain.Row) bool {
	rate := asRow(r["playback_rate"])
	return len(rate) == 2 && domain.Number(rate, "numerator") == 1 && domain.Number(rate, "denominator") == 1 && timelineTick(r, "timebase") == 1000 && timelineTick(r, "source_timebase") == 1000
}
func paperExistingRows(rr []domain.Row) (map[string]domain.Row, error) {
	m := map[string]domain.Row{}
	for _, r := range rr {
		id := domain.String(r, "id")
		if !domain.ValidProjectRecipeID(id) || m[id] != nil {
			return nil, domain.E("paper_existing_changed", "时间线身份无效或重复")
		}
		m[id] = cloneTimelineRow(r)
	}
	return m, nil
}
func paperExistingKeys[T any](m map[string]T) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
func paperExistingDuration(clips, captions map[string]domain.Row) int64 {
	var end int64
	for _, r := range clips {
		if e := timelineEnd(r); e > end {
			end = e
		}
	}
	// The existing render compiler derives program duration from usages. A
	// retained caption cannot silently extend it; that is checked separately.
	return end
}
func paperExistingError(code, message, id string) error {
	return &domain.Error{Code: code, Message: message, Details: domain.Row{"resourceId": id}}
}

func buildPaperExisting(in paperExistingInput, request domain.PaperExistingRequest) (domain.PaperExistingPreview, error) {
	var out domain.PaperExistingPreview
	if e := domain.ValidatePaperExistingRequest(request); e != nil {
		return out, e
	}
	r := domain.CanonicalPaperExistingRequest(request)
	if in.Scope.BranchID != r.BranchID || in.Scope.ProjectRevision < 1 || in.Scope.BranchRevision < 1 || in.Scope.TimelineRevision < 1 {
		return out, domain.E("scope_mismatch", "纸剪分支或版本无效")
	}
	for _, id := range []string{in.Scope.WorkspaceID, in.Scope.ActorID, in.Scope.ProjectID, in.Scope.BranchID, in.Scope.TimelineID} {
		if !domain.ValidProjectRecipeID(id) {
			return out, domain.E("scope_mismatch", "纸剪身份无效")
		}
	}
	clips, e := paperExistingRows(in.Clips)
	if e != nil {
		return out, e
	}
	tracks, e := paperExistingRows(in.Tracks)
	if e != nil {
		return out, e
	}
	caps, e := paperExistingRows(in.Captions)
	if e != nil {
		return out, e
	}
	transcripts, e := paperExistingRows(in.Transcripts)
	if e != nil {
		return out, e
	}
	entities, e := paperExistingRows(in.Entities)
	if e != nil {
		return out, e
	}
	for id, row := range clips {
		if timelineTick(row, "timebase") != 1000 || timelineTick(row, "source_timebase") != 1000 {
			return out, paperExistingError("paper_existing_unsupported", "首版候选节目要求全部使用为1000 ticks/s，不能隐式换算未选轨", id)
		}
		for _, key := range []string{"start_tick", "source_in_tick", "duration_tick"} {
			if _, e := exactTick(row, key); e != nil {
				return out, e
			}
		}
		if timelineTick(row, "duration_tick") <= 0 || timelineEnd(row) > 9007199254740991 {
			return out, domain.E("invalid_argument", "节目时间范围无效")
		}
		if _, e := exactSourceAt(row, timelineEnd(row)); e != nil {
			return out, paperExistingError("paper_existing_unsupported", "存在无法精确显示源尾的使用，请先核对播放速度", id)
		}
	}
	target := clips[r.TargetUsageID]
	if target == nil || domain.String(target, "kind") != "media" || !paperExistingUnitRate(target) {
		return out, domain.E("paper_existing_unsupported", "首版仅支持规范 1/1 速度、1000 ticks/s 的媒体使用")
	}
	if domain.String(target, "take_id") != in.Source.TakeID || domain.String(target, "entity_id") != in.Source.EntityID || r.TranscriptID != in.Source.TranscriptID || r.TranscriptRevision != in.Source.TranscriptRevision {
		return out, domain.E("paper_existing_source_changed", "所选使用与固定转录来源不一致")
	}
	if in.Source.Size < 1 || in.Source.DurationTick < 1 || len(in.Source.SHA256) != 64 || in.Source.TranscriptDigest == "" {
		return out, domain.E("paper_existing_source_changed", "固定原件事实不完整")
	}
	var segment *domain.TranscriptSegment
	for i := range in.Document.Segments {
		if in.Document.Segments[i].ID == r.SegmentID {
			if segment != nil {
				return out, domain.E("paper_existing_source_changed", "句段身份重复")
			}
			segment = &in.Document.Segments[i]
		}
	}
	if segment == nil || segment.Alignment != "human_checked" || segment.EndTick <= segment.StartTick {
		return out, domain.E("paper_existing_alignment_required", "请选择已人工核对时间的完整句段")
	}
	targetStart, sourceIn := timelineTick(target, "start_tick"), timelineTick(target, "source_in_tick")
	if segment.StartTick < sourceIn || segment.EndTick > sourceIn+timelineTick(target, "duration_tick") {
		return out, domain.E("paper_existing_partial_segment", "该使用没有完整包含所选句段；请先核对剪辑范围")
	}
	start, end := targetStart+segment.StartTick-sourceIn, targetStart+segment.EndTick-sourceIn
	delta := end - start
	selected := map[string]bool{}
	for _, id := range r.TrackIDs {
		if tracks[id] == nil {
			return out, domain.E("scope_mismatch", "指定轨道不在当前时间线")
		}
		selected[id] = true
	}
	if r.Mode == "ripple" && !selected[domain.String(target, "track_id")] {
		return out, domain.E("scope_mismatch", "收拢范围必须包含所选对白轨道")
	}
	decisions := map[string]string{}
	for _, c := range r.Companions {
		row := clips[c.UsageID]
		if row == nil || timelineEnd(row) <= start || timelineTick(row, "start_tick") >= end {
			return out, paperExistingError("paper_existing_companion_changed", "伴随使用已不在删句区间", c.UsageID)
		}
		if r.Mode == "ripple" && (selected[domain.String(row, "track_id")] != (c.Strategy == "follow-cut")) {
			return out, paperExistingError("paper_existing_companion_conflict", "波纹轨道必须跟随；未选轨道必须保持绝对位置", c.UsageID)
		}
		decisions[c.UsageID] = c.Strategy
	}
	for id, row := range clips {
		if id != r.TargetUsageID && timelineEnd(row) > start && timelineTick(row, "start_tick") < end && decisions[id] == "" {
			return out, paperExistingError("paper_existing_companion_required", "请明确此覆盖画面或声音是否跟随删句", id)
		}
	}
	plan := domain.PaperExistingPlan{Kind: "paper-edit-existing", SchemaVersion: 1, CompilerVersion: domain.PaperExistingCompiler, Scope: in.Scope, Request: r, Source: in.Source, Cut: domain.PaperExistingCut{SegmentID: segment.ID, Text: segment.Text, SourceStartTick: segment.StartTick, SourceEndTick: segment.EndTick, StartTick: start, EndTick: end, Timebase: 1000}, Effects: []domain.PaperExistingEffect{}, Changes: []domain.Change{}, Diagnostics: []domain.PaperExistingDiagnostic{}, RemovedTargetDurationTick: delta}
	plan.ProgramDurationBeforeTick = paperExistingDuration(clips, caps)
	next := map[string]domain.Row{}
	for id, row := range clips {
		next[id] = cloneTimelineRow(row)
	}
	pieces := map[string][]domain.Row{}
	changed := map[string]bool{}
	usedTracks := map[string]bool{}
	for _, id := range paperExistingKeys(clips) {
		row := clips[id]
		a, b := timelineTick(row, "start_tick"), timelineEnd(row)
		follow := id == r.TargetUsageID || decisions[id] == "follow-cut" || r.Mode == "ripple" && selected[domain.String(row, "track_id")]
		if !follow || b <= start {
			if decisions[id] != "" {
				plan.Effects = append(plan.Effects, domain.PaperExistingEffect{UsageID: id, EntityID: domain.String(row, "entity_id"), Label: domain.String(entities[domain.String(row, "entity_id")], "title"), Action: "keep", Reason: "companion", Before: paperExistingPosition(row), After: []domain.PaperExistingPosition{paperExistingPosition(row)}})
			}
			continue
		}
		if r.Mode == "gap" && a >= end {
			continue
		}
		if !paperExistingUnitRate(row) {
			return out, paperExistingError("paper_existing_unsupported", "受影响使用需要规范 1/1 速度和 1000 时间基准", id)
		}
		track := tracks[domain.String(row, "track_id")]
		if track == nil || track["locked"] == true {
			return out, paperExistingError("track_locked", "受影响轨道缺失或已锁定", domain.String(row, "track_id"))
		}
		usedTracks[domain.String(row, "track_id")] = true
		delete(next, id)
		var after []domain.Row
		if a >= end {
			n := cloneTimelineRow(row)
			n["start_tick"] = a - delta
			after = append(after, n)
		} else {
			if a < start {
				left, err := trimTimelineRow(row, a, start)
				if err != nil {
					return out, err
				}
				after = append(after, left)
			}
			if b > end {
				right, err := trimTimelineRow(row, end, b)
				if err != nil {
					return out, err
				}
				if len(after) > 0 {
					right["id"] = uuid.NewSHA1(uuid.MustParse(r.CommandID), []byte("paper-existing:right:"+id)).String()
					if clips[domain.String(right, "id")] != nil {
						return out, domain.E("paper_existing_output_conflict", "拆分后的稳定使用身份已占用")
					}
				}
				if r.Mode == "ripple" {
					right["start_tick"] = start
				}
				after = append(after, right)
			}
		}
		for _, n := range after {
			nid := domain.String(n, "id")
			if nid == id {
				n["revision"] = timelineTick(row, "revision") + 1
			} else {
				n["revision"] = int64(1)
			}
			next[nid] = n
			changed[nid] = true
		}
		changed[id] = true
		pieces[id] = after
		action := "trim"
		if len(after) == 0 {
			action = "delete"
		} else if len(after) == 2 {
			action = "split"
		} else if a >= end {
			action = "move"
		}
		reason := "selected-track"
		if id == r.TargetUsageID {
			reason = "target"
		} else if decisions[id] != "" {
			reason = "companion"
		}
		effect := domain.PaperExistingEffect{UsageID: id, EntityID: domain.String(row, "entity_id"), Label: domain.String(entities[domain.String(row, "entity_id")], "title"), Action: action, Reason: reason, Before: paperExistingPosition(row), After: []domain.PaperExistingPosition{}}
		for _, n := range after {
			effect.After = append(effect.After, paperExistingPosition(n))
		}
		plan.Effects = append(plan.Effects, effect)
	}
	if e = paperExistingNoNewOverlap(next, changed); e != nil {
		return out, e
	}
	nextCaps := map[string]domain.Row{}
	for id, row := range caps {
		nextCaps[id] = cloneTimelineRow(row)
	}
	for _, id := range paperExistingKeys(caps) {
		c := caps[id]
		anchor := asRow(c["source_anchor"])
		usage := domain.String(anchor, "usageId")
		parts, touched := pieces[usage]
		if !touched {
			if timelineTick(c, "end_tick") > start && timelineTick(c, "start_tick") < end {
				plan.Diagnostics = append(plan.Diagnostics, domain.PaperExistingDiagnostic{Code: "caption_preserved", ResourceID: id, Message: "此字幕未绑定本次修改的使用，保留原文和绝对时间"})
			}
			continue
		}
		t := transcripts[domain.String(anchor, "transcriptId")]
		d, src, err := decodeTranscript(t)
		if err != nil || t == nil || anchor["needsReview"] == true || timelineTick(t, "revision") != int64(domain.Number(anchor, "transcriptRevision")) || !captionAnchorMatchesUsage(c, anchor, clips[usage]) || src.TakeID != domain.String(clips[usage], "take_id") || src.AssetID != domain.String(anchor, "assetId") {
			return out, paperExistingError("paper_existing_caption_conflict", "关联字幕来源或时间已变化，请先人工核对", id)
		}
		var seg *domain.TranscriptSegment
		for i := range d.Segments {
			if d.Segments[i].ID == domain.String(anchor, "segmentId") {
				seg = &d.Segments[i]
			}
		}
		if seg == nil || seg.Alignment != "human_checked" || seg.StartTick != int64(domain.Number(anchor, "sourceStartTick")) || seg.EndTick != int64(domain.Number(anchor, "sourceEndTick")) {
			return out, paperExistingError("paper_existing_caption_conflict", "关联字幕不是已核对的完整句段", id)
		}
		var candidate domain.Row
		for _, part := range parts {
			mapped, err := MapTranscriptCaptions(d, src, part, []string{seg.ID})
			if err != nil {
				return out, err
			}
			if len(mapped) == 0 {
				continue
			}
			if len(mapped) != 1 || mapped[0].Clipped || candidate != nil {
				return out, paperExistingError("paper_existing_caption_conflict", "字幕跨越切口或只剩部分句段，请先人工处理", id)
			}
			candidate = cloneTimelineRow(c)
			candidate["start_tick"] = mapped[0].StartTick
			candidate["end_tick"] = mapped[0].EndTick
			newAnchor := cloneTimelineRow(anchor)
			newAnchor["usageId"] = part["id"]
			newAnchor["usageRevision"] = part["revision"]
			newAnchor["needsReview"] = false
			candidate["source_anchor"] = newAnchor
		}
		if candidate == nil {
			if domain.String(c, "text") != seg.Text {
				return out, paperExistingError("paper_existing_caption_conflict", "已手改的字幕不能随删句自动删除", id)
			}
			delete(nextCaps, id)
		} else {
			candidate["revision"] = timelineTick(c, "revision") + 1
			nextCaps[id] = candidate
		}
	}
	// Unrelated pre-existing intersections stay unchanged. Newly introduced
	// caption intersections must be resolved before applying the group.
	for _, aid := range paperExistingKeys(nextCaps) {
		for _, bid := range paperExistingKeys(nextCaps) {
			if aid >= bid {
				continue
			}
			a, b := nextCaps[aid], nextCaps[bid]
			overlaps := timelineTick(a, "start_tick") < timelineTick(b, "end_tick") && timelineTick(b, "start_tick") < timelineTick(a, "end_tick")
			oa, ob := caps[aid], caps[bid]
			oldOverlap := oa != nil && ob != nil && timelineTick(oa, "start_tick") < timelineTick(ob, "end_tick") && timelineTick(ob, "start_tick") < timelineTick(oa, "end_tick")
			if overlaps && !oldOverlap {
				return out, domain.E("paper_existing_caption_conflict", "重映射后的字幕与保留字幕重叠，请先解决冲突")
			}
		}
	}
	plan.Changes = append(plan.Changes, paperExistingChanges("clip", clips, next)...)
	plan.Changes = append(plan.Changes, paperExistingChanges("caption", caps, nextCaps)...)
	for _, ch := range plan.Changes {
		if ch.ResourceType == "caption" {
			for id, track := range tracks {
				if domain.String(track, "kind") == "caption" {
					if track["locked"] == true {
						return out, paperExistingError("track_locked", "字幕轨道已锁定，不能同步字幕", id)
					}
					usedTracks[id] = true
				}
			}
			break
		}
	}
	plan.ProgramDurationAfterTick = paperExistingDuration(next, nextCaps)
	if plan.ProgramDurationAfterTick <= 0 {
		return out, domain.E("paper_existing_unsupported", "首版候选节目需至少保留一段媒体")
	}
	outputEnd := (plan.ProgramDurationAfterTick + 39) / 40 * 40
	for id, c := range nextCaps {
		if timelineTick(c, "end_tick") > outputEnd {
			return out, paperExistingError("paper_existing_caption_conflict", "保留字幕超出候选节目末尾，请先明确处理", id)
		}
	}
	plan.ActualProgramDurationDelta = plan.ProgramDurationAfterTick - plan.ProgramDurationBeforeTick
	// Untouched neighbors and captions are part of the fixed candidate basis.
	plan.InputDigest = domain.PaperExistingHash(domain.Row{"scope": in.Scope, "source": in.Source, "document": in.Document, "clips": clips, "tracks": tracks, "captions": caps, "transcripts": transcripts})
	plan.Digest = domain.PaperExistingHash(plan)
	ownerIDs, usageIDs := map[string]bool{}, map[string]bool{}
	expected := map[string]int64{in.Scope.ProjectID: in.Scope.ProjectRevision, in.Scope.BranchID: in.Scope.BranchRevision, in.Scope.TimelineID: in.Scope.TimelineRevision, r.TranscriptID: r.TranscriptRevision}
	for id := range usedTracks {
		expected[id] = timelineTick(tracks[id], "revision")
	}
	for _, ch := range plan.Changes {
		if ch.Before != nil {
			expected[ch.ResourceID] = timelineTick(ch.Before, "revision")
		} else {
			expected[ch.ResourceID] = 0
		}
		if ch.ResourceType == "clip" {
			row := ch.Before
			if row == nil {
				row = ch.After
			}
			usageIDs[ch.ResourceID] = true
			ownerIDs[domain.String(row, "entity_id")] = true
		}
	}
	return domain.PaperExistingPreview{Plan: plan, CommandScope: domain.Scope{EntityIDs: paperExistingKeys(ownerIDs), UsageIDs: paperExistingKeys(usageIDs)}, ExpectedRevisions: expected}, nil
}
func paperExistingChanges(kind string, before, after map[string]domain.Row) []domain.Change {
	ids := map[string]bool{}
	for id := range before {
		ids[id] = true
	}
	for id := range after {
		ids[id] = true
	}
	out := []domain.Change{}
	for _, id := range paperExistingKeys(ids) {
		a, b := before[id], after[id]
		if reflect.DeepEqual(a, b) {
			continue
		}
		fields := []string{}
		if a != nil && b != nil {
			for k, v := range b {
				if k != "revision" && !reflect.DeepEqual(a[k], v) {
					fields = append(fields, k)
				}
			}
			sort.Strings(fields)
		}
		out = append(out, domain.Change{ResourceType: kind, ResourceID: id, Before: a, After: b, Fields: fields})
	}
	return out
}
func paperExistingNoNewOverlap(next map[string]domain.Row, changed map[string]bool) error {
	byTrack := map[string][]domain.Row{}
	for _, r := range next {
		id := domain.String(r, "track_id")
		byTrack[id] = append(byTrack[id], r)
	}
	for _, list := range byTrack {
		sort.Slice(list, func(i, j int) bool { return timelineTick(list[i], "start_tick") < timelineTick(list[j], "start_tick") })
		for i, a := range list {
			for _, b := range list[i+1:] {
				if timelineTick(b, "start_tick") >= timelineEnd(a) {
					break
				}
				if changed[domain.String(a, "id")] || changed[domain.String(b, "id")] {
					return domain.E("timeline_overlap", "候选使用与相邻使用重叠；请调整选择，未修改原时间线")
				}
			}
		}
	}
	return nil
}
