package data

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"

	"orafo/internal/domain"
)

func (x *commandTx) startTranscription() error {
	if e := CheckProjectProductionAllowedTx(x.ctx, x.tx, x.p.WorkspaceID, x.c.ProjectID); e != nil {
		return e
	}
	r, e := payload(x.c, "entityId", "takeId", "startTick", "endTick", "language", "granularity")
	if e != nil {
		return e
	}
	entityID, takeID := domain.String(r, "entityId"), domain.String(r, "takeId")
	if e = x.scoped(entityID); e != nil {
		return e
	}
	entity, e := x.load("entity", entityID, true)
	if e != nil {
		return e
	}
	take, e := x.load("take", takeID, true)
	if e != nil {
		return e
	}
	if domain.String(take, "entity_id") != entityID {
		return domain.E("scope_mismatch", "所选素材版本不属于当前对象")
	}
	asset, e := x.load("asset", domain.String(take, "asset_id"), false)
	if e != nil {
		return e
	}
	mime := domain.String(asset, "mime_type")
	if !strings.HasPrefix(mime, "audio/") && !strings.HasPrefix(mime, "video/") {
		return domain.E("invalid_argument", "请选择有音轨的音频或视频素材")
	}
	start, end := domain.Number(r, "startTick"), domain.Number(r, "endTick")
	duration := domain.Number(asset, "duration_ms")
	if math.IsNaN(start) || math.IsNaN(end) || start != math.Trunc(start) || end != math.Trunc(end) || start < 0 || end <= start || end > duration || end-start > 500000 {
		return domain.E("range_invalid", "转录范围须在原音频内，使用整数毫秒且不超过500秒")
	}
	language, granularity := domain.String(r, "language"), domain.String(r, "granularity")
	if !in(language, "", "zh", "yue", "en", "ja", "ko", "th", "vi", "id", "ms", "fil", "ar", "tr", "fr", "de", "es", "it", "pt", "pl", "ru", "uk") || !in(granularity, "sentence", "word") {
		return domain.E("control_unsupported", "不支持所选语言或转录时间粒度")
	}
	source := domain.TranscriptSource{EntityID: entityID, EntityRevision: int64(domain.Number(entity, "revision")), TakeID: takeID, TakeRevision: int64(domain.Number(take, "revision")), AssetID: domain.String(asset, "id"), SHA256: domain.String(asset, "sha256"), Name: domain.String(asset, "name"), MIME: mime, DurationTick: int64(duration), StartTick: int64(start), EndTick: int64(end), Timebase: 1000}
	var unresolved bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM transcription_jobs WHERE project_id=$1 AND branch_id=$2 AND source->>'takeId'=$3 AND (source->>'startTick')::bigint=$4 AND (source->>'endTick')::bigint=$5 AND state IN ('queued','preparing','dispatching','unknown_outcome','receipt_saved'))`, x.c.ProjectID, x.c.BranchID, takeID, int64(start), int64(end)).Scan(&unresolved); e != nil {
		return e
	}
	if unresolved {
		return domain.E("outcome_unknown", "相同源区间已有未核验或进行中的转录任务，请先查看原任务；未重复派发")
	}
	return x.insert("transcriptionJob", domain.Row{"id": x.c.CommandID, "actor_id": x.p.UserID, "source": asRow(source), "language": language, "granularity": granularity})
}

func decodeTranscript(row domain.Row) (domain.TranscriptDocument, domain.TranscriptSource, error) {
	var d domain.TranscriptDocument
	var s domain.TranscriptSource
	if e := strictValue(row["document"], &d); e != nil {
		return d, s, e
	}
	if e := strictValue(row["source"], &s); e != nil {
		return d, s, e
	}
	return d, s, nil
}
func validateTranscript(d domain.TranscriptDocument, s domain.TranscriptSource) error {
	if d.SchemaVersion != 1 || len(d.Segments) > 100000 || len(d.Speakers) > 1000 {
		return domain.E("invalid_argument", "转录结构或数量不正确")
	}
	speakers := map[string]bool{}
	ids := map[string]bool{}
	for _, v := range d.Speakers {
		if v.ID == "" || speakers[v.ID] || len(v.Label) > 200 || strings.TrimSpace(v.Label) == "" {
			return domain.E("invalid_argument", "说话人ID、名称需有效且唯一")
		}
		speakers[v.ID] = true
	}
	for _, v := range d.Segments {
		if !domain.ValidID(v.ID) || ids[v.ID] || v.StartTick < s.StartTick || v.EndTick > s.EndTick || v.EndTick <= v.StartTick || utf8.RuneCountInString(v.Text) > 10000 || !speakers[v.SpeakerID] || !in(v.Alignment, "provider", "text_changed", "human_checked") {
			return domain.E("range_invalid", "句段ID、源时间或说话人不正确")
		}
		ids[v.ID] = true
	}
	return nil
}
func (x *commandTx) correctTranscript() error {
	r, e := payload(x.c, "id", "patches", "resegment", "reason")
	if e != nil {
		return e
	}
	row, e := x.load("transcript", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	d, s, e := decodeTranscript(row)
	if e != nil {
		return e
	}
	if e = x.scoped(s.EntityID); e != nil {
		return e
	}
	_, hasPatches := r["patches"]
	rawResegment, hasResegment := r["resegment"]
	if hasPatches == hasResegment {
		return domain.E("invalid_argument", "请选择已有句段校正或手动重分段其中一种")
	}
	if hasResegment {
		var request domain.TranscriptResegmentV1
		if e := strictValue(rawResegment, &request); e != nil {
			return e
		}
		return x.resegmentTranscript(row, d, s, request, domain.String(r, "reason"))
	}
	var patches []domain.TranscriptSegmentPatch
	if e = strictValue(r["patches"], &patches); e != nil {
		return e
	}
	if len(patches) == 0 || len(patches) > 1000 {
		return domain.E("invalid_argument", "每次校正1至1000个句段")
	}
	index := map[string]int{}
	for i, v := range d.Segments {
		index[v.ID] = i
	}
	seen := map[string]bool{}
	for _, p := range patches {
		i, ok := index[p.ID]
		if !ok || seen[p.ID] {
			return domain.E("invalid_argument", "句段不存在或被重复修改")
		}
		seen[p.ID] = true
		v := &d.Segments[i]
		if p.Text != nil && *p.Text != v.Text {
			v.Text = *p.Text
			v.Alignment = "text_changed"
		}
		if p.SpeakerID != nil {
			v.SpeakerID = *p.SpeakerID
		}
		if p.StartTick != nil || p.EndTick != nil {
			if !p.ConfirmTiming {
				return domain.E("alignment_confirmation_required", "调整源时间需要明确回听确认")
			}
			if p.StartTick != nil {
				v.StartTick = *p.StartTick
			}
			if p.EndTick != nil {
				v.EndTick = *p.EndTick
			}
		}
		if p.ConfirmTiming {
			v.Alignment = "human_checked"
		}
	}
	if e = validateTranscript(d, s); e != nil {
		return e
	}
	if e = x.update("transcript", row, domain.Row{"document": asRow(d)}); e != nil {
		return e
	}
	return x.invalidateTranscriptCaptions(domain.String(row, "id"), seen)
}
func (x *commandTx) correctTranscriptSpeakers() error {
	r, e := payload(x.c, "id", "speakers", "reason")
	if e != nil {
		return e
	}
	row, e := x.load("transcript", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	d, s, e := decodeTranscript(row)
	if e != nil {
		return e
	}
	if e = x.scoped(s.EntityID); e != nil {
		return e
	}
	var incoming []domain.TranscriptSpeaker
	if e = strictValue(r["speakers"], &incoming); e != nil {
		return e
	}
	old := map[string]bool{}
	for _, v := range d.Speakers {
		old[v.ID] = true
	}
	if len(incoming) != len(old) {
		return domain.E("invalid_argument", "说话人身份集合不可被隐式增删，请修改标签或句段归属")
	}
	for i := range incoming {
		if !old[incoming[i].ID] {
			return domain.E("invalid_argument", "未知说话人")
		}
		incoming[i].ConfirmedBy = ""
		if incoming[i].Confirmed {
			incoming[i].ConfirmedBy = x.p.UserID
		}
	}
	d.Speakers = incoming
	if e = validateTranscript(d, s); e != nil {
		return e
	}
	return x.update("transcript", row, domain.Row{"document": asRow(d)})
}
func (x *commandTx) invalidateTranscriptCaptions(id string, segments map[string]bool) error {
	list, e := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM captions c WHERE project_id=$1 AND branch_id=$2 AND source_anchor->>'transcriptId'=$3`, x.c.ProjectID, x.c.BranchID, id)
	if e != nil {
		return e
	}
	for _, c := range list {
		anchor := asRow(c["source_anchor"])
		if segments[domain.String(anchor, "segmentId")] {
			anchor["needsReview"] = true
			if e = x.update("caption", c, domain.Row{"source_anchor": anchor}); e != nil {
				return e
			}
		}
	}
	return nil
}

