package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func paperFixture(t *testing.T) (timelineFixture, string, domain.TranscriptDocument, domain.PaperEditSpec) {
	t.Helper()
	f := newTimelineFixture(t)
	ctx := context.Background()
	cmd := envelope(f.actor, f.project, "transcript.start", domain.Row{"entityId": f.entity, "takeId": f.take, "startTick": 0, "endTick": 12000, "language": "zh", "granularity": "sentence"}, []string{f.entity}, map[string]int64{f.entity: 1, f.take: 1})
	if _, e := f.store.Execute(ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	var source []byte
	if e := f.store.Pool.QueryRow(ctx, `SELECT source FROM transcription_jobs WHERE id=$1`, cmd.CommandID).Scan(&source); e != nil {
		t.Fatal(e)
	}
	d := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s1", Label: "受访者", Confirmed: true}}, Segments: []domain.TranscriptSegment{{ID: domain.ID(), StartTick: 1000, EndTick: 2000, Text: "第一句原话", SpeakerID: "s1", Alignment: "human_checked"}, {ID: domain.ID(), StartTick: 2500, EndTick: 3500, Text: "重复句不保留", SpeakerID: "s1", Alignment: "human_checked"}, {ID: domain.ID(), StartTick: 6000, EndTick: 8000, Text: "结尾原话", SpeakerID: "s1", Alignment: "human_checked"}}}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document,original_document) VALUES($1,$2,$3,$4,$5,$6,$6)`, cmd.CommandID, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, source, sqlValue(asRow(d))); e != nil {
		t.Fatal(e)
	}
	spec := domain.PaperEditSpec{SchemaVersion: 1, Name: "独立纸剪", StartTick: 10000, Entries: []domain.PaperEditEntry{{ID: domain.ID(), SegmentID: d.Segments[0].ID, SourceStartTick: 1000, SourceEndTick: 2000}, {ID: domain.ID(), SegmentID: d.Segments[2].ID, SourceStartTick: 6000, SourceEndTick: 8000}}}
	return f, cmd.CommandID, d, spec
}
func savePaper(t *testing.T, f timelineFixture, tr string, spec domain.PaperEditSpec) string {
	t.Helper()
	id := domain.ID()
	if _, e := f.store.Execute(context.Background(), f.actor, envelope(f.actor, f.project, "paperEdit.save", domain.Row{"id": id, "transcriptId": tr, "specification": asRow(spec)}, []string{f.entity}, map[string]int64{tr: 1})); e != nil {
		t.Fatal(e)
	}
	return id
}
func paperApplyCommand(t *testing.T, f timelineFixture, id string) domain.Command {
	t.Helper()
	v, e := f.store.PreviewPaperEdit(context.Background(), f.actor, f.project.ID, f.project.BranchID, id)
	if e != nil {
		t.Fatal(e)
	}
	var plan domain.PaperEditPlan
	if e = strictValue(v["plan"], &plan); e != nil {
		t.Fatal(e)
	}
	ack := []string{}
	for _, d := range plan.Diagnostics {
		if !d.Blocking {
			ack = append(ack, d.ID)
		}
	}
	return envelope(f.actor, f.project, "paperEdit.apply", domain.Row{"id": id, "previewDigest": v["digest"], "acknowledgedDiagnosticIds": ack}, []string{f.entity}, v["expectedRevisions"].(map[string]int64))
}

