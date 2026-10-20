package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// BuildPaperEdit is deterministic. No provider or render operation occurs here.
func BuildPaperEdit(d domain.TranscriptDocument, source domain.TranscriptSource, spec domain.PaperEditSpec, occupied []domain.Row) (domain.PaperEditPlan, error) {
	out := domain.PaperEditPlan{SchemaVersion: 1, Name: spec.Name, StartTick: spec.StartTick, EndTick: spec.StartTick, Timebase: 1000, TrackKind: "audio", Clips: []domain.PaperEditClip{}, Diagnostics: []domain.PaperEditDiagnostic{}, Ready: true}
	if source.Timebase != 1000 || source.StartTick < 0 || source.EndTick <= source.StartTick || source.EndTick > source.DurationTick || (!strings.HasPrefix(source.MIME, "audio/") && !strings.HasPrefix(source.MIME, "video/")) {
		return out, domain.E("range_invalid", "固定音视频源时间基准或范围无效")
	}
	if strings.HasPrefix(source.MIME, "video/") {
		out.TrackKind = "video"
	}
	if spec.SchemaVersion != 1 || strings.TrimSpace(spec.Name) == "" || utf8.RuneCountInString(spec.Name) > 120 || spec.StartTick < 0 || spec.StartTick > 9007199254740991 || len(spec.Entries) > 1000 {
		return out, domain.E("invalid_argument", "提案名称、起点或句段数量不正确")
	}
	add := func(id, code, message, entry string, blocking bool) {
		out.Diagnostics = append(out.Diagnostics, domain.PaperEditDiagnostic{ID: id, Code: code, Message: message, EntryID: entry, Blocking: blocking})
		if blocking {
			out.Ready = false
		}
	}
	if len(spec.Entries) == 0 {
		add("empty", "empty_selection", "请至少选择一个句段", "", true)
	}
	segments := map[string]int{}
	speakers := map[string]domain.TranscriptSpeaker{}
	for i, s := range d.Segments {
		segments[s.ID] = i
	}
	for _, s := range d.Speakers {
		speakers[s.ID] = s
	}
	seen := map[string]bool{}
	for i, v := range spec.Entries {
		at, ok := segments[v.SegmentID]
		if !ok || !domain.ValidID(v.ID) || seen[v.ID] {
			return out, domain.E("invalid_argument", "句段不存在或提案片段ID重复")
		}
		seen[v.ID] = true
		seg := d.Segments[at]
		if v.SourceStartTick < source.StartTick || v.SourceEndTick > source.EndTick || v.SourceEndTick <= v.SourceStartTick || v.SourceStartTick >= seg.EndTick || v.SourceEndTick <= seg.StartTick {
			return out, domain.E("range_invalid", "切口须在固定源范围内且覆盖所选句段的至少一部分")
		}
		if out.EndTick > 9007199254740991-(v.SourceEndTick-v.SourceStartTick) {
			return out, domain.E("range_invalid", "提案时间超出安全精度")
		}
		row := domain.Row{"take_id": source.TakeID, "source_in_tick": v.SourceStartTick, "duration_tick": v.SourceEndTick - v.SourceStartTick, "start_tick": out.EndTick, "source_timebase": 1000, "timebase": 1000, "playback_rate": domain.Row{"numerator": 1, "denominator": 1}}
		mapped, e := MapTranscriptCaptions(d, source, row, []string{seg.ID})
		if e != nil {
			return out, e
		}
		if len(mapped) != 1 {
			return out, domain.E("invalid_argument", "保留句段需要非空字幕文字")
		}
		c := domain.PaperEditClip{EntryID: v.ID, SegmentID: seg.ID, SourceStartTick: v.SourceStartTick, SourceEndTick: v.SourceEndTick, StartTick: out.EndTick, EndTick: out.EndTick + v.SourceEndTick - v.SourceStartTick, Text: seg.Text, SpeakerID: seg.SpeakerID, SpeakerLabel: speakers[seg.SpeakerID].Label, Caption: mapped[0]}
		if at > 0 {
			c.ContextBefore = d.Segments[at-1].Text
		}
		if at+1 < len(d.Segments) {
			c.ContextAfter = d.Segments[at+1].Text
		}
		out.Clips = append(out.Clips, c)
		out.EndTick = c.EndTick
		if seg.Alignment != "human_checked" {
			add("timing:"+v.ID, "timing_unconfirmed", "此句段尚未人工核对时间，请先返回转录试听并保存时间修订", v.ID, true)
		}
		if !speakers[seg.SpeakerID].Confirmed {
			add("speaker:"+v.ID, "speaker_unconfirmed", "说话人身份尚未确认，请核对上下文；不会把自动标签当作已确认身份", v.ID, false)
		}
		if mapped[0].Clipped {
			add("trim:"+v.ID, "trimmed_sentence", "切口位于句段内部，字幕仍保留完整校正文案，请核对是否切掉字音与字幕内容", v.ID, false)
		}
		for _, other := range d.Segments {
			if other.ID != seg.ID && other.StartTick < v.SourceEndTick && other.EndTick > v.SourceStartTick {
				add("overlap:"+v.ID+":"+other.ID, "overlapping_speech", "此源范围包含其他句段或重叠讲话；请回听，不能按说话人标签自动分离音轨", v.ID, false)
			}
		}
		if i > 0 {
			prev := spec.Entries[i-1]
			if prev.SourceEndTick != v.SourceStartTick {
				add("cut:"+prev.ID+":"+v.ID, "source_jump", fmt.Sprintf("源时间跳跃 %d → %d 毫秒；请试听衔接与前后语境", prev.SourceEndTick, v.SourceStartTick), v.ID, false)
			} else {
				add("cut:"+prev.ID+":"+v.ID, "source_cut", fmt.Sprintf("源时间 %d 毫秒处连接两个片段，请试听切口", v.SourceStartTick), v.ID, false)
			}
		}
	}
	for _, v := range occupied {
		start, end := timelineTick(v, "start_tick"), timelineEnd(v)
		if _, ok := v["end_tick"]; ok {
			end = timelineTick(v, "end_tick")
		}
		if start < out.EndTick && end > out.StartTick {
			add("occupied:"+domain.String(v, "id"), "target_occupied", "目标范围与已有媒体或字幕重叠，请改到空闲范围；本操作不会静音、移动或删除原轨道", "", true)
		}
	}
	return out, nil
}

