package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type resegmentFixture struct {
	filmPGFixture
	target                                  domain.FilmEntityRefV1
	transcript, asset, take, usage, caption string
	original                                domain.TranscriptDocument
}

func resegmentPG(t *testing.T, multi bool) resegmentFixture {
	t.Helper()
	return makeResegmentSource(t, filmPG(t), multi)
}
func makeResegmentSource(t *testing.T, f filmPGFixture, multi bool) resegmentFixture {
	f.source.Usage = nil
	audio, asset, take, usage := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	target := domain.FilmEntityRefV1{EntityID: audio}
	c, _ := f.step(t, "auxiliary-create", target, domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "手动拆合原声", Content: "人工回听测试；无提供方请求"})
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	target.Revision = 1
	imp := envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "metadata-only-20s.wav", "mime_type": "audio/wav", "size": 1, "sha256": strings.Repeat("b", 64), "storage_key": "test-only/" + asset, "duration_ms": 20000}, "take": domain.Row{"id": take, "entity_id": audio, "asset_id": asset, "label": "synthetic ASR metadata"}}, []string{audio}, nil)
	if _, e := f.store.Execute(f.ctx, f.actor, imp); e != nil {
		t.Fatal(e)
	}
	snap := f.snapshot(t)
	track := ""
	for _, v := range snap.Tracks {
		if domain.String(v, "kind") == "audio" {
			track = domain.String(v, "id")
		}
	}
	insert, _ := f.step(t, "usage-upsert", target, domain.FilmUsageUpsertInputV1{UsageID: usage, TimelineID: domain.String(snap.Timeline, "id"), TrackID: track, TakeID: take, StartTick: int64(len(snap.Clips)) * 20000, DurationTick: 20000, Volume: 1})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, insert); e != nil {
		t.Fatal(e)
	}
	start := envelope(f.actor, f.project, "transcript.start", domain.Row{"entityId": audio, "takeId": take, "startTick": 0, "endTick": 20000, "language": "zh", "granularity": "sentence"}, []string{audio}, map[string]int64{audio: 1, take: 1})
	if _, e := f.store.Execute(f.ctx, f.actor, start); e != nil {
		t.Fatal(e)
	}
	var source []byte
	if e := f.store.Pool.QueryRow(f.ctx, `SELECT source FROM transcription_jobs WHERE id=$1`, start.CommandID).Scan(&source); e != nil {
		t.Fatal(e)
	}
	confidence := 0.91
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s1", Label: "原声"}}, Segments: []domain.TranscriptSegment{{ID: domain.ID(), StartTick: 120, EndTick: 18200, Text: "四句话的原始合并识别。", SpeakerID: "s1", Alignment: "provider", Confidence: &confidence}}}
	if multi {
		doc.Segments = []domain.TranscriptSegment{}
		for i := 0; i < 3; i++ {
			doc.Segments = append(doc.Segments, domain.TranscriptSegment{ID: domain.ID(), StartTick: int64(i * 5000), EndTick: int64((i + 1) * 5000), Text: "原识别", SpeakerID: "s1", Alignment: "provider", Confidence: &confidence})
		}
	}
	if _, e := f.store.Pool.Exec(f.ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document,original_document) VALUES($1,$2,$3,$4,$5,$6,$6)`, start.CommandID, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, source, doc); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(f.ctx, `UPDATE transcription_jobs SET receipt='{"fixtureOnly":true,"providerCalls":0}',state='ready' WHERE id=$1`, start.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(f.ctx, `INSERT INTO transcript_revisions(id,transcript_id,workspace_id,project_id,branch_id,transcript_revision,document,actor_id,reason) VALUES($1,$2,$3,$4,$5,1,$6,$7,'synthetic provider fixture')`, domain.ID(), start.CommandID, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, doc, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	f.source.Usage = &domain.FilmUsageRefV1{ID: usage, Revision: 1, TakeID: take}
	captionCommand, _ := f.step(t, "transcript-apply-captions", target, domain.FilmTranscriptApplyCaptionsInputV1{TranscriptID: start.CommandID, UsageID: usage, SegmentIDs: []string{doc.Segments[0].ID}, ReplaceCaptionIDs: []string{}})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, captionCommand); e != nil {
		t.Fatal(e)
	}
	return resegmentFixture{f, target, start.CommandID, asset, take, usage, domain.FilmDerivedID(captionCommand.CommandID, "transcript-apply-captions", "caption/"+doc.Segments[0].ID), doc}
}
func (f resegmentFixture) split() domain.TranscriptResegmentV1 {
	old := f.original.Segments[0].ID
	return domain.TranscriptResegmentV1{SourceSegmentIDs: []string{old}, ConfirmTiming: true, Segments: []domain.TranscriptResegmentSegmentV1{
		{ID: domain.ID(), SourceSegmentIDs: []string{old}, StartTick: 120, EndTick: 4000, Text: "第一句。", SpeakerID: "s1"},
		{ID: domain.ID(), SourceSegmentIDs: []string{old}, StartTick: 4100, EndTick: 8000, Text: "第二句。", SpeakerID: "s1"},
		{ID: domain.ID(), SourceSegmentIDs: []string{old}, StartTick: 8100, EndTick: 14000, Text: "第三句。", SpeakerID: "s1"},
		{ID: domain.ID(), SourceSegmentIDs: []string{old}, StartTick: 15000, EndTick: 18280, Text: "第四句。", SpeakerID: "s1"}}}
}
func (f resegmentFixture) input(r domain.TranscriptResegmentV1) domain.FilmTranscriptCorrectInputV1 {
	return domain.FilmTranscriptCorrectInputV1{TranscriptID: f.transcript, Resegment: &r, Reason: "测试作者已回听并手填确认每句时间"}
}
func (f resegmentFixture) read(t *testing.T, table, id string) domain.Row {
	t.Helper()
	r, e := one(f.ctx, f.store.Pool, table, id, f.project.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func (f resegmentFixture) preview(t *testing.T, r domain.TranscriptResegmentV1) (domain.FilmStepPreviewV1, error) {
	t.Helper()
	raw, _ := json.Marshal(f.input(r))
	return f.store.PreviewFilmStep(f.ctx, f.actor, f.project.ID, domain.FilmStepRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Source: f.source, Operation: domain.FilmStepOperationV1{Kind: "transcript-correct", Target: f.target, Input: raw}})
}
func TestTranscriptResegmentPGSplitPreservesOriginalAndFullCompanions(t *testing.T) {
	f := resegmentPG(t, false)
	before := f.read(t, "transcripts", f.transcript)
	job := f.read(t, "transcription_jobs", f.transcript)
	caption := f.read(t, "captions", f.caption)
	request := f.split()
	c, p := f.step(t, "transcript-correct", f.target, f.input(request))
	if !reflect.DeepEqual(before, f.read(t, "transcripts", f.transcript)) || !reflect.DeepEqual(caption, f.read(t, "captions", f.caption)) {
		t.Fatal("preview wrote")
	}
	seen := map[string]bool{}
	for _, v := range p.Plan.Changes {
		seen[v.ResourceType+":"+v.ResourceID] = true
	}
	if len(seen) != 2 || !seen["transcript:"+f.transcript] || !seen["caption:"+f.caption] {
		t.Fatal("incomplete change group", seen)
	}
	reads := map[string]bool{}
	for _, v := range p.Plan.ReadResources {
		reads[v.ResourceType+":"+v.ResourceID] = true
	}
	if !reads["take:"+f.take] || !reads["asset:"+f.asset] {
		t.Fatal("asset bound not pinned")
	}
	result, e := f.store.Execute(f.ctx, f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	after := f.read(t, "transcripts", f.transcript)
	d, _, e := decodeTranscript(after)
	if e != nil {
		t.Fatal(e)
	}
	if len(d.Segments) != 4 || d.Segments[3].EndTick != 18280 {
		t.Fatal(d)
	}
	for _, s := range d.Segments {
		if s.Alignment != "human_checked" || s.Confidence != nil {
			t.Fatal("fabricated ASR", s)
		}
	}
	if !reflect.DeepEqual(before["source"], after["source"]) || !reflect.DeepEqual(before["original_document"], after["original_document"]) || !reflect.DeepEqual(job, f.read(t, "transcription_jobs", f.transcript)) {
		t.Fatal("original mutated")
	}
	nextCaption := f.read(t, "captions", f.caption)
	if asRow(nextCaption["source_anchor"])["needsReview"] != true || caption["text"] != nextCaption["text"] || caption["start_tick"] != nextCaption["start_tick"] || caption["end_tick"] != nextCaption["end_tick"] {
		t.Fatal("caption overwritten")
	}
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	accepted := receipt.(domain.FilmStepAcceptedReceiptV1)
	payload, e := domain.DecodeFilmStepPayload(accepted.Request.Payload)
	if e != nil {
		t.Fatal(e)
	}
	var input domain.FilmTranscriptCorrectInputV1
	if e = json.Unmarshal(payload.Request.Operation.Input, &input); e != nil || !reflect.DeepEqual(input.Resegment, &request) {
		t.Fatal("lineage lost", e)
	}
	replay, e := f.store.Execute(f.ctx, f.actor, c)
	if e != nil || !replay.Replayed {
		t.Fatal("replay", e)
	}
	filmWire(t, "resegment-preview", p)
	filmWire(t, "resegment-command", c)
	filmWire(t, "resegment-post-result", result)
	filmWire(t, "resegment-accepted", receipt)
	// Merge all four current IDs back to a new human segment; provider original stays immutable.
	ids := []string{}
	for _, s := range d.Segments {
		ids = append(ids, s.ID)
	}
	merge := domain.TranscriptResegmentV1{SourceSegmentIDs: ids, ConfirmTiming: true, Segments: []domain.TranscriptResegmentSegmentV1{{ID: domain.ID(), SourceSegmentIDs: ids, StartTick: 120, EndTick: 18280, Text: "明确合并后的四句话。", SpeakerID: "s1"}}}
	mc, _ := f.step(t, "transcript-correct", f.target, f.input(merge))
	if _, e = f.store.Execute(f.ctx, f.actor, mc); e != nil {
		t.Fatal("merge", e)
	}
	merged, _, _ := decodeTranscript(f.read(t, "transcripts", f.transcript))
	if len(merged.Segments) != 1 || merged.Segments[0].ID == f.original.Segments[0].ID {
		t.Fatal("merge identity")
	}
}
func TestTranscriptResegmentPGRejectInvalidSpanTimeAndIdentity(t *testing.T) {
	f := resegmentPG(t, false)
	before := f.read(t, "transcripts", f.transcript)
	cases := map[string]func(*domain.TranscriptResegmentV1){
		"unconfirmed":        func(r *domain.TranscriptResegmentV1) { r.ConfirmTiming = false },
		"negative":           func(r *domain.TranscriptResegmentV1) { r.Segments[0].StartTick = -1 },
		"outside request":    func(r *domain.TranscriptResegmentV1) { r.Segments[3].EndTick = 20001 },
		"overlap":            func(r *domain.TranscriptResegmentV1) { r.Segments[1].StartTick = 3999 },
		"old id":             func(r *domain.TranscriptResegmentV1) { r.Segments[0].ID = f.original.Segments[0].ID },
		"duplicate id":       func(r *domain.TranscriptResegmentV1) { r.Segments[1].ID = r.Segments[0].ID },
		"foreign origin":     func(r *domain.TranscriptResegmentV1) { r.Segments[0].SourceSegmentIDs = []string{domain.ID()} },
		"draft origin":       func(r *domain.TranscriptResegmentV1) { r.Segments[1].SourceSegmentIDs = []string{r.Segments[0].ID} },
		"empty origin":       func(r *domain.TranscriptResegmentV1) { r.Segments[0].SourceSegmentIDs = []string{} },
		"unknown speaker":    func(r *domain.TranscriptResegmentV1) { r.Segments[0].SpeakerID = "unknown" },
		"text exceeds limit": func(r *domain.TranscriptResegmentV1) { r.Segments[0].Text = strings.Repeat("字", 10001) },
		"empty text":         func(r *domain.TranscriptResegmentV1) { r.Segments[0].Text = "  " },
		"duplicate origins": func(r *domain.TranscriptResegmentV1) {
			r.Segments[0].SourceSegmentIDs = append(r.Segments[0].SourceSegmentIDs, r.SourceSegmentIDs[0])
		},
	}
	for name, modify := range cases {
		t.Run(name, func(t *testing.T) {
			r := f.split()
			modify(&r)
			if _, e := f.preview(t, r); e == nil {
				t.Fatal("invalid accepted")
			}
			if !reflect.DeepEqual(before, f.read(t, "transcripts", f.transcript)) {
				t.Fatal("failed preview wrote")
			}
		})
	}
	// Independent actual-asset bound must not trust a stale source duration snapshot.
	if _, e := f.store.Pool.Exec(f.ctx, `UPDATE assets SET duration_ms=18250 WHERE id=$1`, f.asset); e != nil {
		t.Fatal(e)
	}
	if _, e := f.preview(t, f.split()); e == nil {
		t.Fatal("past actual asset accepted")
	}
}
func TestTranscriptResegmentPGConsecutivePartialSpanAndOutsideRows(t *testing.T) {
	f := resegmentPG(t, true)
	old := f.original.Segments
	r := domain.TranscriptResegmentV1{SourceSegmentIDs: []string{old[0].ID, old[2].ID}, ConfirmTiming: true, Segments: []domain.TranscriptResegmentSegmentV1{{ID: domain.ID(), SourceSegmentIDs: []string{old[0].ID, old[2].ID}, StartTick: 0, EndTick: 15000, Text: "非法跨段", SpeakerID: "s1"}}}
	if _, e := f.preview(t, r); e == nil {
		t.Fatal("nonconsecutive accepted")
	}
	r.SourceSegmentIDs = []string{old[1].ID}
	r.Segments[0].SourceSegmentIDs = r.SourceSegmentIDs
	r.Segments[0].StartTick = 5000
	r.Segments[0].EndTick = 10000
	c, _ := f.step(t, "transcript-correct", f.target, f.input(r))
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	d, _, _ := decodeTranscript(f.read(t, "transcripts", f.transcript))
	if !reflect.DeepEqual(d.Segments[0], old[0]) || !reflect.DeepEqual(d.Segments[2], old[2]) {
		t.Fatal("outside span changed")
	}
	r.SourceSegmentIDs = []string{d.Segments[1].ID}
	r.Segments[0].ID = domain.ID()
	r.Segments[0].SourceSegmentIDs = r.SourceSegmentIDs
	r.Segments[0].StartTick = 4900
	if _, e := f.preview(t, r); e == nil {
		t.Fatal("crossed untouched neighbor")
	}
}
func TestTranscriptResegmentPGConcurrentOriginalAndDurableStale(t *testing.T) {
	f := resegmentPG(t, false)
	c, _ := f.step(t, "transcript-correct", f.target, f.input(f.split()))
	stale, _ := f.step(t, "transcript-correct", f.target, f.input(f.split()))
	var wg sync.WaitGroup
	results := make(chan domain.Result, 6)
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); r, e := f.store.Execute(f.ctx, f.actor, c); results <- r; errs <- e }()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	committed := 0
	for r := range results {
		if !r.Replayed {
			committed++
		}
	}
	if committed != 1 {
		t.Fatal("duplicate commit", committed)
	}
	if _, e := f.store.Execute(f.ctx, f.actor, stale); e == nil {
		t.Fatal("stale accepted")
	}
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, stale.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	rejected, ok := receipt.(domain.FilmStepRejectedReceiptV1)
	if !ok || rejected.State != "rejected" {
		t.Fatal("no durable original rejection", receipt)
	}
	filmWire(t, "resegment-stale-rejected", receipt)
}

func (f resegmentFixture) undoInput(id string) domain.FilmTranscriptCorrectInputV1 {
	return domain.FilmTranscriptCorrectInputV1{TranscriptID: f.transcript, UndoOriginalCommandID: id, Reason: "作者明确撤回本次分句"}
}
func (f resegmentFixture) undoPreview(t *testing.T, id string) (domain.FilmStepPreviewV1, error) {
	t.Helper()
	raw, _ := json.Marshal(f.undoInput(id))
	return f.store.PreviewFilmStep(f.ctx, f.actor, f.project.ID, domain.FilmStepRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Source: f.source, Operation: domain.FilmStepOperationV1{Kind: "transcript-correct", Target: f.target, Input: raw}})
}
func TestTranscriptResegmentPGUndoHistoryIDsAndIndependentU2(t *testing.T) {
	f := resegmentPG(t, false)
	u2 := makeResegmentSource(t, f.filmPGFixture, false)
	independent := map[string]domain.Row{}
	for table, id := range map[string]string{"transcripts": u2.transcript, "captions": u2.caption, "clips": u2.usage, "transcription_jobs": u2.transcript} {
		independent[table] = f.read(t, table, id)
	}
	original := f.read(t, "transcripts", f.transcript)
	caption := f.read(t, "captions", f.caption)
	request := f.split()
	c, _ := f.step(t, "transcript-correct", f.target, f.input(request))
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	undo, preview := f.step(t, "transcript-correct", f.target, f.undoInput(c.CommandID))
	var already *string
	if e := f.store.Pool.QueryRow(f.ctx, `SELECT undone_by::text FROM commands WHERE id=$1`, c.CommandID).Scan(&already); e != nil || already != nil {
		t.Fatal("preview undid command", e)
	}
	if len(preview.Plan.Changes) != 2 {
		t.Fatal("undo omitted companion")
	}
	result, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, undo)
	if e != nil {
		t.Fatal("undo", e)
	}
	after := f.read(t, "transcripts", f.transcript)
	afterCaption := f.read(t, "captions", f.caption)
	if !reflect.DeepEqual(original["document"], after["document"]) || !reflect.DeepEqual(original["original_document"], after["original_document"]) || !reflect.DeepEqual(caption["source_anchor"], afterCaption["source_anchor"]) {
		t.Fatal("incomplete undo")
	}
	for table, id := range map[string]string{"transcripts": u2.transcript, "captions": u2.caption, "clips": u2.usage, "transcription_jobs": u2.transcript} {
		if !reflect.DeepEqual(independent[table], f.read(t, table, id)) {
			t.Fatal("source-independent U2 changed", table)
		}
	}
	oldReceipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	old := oldReceipt.(domain.FilmStepAcceptedReceiptV1)
	if old.UndoneBy == nil || *old.UndoneBy != undo.CommandID {
		t.Fatal("undo marker lost")
	}
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, undo.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	filmWire(t, "resegment-undo-preview", preview)
	filmWire(t, "resegment-undo-command", undo)
	filmWire(t, "resegment-undo-post-result", result)
	filmWire(t, "resegment-undo-accepted", receipt)
	filmWire(t, "resegment-original-after-undo", oldReceipt)
	if _, e := f.preview(t, request); e == nil {
		t.Fatal("undone segment identity reused")
	}
	if _, e := f.undoPreview(t, undo.CommandID); e == nil {
		t.Fatal("recursive undo accepted")
	}
	if _, e := f.undoPreview(t, c.CommandID); e == nil {
		t.Fatal("second undo accepted")
	}
	if _, e := f.preview(t, f.split()); e != nil {
		t.Fatal("fresh IDs after undo rejected", e)
	}
}
func TestTranscriptResegmentPGUndoRejectsOldPatchOtherActorAndABA(t *testing.T) {
	for _, resource := range []string{"transcript", "caption"} {
		t.Run(resource+" ABA", func(t *testing.T) {
			f := resegmentPG(t, false)
			request := f.split()
			c, _ := f.step(t, "transcript-correct", f.target, f.input(request))
			if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
				t.Fatal(e)
			}
			pending, _ := f.step(t, "transcript-correct", f.target, f.undoInput(c.CommandID))
			if resource == "transcript" {
				for _, text := range []string{"后续不同文字", request.Segments[0].Text} {
					cc, _ := f.step(t, "transcript-correct", f.target, domain.FilmTranscriptCorrectInputV1{TranscriptID: f.transcript, Patches: []domain.TranscriptSegmentPatch{{ID: request.Segments[0].ID, Text: &text, ConfirmTiming: true}}, Reason: "后续明确校正"})
					if _, e := f.store.Execute(f.ctx, f.actor, cc); e != nil {
						t.Fatal(e)
					}
				}
			} else {
				caption := f.read(t, "captions", f.caption)
				for _, text := range []string{"后续不同字幕", domain.String(caption, "text")} {
					cc, _ := f.step(t, "caption-upsert", f.target, domain.FilmCaptionUpsertInputV1{CaptionID: f.caption, StartTick: 120, EndTick: 18200, Text: text})
					if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, cc); e != nil {
						t.Fatal(e)
					}
				}
			}
			before := f.read(t, "transcripts", f.transcript)
			beforeCaption := f.read(t, "captions", f.caption)
			if _, e := f.undoPreview(t, c.CommandID); e == nil {
				t.Fatal("ABA undo accepted")
			}
			if _, e := f.store.Execute(f.ctx, f.actor, pending); e == nil {
				t.Fatal("stale undo applied")
			}
			if !reflect.DeepEqual(before, f.read(t, "transcripts", f.transcript)) || !reflect.DeepEqual(beforeCaption, f.read(t, "captions", f.caption)) {
				t.Fatal("blocked undo mutated")
			}
		})
	}
	f := resegmentPG(t, false)
	text := "旧patch校正"
	patch, _ := f.step(t, "transcript-correct", f.target, domain.FilmTranscriptCorrectInputV1{TranscriptID: f.transcript, Patches: []domain.TranscriptSegmentPatch{{ID: f.original.Segments[0].ID, Text: &text}}, Reason: "旧文字修改"})
	if _, e := f.store.Execute(f.ctx, f.actor, patch); e != nil {
		t.Fatal(e)
	}
	if _, e := f.undoPreview(t, patch.CommandID); e == nil {
		t.Fatal("old patch masqueraded as resegment")
	}
	split, _ := f.step(t, "transcript-correct", f.target, f.input(f.split()))
	if _, e := f.store.Execute(f.ctx, f.actor, split); e != nil {
		t.Fatal(e)
	}
	other := f
	other.actor = collabMember(t, f.store, f.actor, "editor")
	if _, e := other.undoPreview(t, split.CommandID); e == nil {
		t.Fatal("other actor undo accepted")
	}
}

func TestTranscriptResegmentPGDistinctConcurrentOnlyOnePlanCommits(t *testing.T) {
	f := resegmentPG(t, false)
	a, _ := f.step(t, "transcript-correct", f.target, f.input(f.split()))
	b, _ := f.step(t, "transcript-correct", f.target, f.input(f.split()))
	type outcome struct {
		id  string
		err error
	}
	ch := make(chan outcome, 2)
	gate := make(chan struct{})
	for _, c := range []domain.Command{a, b} {
		go func(c domain.Command) {
			<-gate
			_, e := f.store.Execute(f.ctx, f.actor, c)
			ch <- outcome{c.CommandID, e}
		}(c)
	}
	close(gate)
	winners := 0
	for i := 0; i < 2; i++ {
		o := <-ch
		if o.err == nil {
			winners++
		} else {
			r, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, o.id)
			if e != nil {
				t.Fatal(e)
			}
			if _, ok := r.(domain.FilmStepRejectedReceiptV1); !ok {
				t.Fatal("race loser lacks durable original receipt")
			}
		}
	}
	if winners != 1 {
		t.Fatal("same base accepted twice", winners)
	}
}
