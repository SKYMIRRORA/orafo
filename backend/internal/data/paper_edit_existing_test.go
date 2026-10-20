package data

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func paperExistingPGFixture(t *testing.T) (timelineFixture, domain.PaperExistingRequest) {
	t.Helper()
	f, tr, doc, _ := paperFixture(t)
	snap := f.snapshot(t)
	c := envelope(f.actor, f.project, "transcript.applyCaptions", domain.Row{"id": tr, "usageId": f.a, "segmentIds": []string{doc.Segments[0].ID, doc.Segments[1].ID}, "replaceCaptionIds": []string{}, "allowClipped": false}, []string{f.entity}, map[string]int64{f.project.ID: snap.Project.Revision, f.project.TimelineID: int64(domain.Number(snap.Timeline, "revision")), f.a: 1, tr: 1})
	c.Scope.UsageIDs = []string{f.a}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, c); e != nil {
		t.Fatal(e)
	}
	return f, domain.PaperExistingRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, TargetUsageID: f.a, TranscriptID: tr, TranscriptRevision: 1, SegmentID: doc.Segments[1].ID, Mode: "ripple", TrackIDs: []string{f.track}, Companions: []domain.PaperExistingCompanion{}}
}
func paperExistingPGCommand(t *testing.T, f timelineFixture, r domain.PaperExistingRequest) (domain.Command, domain.PaperExistingPreview) {
	t.Helper()
	p, e := f.store.PreviewPaperExisting(context.Background(), f.actor, f.project.ID, r)
	if e != nil {
		t.Fatal(e)
	}
	c := envelope(f.actor, f.project, domain.PaperExistingApply, domain.Row{"plan": p.Plan}, nil, p.ExpectedRevisions)
	c.CommandID = r.CommandID
	c.Scope = p.CommandScope
	return c, p
}
func TestPaperExistingPGAtomicReplayCandidateAndUndo(t *testing.T) {
	f, r := paperExistingPGFixture(t)
	ctx := context.Background()
	before := f.snapshot(t)
	c, p := paperExistingPGCommand(t, f, r)
	candidate, e := f.store.PaperExistingCandidate(ctx, f.actor, f.project.ID, p.Plan)
	if e != nil {
		t.Fatal(e)
	}
	afterPreview := f.snapshot(t)
	if !reflect.DeepEqual(before, afterPreview) {
		t.Fatal("candidate mutated business")
	}
	if len(candidate.Clips) != 3 || len(candidate.Captions) != 1 {
		t.Fatal("candidate omitted clip/caption effects")
	}
	if _, e = f.store.Execute(ctx, f.actor, c); errorCode(e) != "lease_required" {
		t.Fatalf("unguarded apply %v", e)
	}
	result, e := executeWithEditLeases(t, f.store, ctx, f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	after := f.snapshot(t)
	if len(after.Clips) != 3 || len(after.Captions) != 1 {
		t.Fatal("not atomic media/caption group")
	}
	if e = ValidateCaptionSources(after); e != nil {
		t.Fatal(e)
	}
	if v, e := f.store.Execute(ctx, f.actor, c); e != nil || !v.Replayed || v.CommandID != result.CommandID {
		t.Fatalf("replay %v", e)
	}
	receipt, e := f.store.PaperExistingCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil || receipt.State != "accepted" || !sameTextRevisionJSON(receipt.Request.Payload, c.Payload) || receipt.Request.CommandID != c.CommandID {
		t.Fatalf("receipt %v", e)
	}
	if _, e = f.store.Execute(ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": c.CommandID}, []string{f.entity}, nil)); errorCode(e) != "paper_existing_undo_required" {
		t.Fatalf("generic bypass %v", e)
	}
	// Title is unrelated to the edited usage fields and must survive group undo.
	if _, e = f.store.Execute(ctx, f.actor, envelope(f.actor, f.project, "entity.update", domain.Row{"id": f.entity, "title": "New title survives"}, []string{f.entity}, map[string]int64{f.entity: 1})); e != nil {
		t.Fatal(e)
	}
	u, e := f.store.PreviewPaperExistingUndo(ctx, f.actor, f.project.ID, domain.PaperExistingUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: c.CommandID})
	if e != nil {
		t.Fatal(e)
	}
	undo := envelope(f.actor, f.project, domain.PaperExistingUndo, domain.Row{"plan": u.Plan}, nil, u.ExpectedRevisions)
	undo.CommandID = u.Plan.Request.CommandID
	undo.Scope = u.CommandScope
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, undo); e != nil {
		t.Fatal(e)
	}
	final := f.snapshot(t)
	if len(final.Clips) != len(before.Clips) || len(final.Captions) != len(before.Captions) {
		t.Fatal("undo did not restore group")
	}
	if !reflect.DeepEqual(before.Transcripts, final.Transcripts) || !reflect.DeepEqual(before.Takes, final.Takes) || !reflect.DeepEqual(before.Assets, final.Assets) {
		t.Fatal("undo modified source")
	}
	if e = ValidateCaptionSources(final); e != nil {
		t.Fatal(e)
	}
	receipt, e = f.store.PaperExistingCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil || receipt.UndoneBy == nil || *receipt.UndoneBy != undo.CommandID {
		t.Fatal("original receipt lacks undo proof")
	}
}
func TestPaperExistingPGStalePlanDurableAndLateOriginal(t *testing.T) {
	f, r := paperExistingPGFixture(t)
	ctx := context.Background()
	c, _ := paperExistingPGCommand(t, f, r)
	if _, e := f.store.Execute(ctx, f.actor, envelope(f.actor, f.project, "entity.update", domain.Row{"id": f.entity, "title": "later"}, []string{f.entity}, map[string]int64{f.entity: 1})); e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	for i := 0; i < 2; i++ {
		if _, e := f.store.Execute(ctx, f.actor, c); errorCode(e) != "paper_existing_rejected" {
			t.Fatalf("durable rejection %v", e)
		}
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("rejected request changed business")
	}
	if _, e := f.store.PaperExistingCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID); errorCode(e) != "paper_existing_rejected" {
		t.Fatal(e)
	}
	var n int
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, c.CommandID).Scan(&n); e != nil || n != 1 {
		t.Fatal("missing singleton admission", e)
	}
	c.CorrelationID = domain.ID()
	if _, e := f.store.Execute(ctx, f.actor, c); errorCode(e) != "idempotency_conflict" {
		t.Fatal(e)
	}
}
func TestPaperExistingPGUndoABAAndScope(t *testing.T) {
	f, r := paperExistingPGFixture(t)
	ctx := context.Background()
	c, _ := paperExistingPGCommand(t, f, r)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	for _, v := range []int{200, 0} {
		snap := f.snapshot(t)
		clip := findTimelineClip(t, snap, f.a)
		cmd := envelope(f.actor, f.project, "clip.upsert", f.clip(f.a, v, int(domain.Number(clip, "sourceInTick")), int(domain.Number(clip, "durationTick"))), []string{f.entity}, map[string]int64{f.a: int64(domain.Number(clip, "revision"))})
		if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd); e != nil {
			t.Fatal(e)
		}
	}
	before := f.snapshot(t)
	_, e := f.store.PreviewPaperExistingUndo(ctx, f.actor, f.project.ID, domain.PaperExistingUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: c.CommandID})
	if errorCode(e) != "undo_conflict" {
		t.Fatalf("ABA allowed %v", e)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("undo-preview wrote")
	}
	foreign := f.actor
	foreign.UserID = domain.ID()
	if _, e = f.store.PaperExistingCommandReceipt(ctx, foreign, f.project.ID, f.project.BranchID, c.CommandID); e == nil {
		t.Fatal("cross actor receipt")
	}
	if _, e = f.store.PaperExistingCommandReceipt(ctx, f.actor, f.project.ID, domain.ID(), c.CommandID); e == nil {
		t.Fatal("cross branch receipt")
	}
}
func TestPaperExistingPGSameIDConcurrentAccepted(t *testing.T) {
	f, r := paperExistingPGFixture(t)
	ctx := context.Background()
	c, _ := paperExistingPGCommand(t, f, r)
	// Acquire the existing timeline proof once; both requests share original semantics.
	inspection, e := f.store.RequiredEditLeases(ctx, f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	seed := f.actor.UserID + ":" + f.project.ID + ":" + f.project.BranchID
	client := &collabClient{p: f.actor, project: f.project, id: uuid.NewSHA1(uuid.NameSpaceOID, []byte(seed)).String(), secret: Hash("test-client:" + seed), token: Hash("test-lease:" + seed)}
	if e = f.store.Pool.QueryRow(ctx, `SELECT sequence FROM collaboration_clients WHERE id=$1`, client.id).Scan(&client.sequence); e != nil {
		t.Fatal(e)
	}
	client.beat(t, f.store, domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}})
	for _, needed := range inspection.Required {
		c.EditLeases = append(c.EditLeases, client.acquire(t, f.store, needed.ResourceKind, needed.ResourceID))
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := f.store.Execute(ctx, f.actor, c); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var n int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, c.CommandID).Scan(&n)
	if n != 1 {
		t.Fatal("duplicate command")
	}
}

