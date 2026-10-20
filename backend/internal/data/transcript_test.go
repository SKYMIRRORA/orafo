package data

import (
	"context"
	"orafo/internal/domain"
	"testing"
)

func TestTranscriptCorrectionCaptionsCASAndScope(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	snap := f.snapshot(t)
	c := envelope(p, pr, "transcript.start", domain.Row{"entityId": f.entity, "takeId": f.take, "startTick": 1000, "endTick": 5000, "language": "zh", "granularity": "sentence"}, []string{f.entity}, map[string]int64{f.entity: 1, f.take: 1})
	if _, e := s.Execute(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	if v, e := s.Execute(ctx, p, c); e != nil || !v.Replayed {
		t.Fatalf("start replay: %v", e)
	}
	if _, e := s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": c.CommandID}, nil, nil)); errorCode(e) != "not_undoable" {
		t.Fatalf("paid job undo: %v", e)
	}
	var sourceBytes []byte
	if e := s.Pool.QueryRow(ctx, `SELECT source FROM transcription_jobs WHERE id=$1`, c.CommandID).Scan(&sourceBytes); e != nil {
		t.Fatal(e)
	}
	segment := domain.ID()
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Segments: []domain.TranscriptSegment{{ID: segment, StartTick: 2000, EndTick: 3000, Text: "原话", SpeakerID: "s1", Alignment: "provider"}}, Speakers: []domain.TranscriptSpeaker{{ID: "s1", Label: "说话人1"}}}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document) VALUES($1,$2,$3,$4,$5,$6)`, c.CommandID, p.WorkspaceID, pr.ID, pr.BranchID, sourceBytes, sqlValue(asRow(doc))); e != nil {
		t.Fatal(e)
	}
	apply := func() domain.Command {
		snap = f.snapshot(t)
		cmd := envelope(p, pr, "transcript.applyCaptions", domain.Row{"id": c.CommandID, "usageId": f.a, "segmentIds": []string{segment}}, []string{f.entity}, map[string]int64{c.CommandID: 1, f.a: 1, pr.TimelineID: int64(domain.Number(snap.Timeline, "revision")), pr.ID: snap.Project.Revision})
		cmd.Scope.UsageIDs = []string{f.a}
		return cmd
	}
	if _, e := s.Execute(ctx, p, apply()); errorCode(e) != "lease_required" {
		t.Fatalf("no timeline lease accepted: %v", e)
	}
	if _, e := executeWithEditLeases(t, s, ctx, p, apply()); e != nil {
		t.Fatal(e)
	}
	snap = f.snapshot(t)
	if len(snap.Captions) != 1 || domain.Number(snap.Captions[0], "startTick") != 1000 || domain.Number(snap.Captions[0], "endTick") != 2000 {
		t.Fatalf("mapped captions: %+v", snap.Captions)
	}
	otherBefore := snap.Clips[1]
	if e := ValidateCaptionSources(snap); e != nil {
		t.Fatalf("fresh caption rejected: %v", e)
	}
	correct := envelope(p, pr, "transcript.correct", domain.Row{"id": c.CommandID, "patches": []domain.TranscriptSegmentPatch{{ID: segment, Text: ptr("校正后的原话")}}, "reason": "更正误识别"}, []string{f.entity}, map[string]int64{c.CommandID: 1})
	if _, e := s.Execute(ctx, p, correct); e != nil {
		t.Fatalf("ordinary correction incorrectly needs timeline lease: %v", e)
	}
	row, e := one(ctx, s.Pool, "transcripts", c.CommandID, pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	d, _, e := decodeTranscript(row)
	if e != nil {
		t.Fatal(e)
	}
	if d.Segments[0].StartTick != 2000 || d.Segments[0].EndTick != 3000 || d.Segments[0].Alignment != "text_changed" {
		t.Fatalf("text correction changed timing: %+v", d)
	}
	snap = f.snapshot(t)
	anchor := asRow(snap.Captions[0]["sourceAnchor"])
	if anchor["needsReview"] != true || snap.Captions[0]["text"] != "原话" {
		t.Fatal("stale subtitle silently updated")
	}
	if errorCode(ValidateCaptionSources(snap)) != "caption_review_required" {
		t.Fatal("stale subtitle accepted for export")
	}
	if domain.String(otherBefore, "takeId") != domain.String(snap.Clips[1], "takeId") {
		t.Fatal("other usage changed")
	}
	correct.CommandID = domain.ID()
	if _, e = s.Execute(ctx, p, correct); errorCode(e) != "revision_conflict" {
		t.Fatalf("stale correction accepted: %v", e)
	}
	bad := p
	bad.WorkspaceID = domain.ID()
	if _, e = s.ListTranscriptions(ctx, bad, pr.ID, pr.BranchID, ""); errorCode(e) != "not_found" {
		t.Fatal("cross workspace transcript read")
	}
	reader := p
	reader.Role = "reviewer"
	if _, e = s.Execute(ctx, reader, correct); errorCode(e) != "forbidden" {
		t.Fatal("read only correction accepted")
	}
	var revisions int
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM transcript_revisions WHERE transcript_id=$1`, c.CommandID).Scan(&revisions)
	if revisions != 1 {
		t.Fatalf("correction history %d", revisions)
	}
	// Branches carry the editable work and source identity, never another paid job.
	branch := domain.ID()
	snap = f.snapshot(t)
	if _, e = s.Execute(ctx, p, envelope(p, pr, "branch.create", domain.Row{"id": branch, "name": "转录备选"}, []string{f.entity}, map[string]int64{pr.BranchID: snap.Project.BranchHeadRevision})); e != nil {
		t.Fatal(e)
	}
	copy, e := s.SnapshotBranch(ctx, p, pr.ID, branch)
	if e != nil {
		t.Fatal(e)
	}
	if len(copy.Transcripts) != 1 {
		t.Fatal("branch lost transcript")
	}
	_, src, e := decodeTranscript(fromAPI(copy.Transcripts[0]))
	if e != nil || src.EntityID == f.entity || src.TakeID == f.take {
		t.Fatalf("branch retained wrong source ids %+v %v", src, e)
	}
	if _, e = ValidateArchiveGraph(copy); e != nil {
		t.Fatalf("branch graph invalid: %v", e)
	}
	snap = f.snapshot(t)
	assets := map[string]domain.Row{}
	for _, a := range snap.Assets {
		a = fromAPI(a)
		a["storage_key"] = "metadata-fixture-archive"
		assets[domain.String(a, "id")] = a
	}
	imported, e := s.ImportProject(ctx, p, domain.ID(), Hash("transcript-archive"), "导入转录", snap, assets, nil)
	if e != nil {
		t.Fatal(e)
	}
	restored, e := s.Snapshot(ctx, p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(restored.Transcripts) != 1 || len(restored.Captions) != 1 {
		t.Fatal("archive lost transcript or captions")
	}
	anchor = asRow(restored.Captions[0]["sourceAnchor"])
	if domain.String(anchor, "transcriptId") != domain.String(restored.Transcripts[0], "id") || domain.String(anchor, "usageId") == f.a {
		t.Fatal("imported caption source identity was not remapped")
	}
}
func ptr(v string) *string { return &v }
func TestTranscriptRationalMappingAndSourceIsolation(t *testing.T) {
	s := domain.TranscriptSource{TakeID: domain.ID(), Timebase: 1000, StartTick: 10000, EndTick: 20000}
	id := domain.ID()
	d := domain.TranscriptDocument{Segments: []domain.TranscriptSegment{{ID: id, StartTick: 12400, EndTick: 16200, Text: "一句话"}}}
	clip := domain.Row{"take_id": s.TakeID, "source_in_tick": 10000, "start_tick": 2000, "duration_tick": 5000, "source_timebase": 1000, "timebase": 1000, "playback_rate": domain.Row{"numerator": 2, "denominator": 1}}
	out, e := MapTranscriptCaptions(d, s, clip, []string{id})
	if e != nil || len(out) != 1 || out[0].StartTick != 3200 || out[0].EndTick != 5100 {
		t.Fatalf("rate mapping %+v %v", out, e)
	}
	clip["take_id"] = domain.ID()
	if _, e = MapTranscriptCaptions(d, s, clip, []string{id}); errorCode(e) != "source_changed" {
		t.Fatal("unrelated source mapped")
	}
}