func TestPaperEditAtomicLeaseReplayIsolationAndUndo(t *testing.T) {
	f, tr, _, spec := paperFixture(t)
	ctx := context.Background()
	id := savePaper(t, f, tr, spec)
	before := f.snapshot(t)
	cmd := paperApplyCommand(t, f, id)
	if _, e := f.store.Execute(ctx, f.actor, cmd); errorCode(e) != "lease_required" {
		t.Fatalf("unguarded timeline change: %v", e)
	}
	result, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd)
	if e != nil {
		t.Fatal(e)
	}
	if len(result.Changes) != 6 {
		t.Fatalf("atomic plan not track+2clips+2captions+proposal: %d", len(result.Changes))
	}
	if v, e := f.store.Execute(ctx, f.actor, cmd); e != nil || !v.Replayed {
		t.Fatalf("lost receipt replay %v", e)
	}
	after := f.snapshot(t)
	if len(after.Clips) != len(before.Clips)+2 || len(after.Captions) != 2 {
		t.Fatal("wrong usage/caption count")
	}
	for _, old := range before.Clips {
		if !reflect.DeepEqual(old, findTimelineClip(t, after, domain.String(old, "id"))) {
			t.Fatal("original usage changed")
		}
	}
	if !reflect.DeepEqual(before.Transcripts, after.Transcripts) || !reflect.DeepEqual(before.Takes, after.Takes) {
		t.Fatal("source/transcript/adoption mutated")
	}
	if e := ValidateCaptionSources(after); e != nil {
		t.Fatalf("new captions invalid: %v", e)
	}
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, paperApplyCommand(t, f, id)); errorCode(e) != "already_applied" {
		t.Fatalf("duplicate apply: %v", e)
	}
	// An unrelated original usage volume is preserved when undoing the new track.
	clip := f.clip(f.a, 0, 1000, 4000)
	clip["volume"] = 0.5
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", clip, []string{f.entity}, map[string]int64{f.a: 1})); e != nil {
		t.Fatal(e)
	}
	undo := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": cmd.CommandID}, nil, nil)
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, undo); e != nil {
		t.Fatal(e)
	}
	restored := f.snapshot(t)
	if len(restored.Clips) != len(before.Clips) || len(restored.Captions) != 0 || domain.Number(findTimelineClip(t, restored, f.a), "volume") != .5 {
		t.Fatal("undo touched unrelated usage or left partial application")
	}
}
func TestPaperEditDiagnosticsCASAndPermission(t *testing.T) {
	f, tr, d, spec := paperFixture(t)
	ctx := context.Background()
	id := savePaper(t, f, tr, spec)
	cmd := paperApplyCommand(t, f, id)
	var p domain.Row
	json.Unmarshal(cmd.Payload, &p)
	p["acknowledgedDiagnosticIds"] = []string{}
	bad := cmd
	bad.CommandID = domain.ID()
	bad.Payload, _ = json.Marshal(p)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, bad); errorCode(e) != "alignment_confirmation_required" {
		t.Fatalf("unheard cut accepted %v", e)
	}
	if _, e := f.store.Execute(ctx, f.actor, envelope(f.actor, f.project, "entity.update", domain.Row{"id": f.entity, "title": "无关标题已改"}, []string{f.entity}, map[string]int64{f.entity: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd); errorCode(e) != "revision_conflict" {
		t.Fatalf("stale proposal accepted %v", e)
	}
	wrong := f.actor
	wrong.WorkspaceID = domain.ID()
	if _, e := f.store.PreviewPaperEdit(ctx, wrong, f.project.ID, f.project.BranchID, id); errorCode(e) != "not_found" {
		t.Fatalf("cross workspace preview %v", e)
	}
	reader := f.actor
	reader.Role = "reviewer"
	if _, e := f.store.Execute(ctx, reader, paperApplyCommand(t, f, id)); errorCode(e) != "forbidden" {
		t.Fatal("read only applied")
	}
	text := "修正但尚未核对时间"
	if _, e := f.store.Execute(ctx, f.actor, envelope(f.actor, f.project, "transcript.correct", domain.Row{"id": tr, "patches": []domain.TranscriptSegmentPatch{{ID: d.Segments[0].ID, Text: &text}}}, []string{f.entity}, map[string]int64{tr: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.PreviewPaperEdit(ctx, f.actor, f.project.ID, f.project.BranchID, id); errorCode(e) != "source_changed" {
		t.Fatal("old transcript revision implicitly rebased")
	}
	body := domain.Row{"id": id, "transcriptId": tr, "specification": asRow(spec)}
	rev := map[string]int64{tr: 2, id: 1}
	if _, e := f.store.Execute(ctx, f.actor, envelope(f.actor, f.project, "paperEdit.save", body, []string{f.entity}, rev)); errorCode(e) != "source_changed" {
		t.Fatal("silent rebase")
	}
	body["rebase"] = true
	if _, e := f.store.Execute(ctx, f.actor, envelope(f.actor, f.project, "paperEdit.save", body, []string{f.entity}, rev)); e != nil {
		t.Fatal(e)
	}
	v, e := f.store.PreviewPaperEdit(ctx, f.actor, f.project.ID, f.project.BranchID, id)
	if e != nil {
		t.Fatal(e)
	}
	if v["plan"].(domain.PaperEditPlan).Ready {
		t.Fatal("uncorrected timing accepted")
	}
}
func TestPaperEditRangesContextReorderAndOverlap(t *testing.T) {
	f, tr, d, spec := paperFixture(t)
	row, e := one(context.Background(), f.store.Pool, "transcripts", tr, f.project.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	_, source, _ := decodeTranscript(row)
	spec.Entries[0], spec.Entries[1] = spec.Entries[1], spec.Entries[0]
	spec.Entries[0].SourceStartTick = 6500
	plan, e := BuildPaperEdit(d, source, spec, nil)
	if e != nil {
		t.Fatal(e)
	}
	if plan.EndTick != 12500 || plan.Clips[0].ContextBefore != "重复句不保留" || plan.Clips[0].Caption.SourceStartTick != 6000 || !plan.Clips[0].Caption.Clipped {
		t.Fatalf("source context mapping %+v", plan)
	}
	spec.StartTick = 0
	plan, e = BuildPaperEdit(d, source, spec, []domain.Row{{"id": f.a, "start_tick": 0, "duration_tick": 1000}})
	if e != nil || plan.Ready {
		t.Fatal("silent original-track overlap")
	}
	spec.Entries[0].SourceEndTick = 13000
	if _, e = BuildPaperEdit(d, source, spec, nil); errorCode(e) != "range_invalid" {
		t.Fatal("out of source accepted")
	}
}

func TestPaperEditPortabilityAndProtectManualContinuation(t *testing.T) {
	f, tr, _, spec := paperFixture(t)
	ctx := context.Background()
	id := savePaper(t, f, tr, spec)
	cmd := paperApplyCommand(t, f, id)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	snap := f.snapshot(t)
	if len(snap.PaperEdits) != 1 {
		t.Fatal("snapshot lost edit recipe")
	}
	branch := domain.ID()
	if _, e := f.store.Execute(ctx, f.actor, envelope(f.actor, f.project, "branch.create", domain.Row{"id": branch, "name": "纸剪独立分支"}, []string{f.entity}, map[string]int64{f.project.BranchID: snap.Project.BranchHeadRevision})); e != nil {
		t.Fatal(e)
	}
	copy, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, branch)
	if e != nil {
		t.Fatal(e)
	}
	if len(copy.PaperEdits) != 1 || copy.PaperEdits[0]["transcriptId"] == tr {
		t.Fatal("branch source identity not remapped")
	}
	if _, e = ValidateArchiveGraph(copy); e != nil {
		t.Fatalf("branch archive %v", e)
	}
	afterPlan := asRow(copy.PaperEdits[0]["appliedPlan"])
	beforePlan := asRow(snap.PaperEdits[0]["appliedPlan"])
	if reflect.DeepEqual(afterPlan["usageIds"], beforePlan["usageIds"]) {
		t.Fatal("branch usage identity not remapped")
	}
	assets := map[string]domain.Row{}
	for _, a := range snap.Assets {
		r := fromAPI(a)
		r["storage_key"] = "metadata-fixture-only"
		assets[domain.String(r, "id")] = r
	}
	imported, e := f.store.ImportProject(ctx, f.actor, domain.ID(), Hash("paper-edit-archive"), "纸剪导入", snap, assets, nil)
	if e != nil {
		t.Fatal(e)
	}
	restored, e := f.store.Snapshot(ctx, f.actor, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(restored.PaperEdits) != 1 || restored.PaperEdits[0]["state"] != "applied" {
		t.Fatal("import lost historical applied plan")
	}
	if _, e = ValidateArchiveGraph(restored); e != nil {
		t.Fatal(e)
	}
	usage := paperID(cmd.CommandID, "clip", spec.Entries[0].ID)
	current := f.snapshot(t)
	newClip := findTimelineClip(t, current, usage)
	move := envelope(f.actor, f.project, "timeline.edit", domain.Row{"operation": "trim", "usageId": usage, "startTick": 10000, "endTick": 10750}, []string{f.entity}, map[string]int64{usage: int64(domain.Number(newClip, "revision"))})
	move.Scope.UsageIDs = []string{usage}
	for _, track := range current.Tracks {
		if track["id"] == newClip["trackId"] {
			move.ExpectedRevisions[domain.String(track, "id")] = int64(domain.Number(track, "revision"))
		}
	}
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, move); e != nil {
		t.Fatal(e)
	}
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": cmd.CommandID}, nil, nil)); errorCode(e) != "undo_conflict" {
		t.Fatalf("manual follow-up overwritten: %v", e)
	}
}
