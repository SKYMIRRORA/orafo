package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type filmPGFixture struct {
	storyPGFixture
	source domain.FilmSourceSelectionV1
}

func filmPG(t *testing.T) filmPGFixture {
	f := storyPG(t)
	c, p := f.command(t)
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	var shot string
	for _, e := range p.Plan.Entities {
		if e.Type == "shot" {
			shot = e.ID
		}
	}
	return filmPGFixture{f, domain.FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: p.Plan.ScriptDocumentID, ScriptRevision: 1, OriginOutlineCommandID: c.CommandID, Shot: &domain.FilmEntityRefV1{EntityID: shot, Revision: 1}}}
}
func (f filmPGFixture) step(t *testing.T, kind string, target domain.FilmEntityRefV1, input any) (domain.Command, domain.FilmStepPreviewV1) {
	t.Helper()
	raw, _ := json.Marshal(input)
	r := domain.FilmStepRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Source: f.source, Operation: domain.FilmStepOperationV1{Kind: kind, Target: target, Input: raw}}
	p, e := f.store.PreviewFilmStep(f.ctx, f.actor, f.project.ID, r)
	if e != nil {
		t.Fatal("preview", kind, e)
	}
	c := envelope(f.actor, f.project, domain.FilmStepApply, domain.Row{"request": p.Request, "plan": p.Plan}, nil, p.ExpectedRevisions)
	c.CommandID = r.CommandID
	c.Scope = p.CommandScope
	return c, p
}
func (f filmPGFixture) take(t *testing.T) string {
	t.Helper()
	asset, take := domain.ID(), domain.ID()
	c := envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "explicit-domain-metadata-only.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("a", 64), "storage_key": "domain-test-only/" + asset, "duration_ms": 8000}, "take": domain.Row{"id": take, "entity_id": f.source.Shot.EntityID, "asset_id": asset, "label": "metadata fixture; no provider claim"}}, []string{f.source.Shot.EntityID}, nil)
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	return take
}
func filmWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_FILM_WIRE_DIR")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
		t.Fatal(e)
	}
}
func TestFilmPGPreviewApplyOriginalReceiptsAndReadRole(t *testing.T) {
	f := filmPG(t)
	before := f.snapshot(t)
	target := domain.FilmEntityRefV1{EntityID: domain.ID(), Revision: 0}
	c, p := f.step(t, "auxiliary-create", target, domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "旁白", Content: "本片旁白", X: 20, Y: 30})
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("preview mutated snapshot")
	}
	p2, e := f.store.PreviewFilmStep(f.ctx, f.actor, f.project.ID, p.Request)
	if e != nil || !reflect.DeepEqual(p, p2) {
		t.Fatal("preview not deterministic", e)
	}
	r, e := f.store.Execute(f.ctx, f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	got, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	a := got.(domain.FilmStepAcceptedReceiptV1)
	if !reflect.DeepEqual(a.Result, r) || a.Result.Replayed || !sameTextRevisionJSON(a.Request.Payload, c.Payload) {
		t.Fatal("original receipt")
	}
	if replay, e := f.store.Execute(f.ctx, f.actor, c); e != nil || !replay.Replayed {
		t.Fatal("replay", e)
	}
	viewer := collabMember(t, f.store, f.actor, "viewer")
	if _, e = f.store.FilmStepCommandReceipt(f.ctx, viewer, f.project.ID, f.project.BranchID, c.CommandID); e != nil {
		t.Fatal("read permission", e)
	}
	nf, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, domain.ID())
	if e != nil {
		t.Fatal(e)
	}
	if nf.(domain.FilmStepNotFoundReceiptV1).State != "not_found" {
		t.Fatal(nf)
	}
	if _, e = f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, f.source.OriginOutlineCommandID); errorCode(e) != "idempotency_conflict" {
		t.Fatal("collision", e)
	}
	context, e := f.store.FilmContext(f.ctx, f.actor, f.project.ID, f.project.BranchID, f.source.ScriptDocumentID)
	if e != nil {
		t.Fatal(e)
	}
	if len(context.OrderedShots) != 1 || len(context.Voice) != 1 || context.Readiness.CanDeliver {
		t.Fatal("false readiness", context)
	}
	filmWire(t, "auxiliary-preview", p)
	filmWire(t, "auxiliary-command", c)
	filmWire(t, "auxiliary-post-result", r)
	filmWire(t, "accepted", a)
	filmWire(t, "not-found", nf)
	filmWire(t, "film-context", context)
}
func TestFilmPGSameIDConcurrencyAndDurableCompanionConflict(t *testing.T) {
	f := filmPG(t)
	c, _ := f.step(t, "auxiliary-create", domain.FilmEntityRefV1{EntityID: domain.ID()}, domain.FilmAuxiliaryCreateInputV1{Type: "character", Title: "人物", Content: "造型"})
	var wg sync.WaitGroup
	var mu sync.Mutex
	fresh, replayed := 0, 0
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := f.store.Execute(f.ctx, f.actor, c)
			mu.Lock()
			defer mu.Unlock()
			if e != nil {
				t.Error(e)
			} else if r.Replayed {
				replayed++
			} else {
				fresh++
			}
		}()
	}
	wg.Wait()
	if fresh != 1 || replayed != 5 {
		t.Fatal(fresh, replayed)
	}
	old, next := f.take(t), f.take(t)
	selected := envelope(f.actor, f.project, "take.select", domain.Row{"id": old}, []string{f.source.Shot.EntityID}, map[string]int64{old: 1, f.source.Shot.EntityID: 1})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, selected); e != nil {
		t.Fatal(e)
	}
	snap := f.snapshot(t)
	for _, r := range snap.Entities {
		if domain.String(r, "id") == f.source.Shot.EntityID {
			f.source.Shot.Revision = int64(domain.Number(r, "revision"))
		}
	}
	command, preview := f.step(t, "take-select", *f.source.Shot, domain.FilmTakeSelectInputV1{TakeID: next})
	found := false
	for _, r := range preview.Plan.ReadResources {
		if r.ResourceType == "take" && r.ResourceID == old {
			found = true
		}
	}
	if !found {
		t.Fatal("missing selected companion read")
	}
	// Simulate a concurrent publisher's update of a companion after preview.
	if _, e := f.store.Pool.Exec(f.ctx, `UPDATE takes SET label='concurrent companion change',revision=revision+1 WHERE id=$1`, old); e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	if _, e := f.store.Execute(f.ctx, f.actor, command); errorCode(e) != "film_step_rejected" {
		t.Fatal("durable reject", e)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("rejection changed business facts")
	}
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, command.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	r := receipt.(domain.FilmStepRejectedReceiptV1)
	if r.Code != "film_step_conflict" || r.Retryable {
		t.Fatal(r)
	}
	filmWire(t, "rejected", r)
}
func TestFilmPGUsageReplacementConfinesU1AndUndo(t *testing.T) {
	f := filmPG(t)
	old, next := f.take(t), f.take(t)
	snap := f.snapshot(t)
	track, timeline := "", ""
	for _, r := range snap.Tracks {
		if domain.String(r, "kind") == "video" {
			track = domain.String(r, "id")
			timeline = domain.String(r, "timelineId")
			break
		}
	}
	if timeline == "" {
		timeline = domain.String(snap.Timeline, "id")
	}
	ids := []string{domain.ID(), domain.ID()}
	for i, id := range ids {
		c, p := f.step(t, "usage-upsert", *f.source.Shot, domain.FilmUsageUpsertInputV1{UsageID: id, TimelineID: timeline, TrackID: track, TakeID: old, StartTick: int64(i * 5000), SourceInTick: 1000, DurationTick: 3000, Volume: 0.8})
		r, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, c)
		if e != nil {
			t.Fatal("insert", e)
		}
		if i == 0 {
			filmWire(t, "usage-preview", p)
			filmWire(t, "usage-command", c)
			filmWire(t, "usage-post-result", r)
			receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
			if e != nil {
				t.Fatal(e)
			}
			filmWire(t, "usage-accepted", receipt)
		}
	}
	before := f.snapshot(t)
	var other domain.Row
	for _, r := range before.Clips {
		if domain.String(r, "id") == ids[1] {
			other = r
		}
	}
	f.source.Usage = &domain.FilmUsageRefV1{ID: ids[0], Revision: 1, TakeID: old}
	c, p := f.step(t, "usage-replace", *f.source.Shot, domain.FilmUsageReplaceInputV1{UsageID: ids[0], OldTakeID: old, NewTakeID: next, SourceMap: domain.FilmSourceMapV1{OldStartTick: 0, OldEndTick: 8000, NewStartTick: 0, NewEndTick: 8000, Evidence: "test confirms equal length full-source correspondence"}})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, c); e != nil {
		t.Fatal("replace", e)
	}
	for _, r := range f.snapshot(t).Clips {
		if domain.String(r, "id") == ids[1] && !reflect.DeepEqual(r, other) {
			t.Fatal("U2 changed")
		}
		if domain.String(r, "id") == ids[0] && domain.String(r, "takeId") != next {
			t.Fatal("U1 not replaced")
		}
	}
	f.source.Usage = &domain.FilmUsageRefV1{ID: ids[0], Revision: 2, TakeID: next}
	undo, _ := f.step(t, "usage-replacement-undo", *f.source.Shot, domain.FilmUsageReplacementUndoInputV1{OriginalCommandID: c.CommandID})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, undo); e != nil {
		t.Fatal("undo", e)
	}
	for _, r := range f.snapshot(t).Clips {
		if domain.String(r, "id") == ids[1] && !reflect.DeepEqual(r, other) {
			t.Fatal("undo changed U2")
		}
		if domain.String(r, "id") == ids[0] && domain.String(r, "takeId") != old {
			t.Fatal("undo did not restore U1")
		}
	}
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	a := receipt.(domain.FilmStepAcceptedReceiptV1)
	if a.UndoneBy == nil || *a.UndoneBy != undo.CommandID {
		t.Fatal("missing durable undo marker")
	}
	filmWire(t, "replace-preview", p)
	filmWire(t, "replace-original-after-undo", a)
}
func TestFilmPGReadingConfirmIsOneSentenceDeterministicAndPreservesOthers(t *testing.T) {
	f := filmPG(t)
	audio, docID, dict := domain.ID(), domain.ID(), domain.ID()
	target := domain.FilmEntityRefV1{EntityID: audio}
	run := func(kind string, input any) {
		t.Helper()
		c, _ := f.step(t, kind, target, input)
		if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
			t.Fatal(kind, e)
		}
	}
	run("auxiliary-create", domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "本片旁白", Content: "明确本片声音"})
	target.Revision = 1
	run("speech-initialize", domain.FilmSpeechInitializeInputV1{DocumentID: docID})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.ID(), Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	run("speech-voice-create", domain.FilmSpeechVoiceCreateInputV1{DocumentID: docID, Voice: voice})
	lines := []domain.FilmSpeechSegmentEditV1{{ID: domain.ID(), Text: "欢迎来到 ORAFO。", VoiceVersionID: voice.ID}, {ID: domain.ID(), Text: "另一句必须保持。", VoiceVersionID: voice.ID}}
	run("speech-save", domain.FilmSpeechSaveInputV1{DocumentID: docID, Segments: lines})
	entry := domain.PronunciationEntryVersion{TermID: domain.ID(), Match: "ORAFO", Replacement: "欧拉佛", Adapter: domain.PronunciationPlainText}
	if _, e := f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "pronunciation.entry.save", domain.Row{"dictionaryId": dict, "entry": entry}, []string{audio}, map[string]int64{dict: 0})); e != nil {
		t.Fatal(e)
	}
	row, e := one(f.ctx, f.store.Pool, "speech_documents", docID, f.project.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	doc, e := decodeSpeech(row)
	if e != nil {
		t.Fatal(e)
	}
	_, rules, e := PronunciationRules(f.ctx, f.store.Pool, f.actor.WorkspaceID, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	preview, e := domain.PreviewSpeechReading(doc.Segments[0], doc.Voices[0], rules, 600)
	if e != nil {
		t.Fatal(e)
	}
	c, p := f.step(t, "speech-reading-confirm", target, domain.FilmSpeechReadingConfirmInputV1{DictionaryID: dict, DocumentID: docID, SegmentID: lines[0].ID, PreviewDigest: preview.PreviewDigest})
	if _, e = f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal("confirm", e)
	}
	row, e = one(f.ctx, f.store.Pool, "speech_documents", docID, f.project.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	after, e := decodeSpeech(row)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(after.Segments[1], doc.Segments[1]) || after.Segments[0].Reading == nil || after.Segments[0].Reading.Preview.SentText != "欢迎来到 欧拉佛。" || after.Segments[0].SelectedTakeID != "" {
		t.Fatal("confirmation exceeded one sentence or adopted audio")
	}
	if after.Segments[0].Reading.ID != domain.FilmDerivedID(c.CommandID, "speech-reading-confirm", "reading/"+lines[0].ID) {
		t.Fatal("reading identity unstable")
	}
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil {
		var raw []byte
		f.store.Pool.QueryRow(f.ctx, `SELECT result FROM commands WHERE id=$1`, c.CommandID).Scan(&raw)
		var result domain.Result
		json.Unmarshal(raw, &result)
		filmWire(t, "reading-failure-actual", normalizedFilmChanges(result.Changes))
		filmWire(t, "reading-failure-plan", p.Plan.Changes)
		t.Fatal(e)
	}
	filmWire(t, "speech-reading-preview", p)
	filmWire(t, "speech-reading-accepted", receipt)
}
func TestFilmPGCoveragePinsExplicitTakeAndContextTruth(t *testing.T) {
	f := filmPG(t)
	take := f.take(t)
	selectC, _ := f.step(t, "take-select", *f.source.Shot, domain.FilmTakeSelectInputV1{TakeID: take})
	if _, e := f.store.Execute(f.ctx, f.actor, selectC); e != nil {
		t.Fatal(e)
	}
	f.source.Shot.Revision = 2
	snap := f.snapshot(t)
	track := ""
	for _, v := range snap.Tracks {
		if domain.String(v, "kind") == "video" {
			track = domain.String(v, "id")
		}
	}
	usage := domain.ID()
	insert, _ := f.step(t, "usage-upsert", *f.source.Shot, domain.FilmUsageUpsertInputV1{UsageID: usage, TimelineID: domain.String(snap.Timeline, "id"), TrackID: track, TakeID: take, DurationTick: 3000, Volume: 1})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, insert); e != nil {
		t.Fatal(e)
	}
	row, e := one(f.ctx, f.store.Pool, "script_documents", f.source.ScriptDocumentID, f.project.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	doc, e := decodeScript(row)
	if e != nil {
		t.Fatal(e)
	}
	confirm, p := f.step(t, "coverage-confirm", *f.source.Shot, domain.FilmCoverageConfirmInputV1{LinkID: doc.Links[0].ID, TakeID: take, Reason: "作者实际核对这个候选覆盖原文"})
	if _, e = f.store.Execute(f.ctx, f.actor, confirm); e != nil {
		t.Fatal("confirm", e)
	}
	context, e := f.store.FilmContext(f.ctx, f.actor, f.project.ID, f.project.BranchID, f.source.ScriptDocumentID)
	if e != nil {
		t.Fatal(e)
	}
	if !context.OrderedShots[0].HumanCoverageConfirmed || !context.Readiness.CanDeliver {
		t.Fatal("explicit current shot proof not recognized", context.Readiness)
	}
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, confirm.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	filmWire(t, "coverage-preview", p)
	filmWire(t, "coverage-accepted", receipt)
	// A requirement-wide confirmation from shot A must not confirm shot B.
	second := domain.ID()
	if _, e = f.store.Execute(f.ctx, f.actor, envelope(f.actor, f.project, "entity.create", domain.Row{"id": second, "type": "shot", "title": "同要求第二镜头"}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	sr, e := one(f.ctx, f.store.Pool, "script_documents", f.source.ScriptDocumentID, f.project.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	current, e := decodeScript(sr)
	if e != nil {
		t.Fatal(e)
	}
	clone := current.Links[0]
	clone.ID = domain.ID()
	clone.Revision = 1
	clone.TargetEntityID = second
	clone.TargetTitle = "同要求第二镜头"
	clone.TakeID = ""
	current.Links = append(current.Links, clone)
	if _, e = f.store.Pool.Exec(f.ctx, `UPDATE script_documents SET document=$2,revision=revision+1 WHERE id=$1`, f.source.ScriptDocumentID, current); e != nil {
		t.Fatal(e)
	}
	context, e = f.store.FilmContext(f.ctx, f.actor, f.project.ID, f.project.BranchID, f.source.ScriptDocumentID)
	if e != nil {
		t.Fatal(e)
	}
	seen := false
	for _, shot := range context.OrderedShots {
		if shot.Entity.EntityID == second {
			seen = true
			if shot.HumanCoverageConfirmed {
				t.Fatal("A confirmation leaked to B")
			}
		}
	}
	if !seen {
		t.Fatal("second real link missing")
	}
	// Rate-only uses the real V2 contract. No fabricated visual control promotes it.
	if _, e = f.store.Pool.Exec(f.ctx, `UPDATE clips SET playback_rate='{"numerator":2,"denominator":1}' WHERE id=$1`, usage); e != nil {
		t.Fatal(e)
	}
	context, e = f.store.FilmContext(f.ctx, f.actor, f.project.ID, f.project.BranchID, f.source.ScriptDocumentID)
	if e != nil || context.RenderHint.RenderVersion != 2 {
		t.Fatal("rate-only version", e, context.RenderHint)
	}
	// Durable export projection uses the exact Snapshot.Project.BranchID path.
	snapshot := f.snapshot(t)
	export := domain.ID()
	b, _ := json.Marshal(snapshot)
	if _, e = f.store.Pool.Exec(f.ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state) VALUES($1,$2,$3,$4,$5,$6,'{}','queued')`, export, f.actor.WorkspaceID, f.project.ID, f.actor.UserID, strings.Repeat("e", 64), b); e != nil {
		t.Fatal(e)
	}
	// Cancellation does not erase a provider attempt whose outcome is still unknown.
	run := domain.ID()
	data := domain.Row{"scope": domain.Row{"branchId": f.project.BranchID}, "filmSelection": domain.Row{"request": domain.Row{"source": f.source}, "source": domain.Row{"shot": domain.Row{"entityId": f.source.Shot.EntityID}}}}
	if _, e = f.store.Pool.Exec(f.ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'cancelled',$6)`, run, f.actor.WorkspaceID, f.project.ID, f.actor.UserID, domain.ID(), data); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(f.ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,'unknown_outcome','{}','{}')`, domain.ID(), run); e != nil {
		t.Fatal(e)
	}
	context, e = f.store.FilmContext(f.ctx, f.actor, f.project.ID, f.project.BranchID, f.source.ScriptDocumentID)
	if e != nil {
		t.Fatal(e)
	}
	if len(context.Deliveries) != 1 || context.Deliveries[0].ExportID != export || len(context.Runs) != 1 || !context.Runs[0].HasUnknownOutcome || context.Readiness.CanDeliver {
		t.Fatal("delivery/unknown projection failed", context)
	}
}
func TestFilmFullAudioUsageRequiresExactWholeSource(t *testing.T) {
	asset := domain.Row{"mime_type": "audio/wav", "duration_ms": 4460}
	clip := domain.Row{"kind": "media", "source_in_tick": 0, "duration_tick": 4460, "timebase": 1000, "source_timebase": 1000, "playback_rate": domain.Row{"numerator": 1, "denominator": 1}}
	if !filmFullAudioUsage(clip, asset) {
		t.Fatal("whole exact source rejected")
	}
	clip["duration_tick"] = 50
	if filmFullAudioUsage(clip, asset) {
		t.Fatal("50ms cannot cover whole utterance")
	}
	clip["duration_tick"] = 2230
	clip["playback_rate"] = domain.Row{"numerator": 2, "denominator": 1}
	if !filmFullAudioUsage(clip, asset) {
		t.Fatal("explicit rate exact source rejected")
	}
	clip["source_in_tick"] = 1
	if filmFullAudioUsage(clip, asset) {
		t.Fatal("trimmed start accepted")
	}
}
func TestFilmPGTranscriptCaptionFullCompanionGroup(t *testing.T) {
	f := filmPG(t)
	audio, asset, take, usage := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	target := domain.FilmEntityRefV1{EntityID: audio}
	create, _ := f.step(t, "auxiliary-create", target, domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "本片声音", Content: "明确实际声音"})
	if _, e := f.store.Execute(f.ctx, f.actor, create); e != nil {
		t.Fatal(e)
	}
	target.Revision = 1
	importC := envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "explicit-caption-domain-fixture.wav", "mime_type": "audio/wav", "size": 1, "sha256": strings.Repeat("f", 64), "storage_key": "domain-test-only/" + asset, "duration_ms": 8000}, "take": domain.Row{"id": take, "entity_id": audio, "asset_id": asset, "label": "fixture metadata; no ASR/provider claim"}}, []string{audio}, nil)
	if _, e := f.store.Execute(f.ctx, f.actor, importC); e != nil {
		t.Fatal(e)
	}
	snap := f.snapshot(t)
	track := ""
	for _, v := range snap.Tracks {
		if domain.String(v, "kind") == "audio" {
			track = domain.String(v, "id")
		}
	}
	insert, _ := f.step(t, "usage-upsert", target, domain.FilmUsageUpsertInputV1{UsageID: usage, TimelineID: domain.String(snap.Timeline, "id"), TrackID: track, TakeID: take, DurationTick: 8000, Volume: 1})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, insert); e != nil {
		t.Fatal(e)
	}
	// Only ASR text/timing is a fixture. Start is the existing durable primitive,
	// then all correction/adoption operations below are real film transactions.
	start := envelope(f.actor, f.project, "transcript.start", domain.Row{"entityId": audio, "takeId": take, "startTick": 0, "endTick": 8000, "language": "zh", "granularity": "sentence"}, []string{audio}, map[string]int64{audio: 1, take: 1})
	if _, e := f.store.Execute(f.ctx, f.actor, start); e != nil {
		t.Fatal(e)
	}
	var source []byte
	if e := f.store.Pool.QueryRow(f.ctx, `SELECT source FROM transcription_jobs WHERE id=$1`, start.CommandID).Scan(&source); e != nil {
		t.Fatal(e)
	}
	segment := domain.ID()
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s1", Label: "旁白"}}, Segments: []domain.TranscriptSegment{{ID: segment, StartTick: 0, EndTick: 4000, Text: "提供方原识别", SpeakerID: "s1", Alignment: "provider"}}}
	if _, e := f.store.Pool.Exec(f.ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document) VALUES($1,$2,$3,$4,$5,$6)`, start.CommandID, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, source, doc); e != nil {
		t.Fatal(e)
	}
	f.source.Usage = &domain.FilmUsageRefV1{ID: usage, Revision: 1, TakeID: take}
	apply, p := f.step(t, "transcript-apply-captions", target, domain.FilmTranscriptApplyCaptionsInputV1{TranscriptID: start.CommandID, UsageID: usage, SegmentIDs: []string{segment}, ReplaceCaptionIDs: []string{}, AllowClipped: false})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, apply); e != nil {
		t.Fatal("caption apply", e)
	}
	caption := domain.FilmDerivedID(apply.CommandID, "transcript-apply-captions", "caption/"+segment)
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, apply.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	filmWire(t, "caption-preview", p)
	filmWire(t, "caption-accepted", receipt)
	text := "人工校正后的原话"
	correct, cp := f.step(t, "transcript-correct", target, domain.FilmTranscriptCorrectInputV1{TranscriptID: start.CommandID, Patches: []domain.TranscriptSegmentPatch{{ID: segment, Text: &text, ConfirmTiming: true}}, Reason: "实际回听"})
	hasCaption := false
	for _, change := range cp.Plan.Changes {
		if change.ResourceType == "caption" && change.ResourceID == caption {
			hasCaption = true
		}
	}
	if !hasCaption {
		t.Fatal("missing caption invalidation companion")
	}
	if _, e := f.store.Execute(f.ctx, f.actor, correct); e != nil {
		t.Fatal("correct", e)
	}
	context, e := f.store.FilmContext(f.ctx, f.actor, f.project.ID, f.project.BranchID, f.source.ScriptDocumentID)
	if e != nil {
		t.Fatal(e)
	}
	seen := false
	for _, v := range context.Readiness.Items {
		if v.Code == "caption_review_required" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("nested caption review flag lost")
	}
	edit, _ := f.step(t, "caption-upsert", target, domain.FilmCaptionUpsertInputV1{CaptionID: caption, StartTick: 0, EndTick: 4000, Text: text})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, edit); e != nil {
		t.Fatal("caption text", e)
	}
	receipt, e = f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, correct.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	filmWire(t, "transcript-correction-accepted", receipt)
}
func TestFilmPGGenerationDoesNotSilentlyDropProposedReference(t *testing.T) {
	f := filmPG(t)
	id := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: f.source.Shot.EntityID, TargetEntityID: f.source.Shot.EntityID, Name: "尚待作者确认", Role: "identity", VersionPolicy: "fixed", SourceRevision: 1, Polarity: "include", Origin: "suggestion", Status: "proposed", Range: domain.ReferenceRange{Kind: "whole"}}
	if _, e := f.store.Pool.Exec(f.ctx, `INSERT INTO reference_bindings(id,workspace_id,project_id,branch_id,source_entity_id,target_entity_id,spec,source_snapshot) VALUES($1,$2,$3,$4,$5,$5,$6,'{}')`, id, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, f.source.Shot.EntityID, spec); e != nil {
		t.Fatal(e)
	}
	tx, e := f.store.Pool.Begin(f.ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(f.ctx)
	source, e := ResolveFilmSourceTx(f.ctx, tx, f.actor, f.project.ID, f.project.BranchID, f.source, domain.FilmSourceDependenciesV1{})
	if e != nil {
		t.Fatal(e)
	}
	if e = ValidateFilmGenerationDependenciesTx(f.ctx, tx, f.project.ID, f.project.BranchID, source); errorCode(e) != "film_step_invalid" {
		t.Fatal("proposed reference silently omitted", e)
	}
}