func TestPaperExistingPGUndoPreservesVolumeAndBlocksNewReference(t *testing.T) {
	for _, mode := range []string{"unrelated-volume", "new-caption", "new-reference-without-history", "caption-locked", "new-overlap"} {
		t.Run(mode, func(t *testing.T) {
			f, r := paperExistingPGFixture(t)
			ctx := context.Background()
			c, _ := paperExistingPGCommand(t, f, r)
			if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); e != nil {
				t.Fatal(e)
			}
			snap := f.snapshot(t)
			switch mode {
			case "unrelated-volume":
				row := findTimelineClip(t, snap, f.a)
				body := f.clip(f.a, int(domain.Number(row, "startTick")), int(domain.Number(row, "sourceInTick")), int(domain.Number(row, "durationTick")))
				body["volume"] = 0.5
				if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", body, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(row, "revision"))})); e != nil {
					t.Fatal(e)
				}
			case "new-caption":
				replace := []string{}
				revs := map[string]int64{f.project.ID: snap.Project.Revision, f.project.TimelineID: int64(domain.Number(snap.Timeline, "revision")), f.a: int64(domain.Number(findTimelineClip(t, snap, f.a), "revision")), r.TranscriptID: 1}
				for _, caption := range snap.Captions {
					replace = append(replace, domain.String(caption, "id"))
					revs[domain.String(caption, "id")] = int64(domain.Number(caption, "revision"))
				}
				cmd := envelope(f.actor, f.project, "transcript.applyCaptions", domain.Row{"id": r.TranscriptID, "usageId": f.a, "segmentIds": []string{domain.String(domain.DecodeRow(domain.DecodeRow(snap.Transcripts[0]["document"])["segments"].([]any)[0]), "id")}, "replaceCaptionIds": replace, "allowClipped": false}, []string{f.entity}, revs)
				cmd.Scope.UsageIDs = []string{f.a}
				if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd); e != nil {
					t.Fatal(e)
				}
			case "new-reference-without-history":
				// Independent stored-reference fixture exercises the reference
				// guard itself, without relying on the command-history fence.
				if _, e := f.store.Pool.Exec(ctx, `INSERT INTO captions SELECT (jsonb_populate_record(null::captions,to_jsonb(c)||jsonb_build_object('id',$1::text))).* FROM captions c WHERE id=$2`, domain.ID(), domain.String(snap.Captions[0], "id")); e != nil {
					t.Fatal(e)
				}
			case "caption-locked":
				for _, track := range snap.Tracks {
					if domain.String(track, "kind") == "caption" {
						if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": track["id"], "locked": true}, nil, map[string]int64{domain.String(track, "id"): int64(domain.Number(track, "revision"))})); e != nil {
							t.Fatal(e)
						}
					}
				}
			case "new-overlap":
				if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "caption.upsert", domain.Row{"id": domain.ID(), "startTick": 1600, "endTick": 2000, "text": "new manual caption"}, nil, nil)); e != nil {
					t.Fatal(e)
				}
			}
			before := f.snapshot(t)
			u, e := f.store.PreviewPaperExistingUndo(ctx, f.actor, f.project.ID, domain.PaperExistingUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: c.CommandID})
			if mode != "unrelated-volume" {
				want := "undo_conflict"
				if mode == "caption-locked" {
					want = "track_locked"
				}
				if errorCode(e) != want {
					t.Fatalf("%s allowed: %v", mode, e)
				}
				if !reflect.DeepEqual(before, f.snapshot(t)) {
					t.Fatal("failed preview changed business")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			undo := envelope(f.actor, f.project, domain.PaperExistingUndo, domain.Row{"plan": u.Plan}, nil, u.ExpectedRevisions)
			undo.CommandID = u.Plan.Request.CommandID
			undo.Scope = u.CommandScope
			if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, undo); e != nil {
				t.Fatal(e)
			}
			row := findTimelineClip(t, f.snapshot(t), f.a)
			if domain.Number(row, "volume") != 0.5 || domain.Number(row, "durationTick") != 4000 {
				t.Fatal("unrelated field lost")
			}
		})
	}
}
func TestPaperExistingUndoHistoryFieldFencePure(t *testing.T) {
	old := domain.Change{ResourceType: "clip", ResourceID: "c", Before: domain.Row{"start_tick": 0}, After: domain.Row{"start_tick": 4}, Fields: []string{"start_tick"}}
	for _, field := range []string{"start_tick", "take_id"} {
		later := domain.Change{ResourceType: "clip", ResourceID: "c", Before: domain.Row{field: 4}, After: domain.Row{field: 6}}
		if !paperExistingUndoTouched(old, later) {
			t.Fatal("later same-field change missed")
		}
	}
	later := domain.Change{ResourceType: "clip", ResourceID: "c", Before: domain.Row{"volume": 1}, After: domain.Row{"volume": 2}}
	if paperExistingUndoTouched(old, later) {
		t.Fatal("unrelated volume blocks undo")
	}
	_, _ = json.Marshal(old)
}
