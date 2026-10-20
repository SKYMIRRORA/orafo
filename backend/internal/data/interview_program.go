package data

import (
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"strings"
)

type interviewProgramPreview struct{ Plan domain.InterviewPlanV1 }
type interviewProgramPreviewKey struct{}

func interviewProgramIDs(invocation, prefix string) []string {
	out := []string{}
	for _, kind := range []string{"program-branch", "program-board", "program-timeline", "program-brief", "source-entity", "source-take", "source-transcript", "program-paper", "program-note", "program-sequence", "program-cover", "board:source", "board:note", "board:sequence", "board:cover"} {
		out = append(out, domain.InterviewMethodID(invocation, prefix+kind))
	}
	return out
}
func (x *commandTx) applyInterviewProgram() error {
	if x.interviewAdoption == nil {
		return domain.E("interview_adoption_required", "节目只能由原作者稿完整预览采用")
	}
	payload, e := domain.DecodeInterviewPayload(x.c.Payload)
	if e != nil {
		return e
	}
	r := payload.Request
	if e = domain.ValidateInterviewProposalSourceV1(r.Input, r.Source, r.Proposal); e != nil {
		return e
	}
	// The original source is read under its actual command revisions before the
	// private destination context is entered. No original usage is ever edited.
	for _, v := range []struct{ kind, id string }{{"project", x.c.ProjectID}, {"branch", x.c.BranchID}, {"transcript", r.Source.Selection.TranscriptID}, {"entity", r.Source.Media.EntityID}, {"take", r.Source.Media.TakeID}} {
		if _, e = x.load(v.kind, v.id, true); e != nil {
			return e
		}
	}
	main, e := x.createInterviewSequence(r, "", r.Proposal.Title, r.Proposal.Chapters)
	if e != nil {
		return e
	}
	excerpts := []domain.InterviewSequencePlanV1{}
	for _, excerpt := range r.Proposal.Excerpts {
		chapters := []domain.InterviewChapterV1{}
		for _, key := range excerpt.ChapterKeys {
			for _, chapter := range r.Proposal.Chapters {
				if chapter.Key == key {
					chapters = append(chapters, chapter)
				}
			}
		}
		plan, e := x.createInterviewSequence(r, "excerpt:"+excerpt.Key+":", excerpt.Title, chapters)
		if e != nil {
			return e
		}
		plan.Key = excerpt.Key
		excerpts = append(excerpts, plan)
	}
	x.changes = mergedFilmChanges(x.changes, false)
	leases, e := x.requiredEditLeases()
	if e != nil {
		return e
	}
	compiled := domain.InterviewPlanV1{SchemaVersion: 1, Kind: "interview-independent-program-plan", Command: x.c, ProgramBranchID: main.BranchID, ProgramTimelineID: main.TimelineID, Paper: main.Paper, CheckLinks: main.CheckLinks, Excerpts: excerpts, Changes: normalizedFilmChanges(x.changes), RequiredEditLeases: leases}
	compiled.Command.EditLeases = nil
	payload, e = domain.DecodeInterviewPayload(compiled.Command.Payload)
	if e != nil {
		return e
	}
	payload.PlanDigest = ""
	compiled.Command.Payload = marshalJSON(payload)
	compiled.Digest = domain.InterviewMethodHash(compiled)
	if state, ok := x.ctx.Value(interviewProgramPreviewKey{}).(*interviewProgramPreview); ok {
		state.Plan = compiled
	}
	x.interviewAdoption.interview = compiled
	return nil
}
func (x *commandTx) createInterviewSequence(r domain.InterviewProgramRequestV1, prefix, title string, chapters []domain.InterviewChapterV1) (out domain.InterviewSequencePlanV1, err error) {
	id := func(key string) string { return domain.InterviewMethodID(r.InvocationID, prefix+key) }
	var e error
	sourceKind := "audio"
	sourceProperties := domain.Row{"schemaVersion": 1, "durationSeconds": float64(r.Source.Media.DurationTick) / 1000}
	if strings.HasPrefix(r.Source.Media.MIME, "video/") {
		sourceKind = "video"
	} else {
		sourceProperties["language"] = r.Source.Document.Language
	}
	var durationTick int64
	selected := map[string]bool{}
	for _, chapter := range chapters {
		for _, segment := range chapter.SegmentIDs {
			selected[segment] = true
		}
	}
	for _, segment := range r.Source.Document.Segments {
		if selected[segment.ID] {
			durationTick += segment.EndTick - segment.StartTick
		}
	}
	var branchRaw []byte
	if e = x.tx.QueryRow(x.ctx, `INSERT INTO branches(id,project_id,workspace_id,name,board_id,timeline_id) VALUES($1,$2,$3,$4,$5,$6) RETURNING to_jsonb(branches)`, id("program-branch"), x.c.ProjectID, x.p.WorkspaceID, title+" · 节目", id("program-board"), id("program-timeline")).Scan(&branchRaw); e != nil {
		return out, e
	}
	branch := domain.Row{}
	if e = json.Unmarshal(branchRaw, &branch); e != nil {
		return out, e
	}
	if e = x.record("branch", nil, branch, []string{"*"}); e != nil {
		return out, e
	}
	oldCommand, oldProject := x.c, x.project
	x.c.BranchID = id("program-branch")
	x.project = branchContext(x.project, branch)
	x.c.ExpectedRevisions = map[string]int64{}
	for k, v := range oldCommand.ExpectedRevisions {
		x.c.ExpectedRevisions[k] = v
	}
	defer func() { x.c = oldCommand; x.project = oldProject }()
	rows := []struct {
		kind string
		row  domain.Row
	}{
		{"board", domain.Row{"id": id("program-board"), "name": title + " · 节目素材"}},
		{"timeline", domain.Row{"id": id("program-timeline"), "name": title, "timebase": 1000, "frame_rate": domain.Row{"numerator": 25, "denominator": 1}}},
		{"brief", domain.Row{"id": id("program-brief"), "goal": r.Input.Goal, "audience": r.Input.Audience, "channel": "podcast", "duration_seconds": (durationTick + 999) / 1000, "deliverables": []any{"节目音频", "字幕与文稿", "章节", "片段", "可编辑封面", "源工程"}}},
		{"entity", domain.Row{"id": id("source-entity"), "type": sourceKind, "title": r.Source.Title + " · 固定原音", "content": "独立节目使用的原录音引用；原录音未改写。", "properties": sourceProperties}},
		{"take", domain.Row{"id": id("source-take"), "entity_id": id("source-entity"), "asset_id": r.Source.Media.AssetID, "label": "原录音固定版本", "status": "accepted", "selected": true, "provenance": domain.Row{"method": domain.InterviewMethodProfileV1, "invocationId": r.InvocationID, "sourceDigest": r.Source.Digest, "sourceBranchId": oldCommand.BranchID, "sourceEntityId": r.Source.Media.EntityID, "sourceTakeId": r.Source.Media.TakeID, "sourceTranscriptId": r.Source.Selection.TranscriptID, "sourceTranscriptRevision": r.Source.Selection.Revision, "originalSHA256": r.Source.Media.SHA256}}},
	}
	for _, v := range rows {
		if e = x.insert(v.kind, v.row); e != nil {
			return out, e
		}
	}
	source := r.Source.Media
	source.EntityID = id("source-entity")
	source.TakeID = id("source-take")
	source.EntityRevision = 1
	source.TakeRevision = 1
	if e = x.insert("transcript", domain.Row{"id": id("source-transcript"), "source": asRow(source), "document": asRow(r.Source.Document), "original_document": asRow(r.Source.OriginalDocument)}); e != nil {
		return out, e
	}
	spec := domain.PaperEditSpec{SchemaVersion: 1, Name: title, StartTick: 0, Entries: []domain.PaperEditEntry{}}
	segments := map[string]domain.TranscriptSegment{}
	for _, seg := range r.Source.Document.Segments {
		segments[seg.ID] = seg
	}
	for _, chapter := range chapters {
		for _, segment := range chapter.SegmentIDs {
			seg := segments[segment]
			spec.Entries = append(spec.Entries, domain.PaperEditEntry{ID: id("entry:" + segment), SegmentID: segment, SourceStartTick: seg.StartTick, SourceEndTick: seg.EndTick})
		}
	}
	plan, e := BuildPaperEdit(r.Source.Document, source, spec, nil)
	if e != nil {
		return out, e
	}
	if !plan.Ready {
		return out, domain.E("interview_source_unconfirmed", "原区间纸剪仍有阻塞检查")
	}
	checks, e := domain.InterviewReviewChecksV1(r.Input, r.Source, r.Proposal)
	if e != nil {
		return out, e
	}
	checked := map[string]bool{}
	for _, check := range checks {
		checked[check.ID] = true
	}
	links := []domain.InterviewCheckLinkV1{}
	acknowledged := []string{}
	for _, diagnostic := range plan.Diagnostics {
		checkID := ""
		for i, clip := range plan.Clips {
			if i > 0 && diagnostic.ID == "cut:"+plan.Clips[i-1].EntryID+":"+clip.EntryID {
				checkID = "cut:" + plan.Clips[i-1].SegmentID + ":" + clip.SegmentID
			}
			for _, seg := range r.Source.Document.Segments {
				if diagnostic.ID == "overlap:"+clip.EntryID+":"+seg.ID {
					checkID = "overlap:" + clip.SegmentID + ":" + seg.ID
				}
			}
		}
		if diagnostic.Blocking || !checked[checkID] {
			return out, domain.E("interview_review_required", "原纸剪诊断没有对应已核对的语境检查")
		}
		links = append(links, domain.InterviewCheckLinkV1{DiagnosticID: diagnostic.ID, ReviewCheckID: checkID})
		acknowledged = append(acknowledged, diagnostic.ID)
	}
	if e = x.insert("paperEdit", domain.Row{"id": id("program-paper"), "transcript_id": id("source-transcript"), "transcript_revision": 1, "source": asRow(source), "transcript_document": asRow(r.Source.Document), "specification": asRow(spec)}); e != nil {
		return out, e
	}
	c, e := loadPaperContext(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, id("source-transcript"))
	if e != nil {
		return out, e
	}
	proposal, e := one(x.ctx, x.tx, "paper_edits", id("program-paper"), x.c.ProjectID, false)
	if e != nil {
		return out, e
	}
	// Reuse the original paperEdit.apply implementation and its exact source,
	// usage, caption and diagnostic checks. Created rows have revision1 here.
	for _, created := range []string{id("source-entity"), id("source-take"), id("source-transcript"), id("program-paper")} {
		x.c.ExpectedRevisions[created] = 1
	}
	x.c.Payload = marshalJSON(domain.Row{"id": id("program-paper"), "previewDigest": paperDigest(plan, c.expected(proposal)), "acknowledgedDiagnosticIds": acknowledged})
	if e = x.applyPaperEdit(); e != nil {
		return out, e
	}
	x.c.Payload = oldCommand.Payload
	var content strings.Builder
	fmt.Fprintf(&content, "# %s\n\n%s\n\n来源 SHA256 %s\n\n", title, r.Input.Goal, r.Source.Media.SHA256)
	var at int64
	for _, chapter := range chapters {
		fmt.Fprintf(&content, "## %02d:%02d %s\n\n%s\n\n", at/60000, (at/1000)%60, chapter.Title, chapter.Synopsis)
		for _, segment := range chapter.SegmentIDs {
			seg := segments[segment]
			fmt.Fprintf(&content, "%s\n\n", seg.Text)
			at += seg.EndTick - seg.StartTick
		}
	}
	titleLines, titleSize, e := interviewCoverLayout(r.Proposal.Cover.Title, 920, 440, 74, 24, 1.25)
	if e != nil {
		return out, e
	}
	subtitleLines, subtitleSize, e := interviewCoverLayout(r.Proposal.Cover.Subtitle, 920, 184, 26, 18, 1.4)
	if e != nil {
		return out, e
	}
	cover := domain.Row{"schemaVersion": 1, "width": 1080, "height": 1080, "background": "#102824", "elements": []any{
		map[string]any{"id": id("cover-label"), "type": "text", "x": 80, "y": 96, "width": 920, "height": 72, "opacity": 1, "text": "ORAFO / 播客节目", "fontFamily": "Noto Sans CJK SC", "fontSize": 28, "fontWeight": 500, "lineHeight": 1.4, "color": "#a8c1b9"},
		map[string]any{"id": id("cover-title"), "type": "text", "x": 80, "y": 280, "width": 920, "height": 440, "opacity": 1, "text": titleLines, "fontFamily": "Noto Sans CJK SC", "fontSize": titleSize, "fontWeight": 700, "lineHeight": 1.25, "color": "#f8f3dc"},
		map[string]any{"id": id("cover-subtitle"), "type": "text", "x": 80, "y": 804, "width": 920, "height": 184, "opacity": 1, "text": subtitleLines, "fontFamily": "Noto Sans CJK SC", "fontSize": subtitleSize, "fontWeight": 400, "lineHeight": 1.4, "color": "#a8c1b9"},
	}}
	if e = domain.ValidateEntityProperties("design", cover); e != nil {
		return out, e
	}
	for _, v := range []struct {
		key, kind, title, content string
		props                     domain.Row
		xpos, ypos                float64
	}{
		{"program-note", "note", title + " · 章节与文稿", content.String(), domain.Row{"schemaVersion": 1}, 360, 0},
		{"program-sequence", "sequence", title, "独立节目时间线，保留完整源时间和原录音版本。", domain.Row{"schemaVersion": 1, "durationSeconds": float64(plan.EndTick) / 1000}, 0, 0},
		{"program-cover", "design", title + " · 可编辑封面", "", cover, 720, 0},
	} {
		if e = x.insert("entity", domain.Row{"id": id(v.key), "type": v.kind, "title": v.title, "content": v.content, "properties": v.props}); e != nil {
			return out, e
		}
		boardKey := map[string]string{"program-note": "board:note", "program-sequence": "board:sequence", "program-cover": "board:cover"}[v.key]
		if e = x.insert("boardItem", domain.Row{"id": id(boardKey), "board_id": id("program-board"), "entity_id": id(v.key), "x": v.xpos, "y": v.ypos}); e != nil {
			return out, e
		}
	}
	if e = x.insert("boardItem", domain.Row{"id": id("board:source"), "board_id": id("program-board"), "entity_id": id("source-entity"), "x": 0, "y": 288}); e != nil {
		return out, e
	}
	out = domain.InterviewSequencePlanV1{Key: "program", BranchID: id("program-branch"), TimelineID: id("program-timeline"), Paper: plan, CheckLinks: links}
	return out, nil
}
func interviewCoverLayout(text string, width, height, maxSize, minSize int, lineHeight float64) (string, int, error) {
	// Complete reviewed copy is retained. Layout only adds line breaks and
	// chooses a conservative CJK cell size. The cover remains editable; actual
	// rendered cover acceptance belongs to the subsequent delivery stage.
	for size := maxSize; size >= minSize; size-- {
		columns := width / size
		lines := []string{}
		for _, paragraph := range strings.Split(text, "\n") {
			runes := []rune(paragraph)
			for len(runes) > columns {
				lines = append(lines, string(runes[:columns]))
				runes = runes[columns:]
			}
			lines = append(lines, string(runes))
		}
		if float64(len(lines)*size)*lineHeight <= float64(height) {
			return strings.Join(lines, "\n"), size, nil
		}
	}
	return "", 0, domain.E("interview_cover_overflow", "完整封面文案无法在可读字号内排下，请减少显式换行或修改文案")
}