// MapTranscriptCaptions uses rational source -> timeline mapping with inward
// rounding. No float calculation may cross the chosen usage's source boundary.
func MapTranscriptCaptions(d domain.TranscriptDocument, s domain.TranscriptSource, clip domain.Row, segmentIDs []string) ([]domain.TranscriptCaption, error) {
	if domain.String(clip, "take_id") != s.TakeID {
		return nil, domain.E("source_changed", "使用位置引用的素材版本与转录源不同")
	}
	rate := asRow(clip["playback_rate"])
	n, den := int64(domain.Number(rate, "numerator")), int64(domain.Number(rate, "denominator"))
	tb, stb := timelineTick(clip, "timebase"), timelineTick(clip, "source_timebase")
	if n <= 0 || den <= 0 || tb <= 0 || stb <= 0 {
		return nil, domain.E("alignment_invalid", "使用位置速度或时间基准无效")
	}
	if tb != 1000 {
		return nil, domain.E("alignment_invalid", "字幕目标时间基准须为1000")
	}
	sourceIn := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(timelineTick(clip, "source_in_tick")), big.NewInt(1000)), big.NewInt(stb))
	duration := new(big.Rat).SetFrac(new(big.Int).Mul(new(big.Int).Mul(big.NewInt(timelineTick(clip, "duration_tick")), big.NewInt(n)), big.NewInt(1000)), new(big.Int).Mul(big.NewInt(tb), big.NewInt(den)))
	sourceEnd := new(big.Rat).Add(sourceIn, duration)
	requested := map[string]bool{}
	for _, id := range segmentIDs {
		if requested[id] {
			return nil, domain.E("invalid_argument", "不能重复采用句段")
		}
		requested[id] = true
	}
	found := map[string]bool{}
	out := []domain.TranscriptCaption{}
	for _, v := range d.Segments {
		if len(requested) > 0 && !requested[v.ID] {
			continue
		}
		found[v.ID] = true
		if strings.TrimSpace(v.Text) == "" {
			continue
		}
		a, b := new(big.Rat).SetInt64(v.StartTick), new(big.Rat).SetInt64(v.EndTick)
		clipped := false
		if b.Cmp(sourceIn) <= 0 || a.Cmp(sourceEnd) >= 0 {
			continue
		}
		if a.Cmp(sourceIn) < 0 {
			a.Set(sourceIn)
			clipped = true
		}
		if b.Cmp(sourceEnd) > 0 {
			b.Set(sourceEnd)
			clipped = true
		}
		mapped := func(t *big.Rat, ceil bool) int64 {
			offset := new(big.Rat).Sub(t, sourceIn)
			offset.Mul(offset, new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(tb), big.NewInt(den)), new(big.Int).Mul(big.NewInt(1000), big.NewInt(n))))
			q, rem := new(big.Int), new(big.Int)
			q.QuoRem(offset.Num(), offset.Denom(), rem)
			if ceil && rem.Sign() > 0 {
				q.Add(q, big.NewInt(1))
			}
			return timelineTick(clip, "start_tick") + q.Int64()
		}
		start, end := mapped(a, true), mapped(b, false)
		if end <= start {
			return nil, domain.E("alignment_invalid", "所选句段小于目标时间基准精度")
		}
		out = append(out, domain.TranscriptCaption{SegmentID: v.ID, StartTick: start, EndTick: end, Text: v.Text, SourceStartTick: v.StartTick, SourceEndTick: v.EndTick, Clipped: clipped})
	}
	for id := range requested {
		if !found[id] {
			return nil, domain.E("invalid_argument", "所选句段已不存在")
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartTick < out[j].StartTick })
	return out, nil
}
func (x *commandTx) applyTranscriptCaptions() error {
	r, e := payload(x.c, "id", "usageId", "segmentIds", "replaceCaptionIds", "allowClipped")
	if e != nil {
		return e
	}
	// Existing timeline revisions do not yet aggregate every child edit. The
	// explicit project CAS protects the complete preview, in addition to usage
	// and individually replaced caption revisions.
	if _, e = x.load("project", x.c.ProjectID, true); e != nil {
		return e
	}
	row, e := x.load("transcript", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	d, s, e := decodeTranscript(row)
	if e != nil {
		return e
	}
	if e = x.scoped(s.EntityID); e != nil {
		return e
	}
	clip, e := x.load("clip", domain.String(r, "usageId"), true)
	if e != nil {
		return e
	}
	if e = x.checkUsage(clip); e != nil {
		return e
	}
	if e = x.assertTrackUnlocked(domain.String(clip, "track_id")); e != nil {
		return e
	}
	if _, e = x.load("timeline", domain.String(clip, "timeline_id"), true); e != nil {
		return e
	}
	var segmentIDs, replaceIDs []string
	if e = strictValue(r["segmentIds"], &segmentIDs); e != nil {
		return e
	}
	if len(segmentIDs) == 0 {
		return domain.E("invalid_argument", "请明确选择要采用的句段")
	}
	if r["replaceCaptionIds"] != nil {
		if e = strictValue(r["replaceCaptionIds"], &replaceIDs); e != nil {
			return e
		}
	}
	mapped, e := MapTranscriptCaptions(d, s, clip, segmentIDs)
	if e != nil {
		return e
	}
	if len(mapped) == 0 {
		return domain.E("range_invalid", "所选句段不在此使用位置的源区间内")
	}
	for _, v := range mapped {
		if v.Clipped && r["allowClipped"] != true {
			return domain.E("alignment_confirmation_required", "使用位置裁到句段边界，请先预览再明确允许裁切字幕时间")
		}
	}
	remove := map[string]bool{}
	for _, id := range replaceIDs {
		if remove[id] {
			return domain.E("invalid_argument", "替换字幕不能重复")
		}
		remove[id] = true
		c, e := x.load("caption", id, true)
		if e != nil {
			return e
		}
		anchor := asRow(c["source_anchor"])
		if domain.String(anchor, "usageId") != domain.String(clip, "id") {
			return domain.E("scope_mismatch", "不能替换其他使用位置的字幕")
		}
		if e = x.remove("caption", c); e != nil {
			return e
		}
	}
	existing, e := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM captions c WHERE timeline_id=$1`, clip["timeline_id"])
	if e != nil {
		return e
	}
	for _, m := range mapped {
		for _, c := range existing {
			if m.StartTick < timelineTick(c, "end_tick") && m.EndTick > timelineTick(c, "start_tick") {
				return domain.E("caption_overlap", "目标区间已有字幕；请明确选择替换此使用位置的哪些字幕")
			}
		}
		anchor := domain.Row{"transcriptId": row["id"], "transcriptRevision": row["revision"], "segmentId": m.SegmentID, "usageId": clip["id"], "usageRevision": clip["revision"], "assetId": s.AssetID, "takeId": s.TakeID, "sourceStartTick": m.SourceStartTick, "sourceEndTick": m.SourceEndTick, "needsReview": false}
		if e = x.insert("caption", domain.Row{"id": uuid.NewSHA1(uuid.MustParse(x.c.CommandID), []byte("caption:"+m.SegmentID)).String(), "timeline_id": clip["timeline_id"], "start_tick": m.StartTick, "end_tick": m.EndTick, "timebase": 1000, "text": m.Text, "source_anchor": anchor}); e != nil {
			return e
		}
	}
	return nil
}

func (x *commandTx) captureTranscriptRevisions() error {
	for _, change := range x.changes {
		if change.ResourceType != "transcript" || change.After == nil {
			continue
		}
		r := change.After
		reason := "人工校正"
		var p domain.Row
		json.Unmarshal(x.c.Payload, &p)
		if v := domain.String(p, "reason"); v != "" {
			reason = v
		}
		if x.c.Type == "command.undo" {
			reason = "撤销转录修改"
		}
		_, e := x.tx.Exec(x.ctx, `INSERT INTO transcript_revisions(id,transcript_id,workspace_id,project_id,branch_id,transcript_revision,document,actor_id,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(transcript_id,transcript_revision) DO NOTHING`, domain.ID(), r["id"], x.p.WorkspaceID, x.c.ProjectID, r["branch_id"], r["revision"], sqlValue(r["document"]), x.p.UserID, reason)
		if e != nil {
			return e
		}
	}
	return nil
}

func (s *Store) ListTranscriptions(ctx context.Context, p Principal, project, branch, entity string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	if _, e := branchRow(ctx, s.Pool, project, branch); e != nil {
		return nil, e
	}
	jobs, e := rows(ctx, s.Pool, `SELECT to_jsonb(j)-'receipt' FROM transcription_jobs j WHERE project_id=$1 AND branch_id=$2 AND ($3='' OR source->>'entityId'=$3) ORDER BY created_at DESC`, project, branch, entity)
	if e != nil {
		return nil, e
	}
	docs, e := rows(ctx, s.Pool, `SELECT to_jsonb(t) FROM transcripts t WHERE project_id=$1 AND branch_id=$2 AND ($3='' OR source->>'entityId'=$3) ORDER BY created_at DESC`, project, branch, entity)
	if e != nil {
		return nil, e
	}
	for i := range jobs {
		jobs[i] = API(jobs[i])
	}
	for i := range docs {
		docs[i] = API(docs[i])
	}
	return domain.Row{"jobs": jobs, "transcripts": docs}, nil
}
func (s *Store) TranscriptHistory(ctx context.Context, p Principal, project, branch, id string) ([]domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	list, e := rows(ctx, s.Pool, `SELECT to_jsonb(r) FROM transcript_revisions r WHERE project_id=$1 AND branch_id=$2 AND transcript_id=$3 ORDER BY transcript_revision DESC`, project, branch, id)
	if e != nil {
		return nil, e
	}
	for i := range list {
		list[i] = API(list[i])
	}
	return list, nil
}
func (s *Store) PreviewTranscriptCaptions(ctx context.Context, p Principal, project, branch, id, usage string, ids []string) (domain.Row, error) {
	snap, e := s.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return nil, e
	}
	row, e := one(ctx, s.Pool, "transcripts", id, project, false)
	if e != nil {
		return nil, e
	}
	if domain.String(row, "branch_id") != branch {
		return nil, domain.E("scope_mismatch", "转录不在当前分支")
	}
	d, source, e := decodeTranscript(row)
	if e != nil {
		return nil, e
	}
	var clip domain.Row
	for _, v := range snap.Clips {
		if domain.String(v, "id") == usage {
			clip = domain.Row{}
			for k, val := range v {
				clip[snake(k)] = val
			}
			break
		}
	}
	if clip == nil {
		return nil, domain.E("not_found", "使用位置不存在")
	}
	mapped, e := MapTranscriptCaptions(d, source, clip, ids)
	if e != nil {
		return nil, e
	}
	return domain.Row{"transcriptRevision": row["revision"], "usageRevision": clip["revision"], "baseProjectRevision": snap.Project.Revision, "timelineRevision": snap.Timeline["revision"], "captions": mapped, "source": source}, nil
}

func transcriptCaptionInvalidation(c domain.Change) bool {
	if c.Before == nil || c.After == nil || len(c.Fields) != 1 || c.Fields[0] != "source_anchor" {
		return false
	}
	before, after := asRow(c.Before["source_anchor"]), asRow(c.After["source_anchor"])
	// A source correction may mark stale; clearing stale requires reapplication.
	if after["needsReview"] != true {
		return false
	}
	delete(before, "needsReview")
	delete(after, "needsReview")
	return reflect.DeepEqual(before, after)
}