type paperContext struct {
	project, transcript, entity, take, asset domain.Row
	document                                 domain.TranscriptDocument
	source                                   domain.TranscriptSource
	occupied                                 []domain.Row
}

func loadPaperContext(ctx context.Context, q querier, project, branch, id string) (paperContext, error) {
	var c paperContext
	var e error
	if c.project, e = one(ctx, q, "projects", project, project, false); e != nil {
		return c, e
	}
	b, e := branchRow(ctx, q, project, branch)
	if e != nil {
		return c, e
	}
	c.project = branchContext(c.project, b)
	if c.transcript, e = one(ctx, q, "transcripts", id, project, false); e != nil {
		return c, e
	}
	if domain.String(c.transcript, "branch_id") != branch {
		return c, domain.E("scope_mismatch", "转录不属于当前分支")
	}
	if c.document, c.source, e = decodeTranscript(c.transcript); e != nil {
		return c, e
	}
	if c.entity, e = one(ctx, q, "creative_entities", c.source.EntityID, project, false); e != nil {
		return c, e
	}
	if c.take, e = one(ctx, q, "takes", c.source.TakeID, project, false); e != nil {
		return c, e
	}
	if c.asset, e = one(ctx, q, "assets", c.source.AssetID, project, false); e != nil {
		return c, e
	}
	if domain.String(c.entity, "branch_id") != branch || domain.String(c.take, "branch_id") != branch || domain.String(c.take, "entity_id") != c.source.EntityID || domain.String(c.take, "asset_id") != c.source.AssetID || domain.String(c.asset, "sha256") != c.source.SHA256 {
		return c, domain.E("source_changed", "提案固定源身份或文件已变化")
	}
	c.occupied, e = rows(ctx, q, `SELECT to_jsonb(c) FROM clips c WHERE timeline_id=$1 UNION ALL SELECT to_jsonb(c) FROM captions c WHERE timeline_id=$1`, c.project["timeline_id"])
	return c, e
}
func (c paperContext) expected(proposal domain.Row) map[string]int64 {
	out := map[string]int64{}
	for _, r := range []domain.Row{c.project, c.transcript, c.entity, c.take, proposal} {
		if r != nil {
			out[domain.String(r, "id")] = int64(domain.Number(r, "revision"))
		}
	}
	return out
}
func paperDigest(plan domain.PaperEditPlan, expected map[string]int64) string {
	b, _ := json.Marshal(domain.Row{"plan": plan, "expectedRevisions": expected})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (x *commandTx) savePaperEdit() error {
	p, e := payload(x.c, "id", "transcriptId", "specification", "rebase")
	if e != nil {
		return e
	}
	id := domain.String(p, "id")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "提案需要稳定UUID")
	}
	row, e := x.load("transcript", domain.String(p, "transcriptId"), true)
	if e != nil {
		return e
	}
	c, e := loadPaperContext(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, domain.String(row, "id"))
	if e != nil {
		return e
	}
	if e = x.scoped(c.source.EntityID); e != nil {
		return e
	}
	var spec domain.PaperEditSpec
	if e = strictValue(p["specification"], &spec); e != nil {
		return e
	}
	if _, e = BuildPaperEdit(c.document, c.source, spec, c.occupied); e != nil {
		return e
	}
	var exists bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM paper_edits WHERE id=$1)`, id).Scan(&exists); e != nil {
		return e
	}
	patch := domain.Row{"transcript_id": row["id"], "transcript_revision": row["revision"], "source": asRow(c.source), "transcript_document": asRow(c.document), "specification": asRow(spec)}
	if exists {
		old, e := x.load("paperEdit", id, true)
		if e != nil {
			return e
		}
		if old["state"] != "draft" {
			return domain.E("already_applied", "已应用提案不能覆盖，请创建另一份提案")
		}
		if old["transcript_id"] != row["id"] {
			return domain.E("scope_mismatch", "不能把提案改绑到另一份转录")
		}
		if domain.Number(old, "transcript_revision") != domain.Number(row, "revision") && p["rebase"] != true {
			return domain.E("source_changed", "转录已变化，请明确核对新来源后更新提案基线")
		}
		return x.update("paperEdit", old, patch)
	}
	patch["id"] = id
	return x.insert("paperEdit", patch)
}
func (s *Store) PaperEdits(ctx context.Context, p Principal, project, branch, transcript string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	if _, e := branchRow(ctx, s.Pool, project, branch); e != nil {
		return nil, e
	}
	rr, e := rows(ctx, s.Pool, `SELECT to_jsonb(p) FROM paper_edits p WHERE project_id=$1 AND branch_id=$2 AND ($3='' OR transcript_id::text=$3) ORDER BY created_at DESC,id`, project, branch, transcript)
	if e != nil {
		return nil, e
	}
	for i := range rr {
		rr[i] = API(rr[i])
	}
	return domain.Row{"items": rr}, nil
}
func (s *Store) PreviewPaperEdit(ctx context.Context, p Principal, project, branch, id string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	row, e := one(ctx, tx, "paper_edits", id, project, false)
	if e != nil {
		return nil, e
	}
	if row["branch_id"] != branch {
		return nil, domain.E("scope_mismatch", "提案不属于当前分支")
	}
	c, e := loadPaperContext(ctx, tx, project, branch, domain.String(row, "transcript_id"))
	if e != nil {
		return nil, e
	}
	if domain.Number(row, "transcript_revision") != domain.Number(c.transcript, "revision") {
		return nil, domain.E("source_changed", "转录已有新修订，请核对并显式保存新基线；旧提案保持")
	}
	var spec domain.PaperEditSpec
	if e = strictValue(row["specification"], &spec); e != nil {
		return nil, e
	}
	plan, e := BuildPaperEdit(c.document, c.source, spec, c.occupied)
	if e != nil {
		return nil, e
	}
	expected := c.expected(row)
	return domain.Row{"plan": plan, "expectedRevisions": expected, "digest": paperDigest(plan, expected), "source": c.source, "state": row["state"]}, nil
}
func paperID(command, kind, entry string) string {
	return uuid.NewSHA1(uuid.MustParse(command), []byte("paper:"+kind+":"+entry)).String()
}
func (x *commandTx) applyPaperEdit() error {
	p, e := payload(x.c, "id", "previewDigest", "acknowledgedDiagnosticIds")
	if e != nil {
		return e
	}
	row, e := x.load("paperEdit", domain.String(p, "id"), true)
	if e != nil {
		return e
	}
	if row["state"] != "draft" {
		return domain.E("already_applied", "这份提案已经应用，未重复创建片段")
	}
	c, e := loadPaperContext(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, domain.String(row, "transcript_id"))
	if e != nil {
		return e
	}
	if e = x.scoped(c.source.EntityID); e != nil {
		return e
	}
	for _, v := range []struct{ kind, id string }{{"project", x.c.ProjectID}, {"transcript", domain.String(c.transcript, "id")}, {"entity", c.source.EntityID}, {"take", c.source.TakeID}} {
		if _, e = x.load(v.kind, v.id, true); e != nil {
			return e
		}
	}
	if domain.Number(row, "transcript_revision") != domain.Number(c.transcript, "revision") {
		return domain.E("source_changed", "转录已变化，旧提案不可应用")
	}
	var spec domain.PaperEditSpec
	if e = strictValue(row["specification"], &spec); e != nil {
		return e
	}
	plan, e := BuildPaperEdit(c.document, c.source, spec, c.occupied)
	if e != nil {
		return e
	}
	if !plan.Ready {
		return domain.E("paper_edit_blocked", "提案仍有未校正句段或目标重叠，请查看预览诊断")
	}
	if domain.String(p, "previewDigest") != paperDigest(plan, c.expected(row)) {
		return domain.E("source_changed", "预览与当前提案或作品版本不一致，请重新预览")
	}
	var acknowledgements []string
	if e = strictValue(p["acknowledgedDiagnosticIds"], &acknowledgements); e != nil {
		return e
	}
	ack := map[string]bool{}
	for _, id := range acknowledgements {
		ack[id] = true
	}
	for _, d := range plan.Diagnostics {
		if !ack[d.ID] {
			return domain.E("alignment_confirmation_required", "请逐项核对切口、重叠讲话和来源提示")
		}
	}
	trackID := paperID(x.c.CommandID, "track", domain.String(row, "id"))
	var order int64
	if e = x.tx.QueryRow(x.ctx, `SELECT COALESCE(max(sort_order),0)+1 FROM tracks WHERE timeline_id=$1`, c.project["timeline_id"]).Scan(&order); e != nil {
		return e
	}
	track := domain.Row{"id": trackID, "timeline_id": c.project["timeline_id"], "name": spec.Name, "kind": plan.TrackKind, "sort_order": order}
	if e = x.insert("track", track); e != nil {
		return e
	}
	usages := []string{}
	captionIDs := []string{}
	for _, v := range plan.Clips {
		id := paperID(x.c.CommandID, "clip", v.EntryID)
		usages = append(usages, id)
		clip := domain.Row{"id": id, "timeline_id": c.project["timeline_id"], "track_id": trackID, "entity_id": c.source.EntityID, "take_id": c.source.TakeID, "kind": "media", "start_tick": v.StartTick, "source_in_tick": v.SourceStartTick, "duration_tick": v.EndTick - v.StartTick, "timebase": 1000, "source_timebase": 1000, "playback_rate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}
		clip = cloneTimelineRow(clip)
		if e = x.validateTimelineClip(clip, track); e != nil {
			return e
		}
		if e = x.insert("clip", clip); e != nil {
			return e
		}
		captionID := paperID(x.c.CommandID, "caption", v.EntryID)
		captionIDs = append(captionIDs, captionID)
		m := v.Caption
		anchor := domain.Row{"transcriptId": c.transcript["id"], "transcriptRevision": c.transcript["revision"], "segmentId": v.SegmentID, "usageId": id, "usageRevision": 1, "assetId": c.source.AssetID, "takeId": c.source.TakeID, "sourceStartTick": m.SourceStartTick, "sourceEndTick": m.SourceEndTick, "needsReview": false, "paperEditId": row["id"], "entryId": v.EntryID}
		if e = x.insert("caption", domain.Row{"id": captionID, "timeline_id": c.project["timeline_id"], "start_tick": m.StartTick, "end_tick": m.EndTick, "timebase": 1000, "text": m.Text, "source_anchor": anchor}); e != nil {
			return e
		}
	}
	return x.update("paperEdit", row, domain.Row{"state": "applied", "applied_command_id": x.c.CommandID, "applied_plan": domain.Row{"plan": asRow(plan), "trackId": trackID, "usageIds": usages, "captionIds": captionIDs, "confirmedBy": x.p.UserID, "previewDigest": domain.String(p, "previewDigest")}})
}
