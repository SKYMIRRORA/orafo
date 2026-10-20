package data

import (
	"math"
	"orafo/internal/domain"
	"strings"
	"unicode/utf8"
)

func (x *commandTx) resegmentTranscript(row domain.Row, d domain.TranscriptDocument, source domain.TranscriptSource, request domain.TranscriptResegmentV1, reason string) error {
	if !request.ConfirmTiming {
		return domain.E("alignment_confirmation_required", "手动拆分或合并须明确回听并确认全部新句段的文字与时间")
	}
	if strings.TrimSpace(reason) == "" || utf8.RuneCountInString(reason) > 1000 {
		return domain.E("invalid_argument", "请记录本次人工重分段的原因（最多1000字）")
	}
	if len(request.SourceSegmentIDs) < 1 || len(request.SourceSegmentIDs) > 1000 || len(request.Segments) < 1 || len(request.Segments) > 1000 {
		return domain.E("invalid_argument", "每次明确替换1至1000个连续旧段，形成1至1000个新段")
	}
	take, e := x.load("take", source.TakeID, false)
	if e != nil {
		return e
	}
	asset, e := x.load("asset", source.AssetID, false)
	if e != nil {
		return e
	}
	if domain.String(take, "entity_id") != source.EntityID || domain.String(take, "asset_id") != source.AssetID || domain.String(asset, "sha256") != source.SHA256 || source.Timebase != 1000 {
		return domain.E("source_changed", "转录对应的固定声音原件发生变化")
	}
	duration := domain.Number(asset, "duration_ms")
	if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
		return domain.E("source_changed", "无法核对固定原件的真实时长")
	}
	current := map[string]int{}
	for i, s := range d.Segments {
		current[s.ID] = i
	}
	selected := map[string]bool{}
	first := -1
	for offset, id := range request.SourceSegmentIDs {
		i, ok := current[id]
		if !ok || selected[id] || !domain.ValidProjectRecipeID(id) {
			return domain.E("invalid_argument", "重分段来源必须是当前保存版本中的唯一旧段")
		}
		if offset == 0 {
			first = i
		} else if i != first+offset {
			return domain.E("invalid_argument", "请选择按原顺序连续的一组旧段；草稿段不能作为已保存来源")
		}
		selected[id] = true
	}
	newIDs := make([]string, 0, len(request.Segments))
	seen := map[string]bool{}
	covered := map[string]bool{}
	replacement := make([]domain.TranscriptSegment, 0, len(request.Segments))
	for i, s := range request.Segments {
		_, exists := current[s.ID]
		if !domain.ValidProjectRecipeID(s.ID) || exists || seen[s.ID] {
			return domain.E("invalid_argument", "新句段必须使用未使用过的唯一身份")
		}
		if len(s.SourceSegmentIDs) == 0 || len(s.SourceSegmentIDs) > len(selected) {
			return domain.E("invalid_argument", "每个新句段须明确对应所选旧段")
		}
		local := map[string]bool{}
		for _, id := range s.SourceSegmentIDs {
			if !selected[id] || local[id] {
				return domain.E("invalid_argument", "新句段来源不属于本次唯一选中的保存段")
			}
			local[id] = true
			covered[id] = true
		}
		if s.StartTick < source.StartTick || s.StartTick < 0 || s.EndTick <= s.StartTick || s.EndTick > source.EndTick || float64(s.EndTick) > duration || s.EndTick > source.DurationTick {
			return domain.E("range_invalid", "作者填写的时间须同时位于原转录请求区间和真实原件时长内")
		}
		if i > 0 && s.StartTick < request.Segments[i-1].EndTick {
			return domain.E("range_invalid", "新句段须按时间顺序排列且互不重叠")
		}
		if strings.TrimSpace(s.Text) == "" || utf8.RuneCountInString(s.Text) > 10000 {
			return domain.E("invalid_argument", "新句段需有明确文字，单段最多10000字")
		}
		seen[s.ID] = true
		newIDs = append(newIDs, s.ID)
		// Confidence belongs to the immutable provider result. Never copy it into
		// an author-defined timing/text replacement or call these provider segments.
		replacement = append(replacement, domain.TranscriptSegment{ID: s.ID, StartTick: s.StartTick, EndTick: s.EndTick, Text: s.Text, SpeakerID: s.SpeakerID, Alignment: "human_checked", Confidence: nil})
	}
	if len(covered) != len(selected) {
		return domain.E("invalid_argument", "所选旧段均须保留明确的新段来源关系，不可静默丢段")
	}
	last := first + len(request.SourceSegmentIDs) - 1
	for i, s := range d.Segments {
		if i < first && s.EndTick > replacement[0].StartTick || i > last && s.StartTick < replacement[len(replacement)-1].EndTick {
			return domain.E("range_invalid", "新时间不能越过或改变未选旧段的顺序；请扩大明确选中的连续范围")
		}
	}
	// Segment IDs are stable identities across correction, undo and re-split.
	// The transcript row lock serializes changes and revision publication.
	var reused bool
	e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM transcript_revisions r CROSS JOIN LATERAL jsonb_array_elements(r.document->'segments') seg WHERE r.transcript_id=$1 AND r.project_id=$2 AND r.branch_id=$3 AND seg->>'id'=ANY($4::text[])) OR EXISTS(SELECT 1 FROM transcripts t CROSS JOIN LATERAL jsonb_array_elements(t.original_document->'segments') seg WHERE t.id=$1 AND t.project_id=$2 AND t.branch_id=$3 AND seg->>'id'=ANY($4::text[]))`, row["id"], x.c.ProjectID, x.c.BranchID, newIDs).Scan(&reused)
	if e != nil {
		return e
	}
	if reused {
		return domain.E("invalid_argument", "此新段身份已出现在历史版本中；请使用新的草稿身份")
	}
	next := make([]domain.TranscriptSegment, 0, len(d.Segments)-len(selected)+len(replacement))
	next = append(next, d.Segments[:first]...)
	next = append(next, replacement...)
	next = append(next, d.Segments[last+1:]...)
	d.Segments = next
	if e = validateTranscript(d, source); e != nil {
		return e
	}
	if e = x.update("transcript", row, domain.Row{"document": asRow(d)}); e != nil {
		return e
	}
	// The original ASR document, source and provider receipt are untouched.
	// Film's persisted original request/plan plus before/after changes preserve
	// every new-ID -> saved-source-ID relation; generic receipts are not widened.
	return x.invalidateTranscriptCaptions(domain.String(row, "id"), selected)
}