func TestFilmPGExplicitReferenceRejectionRetainsIdentityAndEnablesFirstFrame(t *testing.T) {
	f := filmPG(t)
	asset, take := domain.ID(), domain.ID()
	c := envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "explicit-metadata-frame.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("b", 64), "storage_key": "domain-test-only/" + asset, "width": 256, "height": 256}, "take": domain.Row{"id": take, "entity_id": f.source.Shot.EntityID, "asset_id": asset, "label": "metadata fixture; no provider claim"}}, []string{f.source.Shot.EntityID}, nil)
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	identity, firstFrame := domain.ID(), domain.ID()
	for _, v := range []struct{ id, role string }{{identity, "identity"}, {firstFrame, "firstFrame"}} {
		spec := domain.ReferenceSpec{SourceEntityID: f.source.Shot.EntityID, TargetEntityID: f.source.Shot.EntityID, Name: v.role, Role: v.role, VersionPolicy: "fixed", SourceRevision: 1, TakeID: take, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}
		bind, _ := f.step(t, "reference-bind", *f.source.Shot, domain.FilmReferenceBindInputV1{ID: v.id, Spec: spec})
		if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, bind); e != nil {
			t.Fatal(e)
		}
	}
	resolve := func() error {
		tx, e := f.store.Pool.Begin(f.ctx)
		if e != nil {
			return e
		}
		defer tx.Rollback(f.ctx)
		_, e = ResolveFilmSourceTx(f.ctx, tx, f.actor, f.project.ID, f.project.BranchID, f.source, domain.FilmSourceDependenciesV1{ImageBinding: &domain.FilmRevisionRefV1{ID: firstFrame, Revision: 1}})
		return e
	}
	if e := resolve(); errorCode(e) != "film_step_invalid" {
		t.Fatal("two active references must fail explicitly", e)
	}
	stop, p := f.step(t, "reference-confirm", *f.source.Shot, domain.FilmReferenceConfirmInputV1{ID: identity, Decision: "rejected"})
	found := false
	for _, ch := range p.Plan.Changes {
		if ch.ResourceType == "referenceBinding" && ch.ResourceID == identity {
			found = domain.String(asRow(ch.Before["spec"]), "status") == "confirmed" && domain.String(asRow(ch.After["spec"]), "status") == "rejected"
		}
		if ch.ResourceType == "referenceBinding" && ch.ResourceID == firstFrame {
			t.Fatal("unselected reference mutated")
		}
	}
	if !found {
		t.Fatal("preview omits exact retained original reference and status change")
	}
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, stop); e != nil {
		t.Fatal(e)
	}
	if e := resolve(); e != nil {
		t.Fatal("single explicitly selected firstFrame must resolve", e)
	}
	row, e := one(f.ctx, f.store.Pool, "reference_bindings", identity, f.project.ID, false)
	if e != nil || domain.String(asRow(row["spec"]), "status") != "rejected" || domain.String(asRow(row["spec"]), "takeId") != take {
		t.Fatal("original identity reference lost", e)
	}
	receipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, stop.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	filmWire(t, "reference-reject-preview", p)
	filmWire(t, "reference-reject-accepted", receipt)
}
