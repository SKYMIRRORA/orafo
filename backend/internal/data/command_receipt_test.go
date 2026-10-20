package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func completeCommandFixture(t *testing.T) (*Store, Principal, domain.Project, string, []string) {
	t.Helper()
	s, p, project := fixture(t)
	entity := createEntity(t, s, p, project)
	takes := []string{domain.ID(), domain.ID(), domain.ID()}
	for _, take := range takes {
		asset := domain.ID()
		c := envelope(p, project, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "metadata-only.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("a", 64), "storage_key": "synthetic/" + asset, "width": 3, "height": 2}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "synthetic; no provider"}}, []string{entity}, nil)
		if _, e := executeWithEditLeases(t, s, context.Background(), p, c); e != nil {
			t.Fatal(e)
		}
	}
	return s, p, project, entity, takes
}
func completeAdopt(t *testing.T, s *Store, p Principal, project domain.Project, entity, take string) domain.Command {
	t.Helper()
	revs := map[string]int64{}
	for key, table := range map[string]string{entity: "creative_entities", take: "takes"} {
		var rev int64
		if e := s.Pool.QueryRow(context.Background(), `SELECT revision FROM `+table+` WHERE id=$1`, key).Scan(&rev); e != nil {
			t.Fatal(e)
		}
		revs[key] = rev
	}
	return envelope(p, project, "take.select", domain.Row{"id": take}, []string{entity}, revs)
}
func completeWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_PROTECTED_WIRE_DIR")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	raw, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(raw, '\n'), 0644); e != nil {
		t.Fatal(e)
	}
}
func TestCompleteCommandReceiptOriginalChangesUndoAndU1U2(t *testing.T) {
	s, p, proj, entity, takes := completeCommandFixture(t)
	ctx := context.Background()
	initial := completeAdopt(t, s, p, proj, entity, takes[0])
	if _, e := s.Execute(ctx, p, initial); e != nil {
		t.Fatal(e)
	}
	snap, e := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	track := ""
	for _, r := range snap.Tracks {
		if domain.String(r, "kind") == "video" {
			track = domain.String(r, "id")
			break
		}
	}
	if track == "" {
		t.Fatal("no timeline track")
	}
	for i := 0; i < 2; i++ {
		c := envelope(p, proj, "clip.upsert", domain.Row{"id": domain.ID(), "timelineId": proj.TimelineID, "entityId": entity, "takeId": takes[0], "kind": "media", "trackId": track, "startTick": i * 4000, "sourceInTick": 0, "durationTick": 3000, "timebase": 1000, "volume": 1}, []string{entity}, nil)
		if _, e = executeWithEditLeases(t, s, ctx, p, c); e != nil {
			t.Fatal("usage", e)
		}
	}
	before, e := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	adopt := completeAdopt(t, s, p, proj, entity, takes[1])
	adopt.CorrelationID = "original <escaped> 😀"
	result, e := s.Execute(ctx, p, adopt)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, adopt.CommandID)
	if e != nil || receipt.State != "accepted" || len(receipt.Result.Changes) != 3 || !reflect.DeepEqual(result, *receipt.Result) || Hash(receipt.CanonicalRequest) != receipt.RequestHash {
		t.Fatal(receipt, e)
	}
	after, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if !reflect.DeepEqual(before.Clips, after.Clips) {
		t.Fatal("adoption retargeted U1/U2")
	}
	completeWire(t, "adoption-command", adopt)
	completeWire(t, "adoption-post-result", result)
	completeWire(t, "adoption-get-accepted", receipt)
	for i := 0; i < 51; i++ {
		createEntity(t, s, p, proj)
	}
	old, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, adopt.CommandID)
	if e != nil || old.CanonicalRequest != receipt.CanonicalRequest {
		t.Fatal("history limit lost original", e)
	}
	undo := envelope(p, proj, "command.undo", domain.Row{"commandId": adopt.CommandID}, []string{entity}, nil)
	undoResult, e := s.Execute(ctx, p, undo)
	if e != nil {
		t.Fatal("undo", e)
	}
	ur, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, undo.CommandID)
	if e != nil || ur.State != "accepted" || !reflect.DeepEqual(*ur.Result, undoResult) {
		t.Fatal("undo receipt", e)
	}
	original, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, adopt.CommandID)
	if e != nil || original.UndoneBy == nil || *original.UndoneBy != undo.CommandID {
		t.Fatal("undo original link", e)
	}
	after, _ = s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if !reflect.DeepEqual(before.Clips, after.Clips) {
		t.Fatal("undo retargeted U1/U2")
	}
	completeWire(t, "undo-command", undo)
	completeWire(t, "undo-post-result", undoResult)
	completeWire(t, "undo-get-accepted", ur)
	completeWire(t, "adoption-get-after-undo", original)
	stale := completeAdopt(t, s, p, proj, entity, takes[2])
	stale.ExpectedRevisions[entity] = 1
	if _, e = s.Execute(ctx, p, stale); errorCode(e) != "command_rejected" {
		t.Fatal("missing durable refusal", e)
	}
	rejected, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, stale.CommandID)
	if e != nil || rejected.State != "rejected" || rejected.Code != "revision_conflict" {
		t.Fatal(rejected, e)
	}
	completeWire(t, "command-get-rejected", rejected)
	nf, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, domain.ID())
	if e != nil || nf.State != "not_found" {
		t.Fatal(nf, e)
	}
	completeWire(t, "command-get-not-found", nf)
	if _, e = s.Pool.Exec(ctx, `UPDATE commands SET command_request_json=NULL WHERE id=$1`, initial.CommandID); e != nil {
		t.Fatal(e)
	}
	legacy, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, initial.CommandID)
	if e != nil || legacy.State != "legacy_unverifiable" || legacy.Result != nil {
		t.Fatal(legacy, e)
	}
	completeWire(t, "command-get-legacy", legacy)
}
func TestCompleteCommandReceiptConcurrentRejectionTamperAndNoPreflightWrite(t *testing.T) {
	s, p, proj, entity, takes := completeCommandFixture(t)
	ctx := context.Background()
	c := completeAdopt(t, s, p, proj, entity, takes[0])
	var wg sync.WaitGroup
	failures := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := s.Execute(ctx, p, c); failures <- e }()
	}
	wg.Wait()
	close(failures)
	for e := range failures {
		if e != nil {
			t.Fatal(e)
		}
	}
	var count int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, c.CommandID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	bad := completeAdopt(t, s, p, proj, entity, takes[1])
	bad.ExpectedRevisions[entity] = 0
	if _, e := s.RequiredEditLeases(ctx, p, bad); e == nil {
		t.Fatal("expected stale preflight")
	}
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, bad.CommandID).Scan(&count); e != nil || count != 0 {
		t.Fatal("preflight wrote rejection", count, e)
	}
	newer := completeAdopt(t, s, p, proj, entity, takes[1])
	if _, e := s.Execute(ctx, p, newer); e != nil {
		t.Fatal(e)
	}
	undo := envelope(p, proj, "command.undo", domain.Row{"commandId": c.CommandID}, []string{entity}, nil)
	before, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if _, e := s.Execute(ctx, p, undo); errorCode(e) != "command_rejected" {
		t.Fatal(e)
	}
	after, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("rejected undo changed snapshot")
	}
	receipt, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, undo.CommandID)
	if e != nil || receipt.Code != "undo_conflict" {
		t.Fatal(receipt, e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE commands SET result=jsonb_set(result,'{changes}','[]'::jsonb) WHERE id=$1`, newer.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, newer.CommandID); errorCode(e) != "command_receipt_unavailable" {
		t.Fatal("corrupt result accepted", e)
	}
}

func TestCompleteCommandReceiptLeaseFailuresRemainRetryableAndABARejected(t *testing.T) {
	s, p, proj, entity, takes := completeCommandFixture(t)
	ctx := context.Background()
	c := completeAdopt(t, s, p, proj, entity, takes[0])
	bad := c
	bad.EditLeases = []domain.EditLeaseProof{{ResourceKind: "mask", ResourceID: entity}}
	if _, e := s.Execute(ctx, p, bad); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	bad.EditLeases = []domain.EditLeaseProof{{ResourceKind: "mask", ResourceID: entity, ClientID: domain.ID(), Token: strings.Repeat("a", 64), Generation: 1}}
	if _, e := s.Execute(ctx, p, bad); errorCode(e) != "scope_mismatch" {
		t.Fatal(e)
	}
	var count int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM text_revision_admissions WHERE id=$1`, c.CommandID).Scan(&count); e != nil || count != 0 {
		t.Fatal("temporary proof poisoned original identity", e, count)
	}
	if _, e := s.Execute(ctx, p, c); e != nil {
		t.Fatal("sameID valid credential retry", e)
	}
	b := completeAdopt(t, s, p, proj, entity, takes[1])
	if _, e := s.Execute(ctx, p, b); e != nil {
		t.Fatal(e)
	}
	for _, take := range []string{takes[2], takes[1]} {
		if _, e := s.Execute(ctx, p, completeAdopt(t, s, p, proj, entity, take)); e != nil {
			t.Fatal(e)
		}
	}
	before, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	undo := envelope(p, proj, "command.undo", domain.Row{"commandId": b.CommandID}, []string{entity}, nil)
	if _, e := s.Execute(ctx, p, undo); errorCode(e) != "command_rejected" {
		t.Fatal("ABA undo not blocked", e)
	}
	after, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("ABA undo altered later choice")
	}
	latest := completeAdopt(t, s, p, proj, entity, takes[0])
	if _, e := s.Execute(ctx, p, latest); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Execute(ctx, p, completeAdopt(t, s, p, proj, entity, takes[0])); e != nil {
		t.Fatal(e)
	}
	undo = envelope(p, proj, "command.undo", domain.Row{"commandId": latest.CommandID}, []string{entity}, nil)
	if _, e := s.Execute(ctx, p, undo); errorCode(e) != "command_rejected" {
		t.Fatal("repeat explicit adoption not blocked", e)
	}
}

// A later Film adoption is explicit intent even when selecting the same Take
// produces no Take diff. The older generic adoption must not undo that choice.
func TestCompleteCommandReceiptUndoRespectsLaterFilmAdoption(t *testing.T) {
	f := filmPG(t)
	old, next := f.take(t), f.take(t)
	entity := f.source.Shot.EntityID
	if _, e := f.store.Execute(f.ctx, f.actor, completeAdopt(t, f.store, f.actor, f.project, entity, old)); e != nil {
		t.Fatal(e)
	}
	original := completeAdopt(t, f.store, f.actor, f.project, entity, next)
	if _, e := f.store.Execute(f.ctx, f.actor, original); e != nil {
		t.Fatal(e)
	}
	if e := f.store.Pool.QueryRow(f.ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&f.source.Shot.Revision); e != nil {
		t.Fatal(e)
	}
	beforePreview := f.snapshot(t)
	film, preview := f.step(t, "take-select", *f.source.Shot, domain.FilmTakeSelectInputV1{TakeID: next})
	if !reflect.DeepEqual(beforePreview, f.snapshot(t)) {
		t.Fatal("Film preview wrote business state")
	}
	for _, change := range preview.Plan.Changes {
		if change.ResourceType == "take" {
			t.Fatal("same-Take Film fixture must have no Take diff")
		}
	}
	filmResult, e := f.store.Execute(f.ctx, f.actor, film)
	if e != nil {
		t.Fatal(e)
	}
	if len(filmResult.Changes) != 1 || filmResult.Changes[0].ResourceType != "entity" {
		t.Fatal("expected only entity touch", filmResult.Changes)
	}
	before := f.snapshot(t)
	undo := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": original.CommandID}, []string{entity}, nil)
	if _, e := f.store.Execute(f.ctx, f.actor, undo); errorCode(e) != "command_rejected" {
		t.Fatal("later Film same-Take adoption was overwritten", e)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Fatal("rejected undo changed current snapshot")
	}
	rejected, e := f.store.CommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, undo.CommandID)
	if e != nil || rejected.State != "rejected" || rejected.Code != "undo_conflict" {
		t.Fatal(rejected, e)
	}
	originalReceipt, e := f.store.CommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, original.CommandID)
	if e != nil || originalReceipt.State != "accepted" || originalReceipt.UndoneBy != nil {
		t.Fatal("old adoption linkage changed", originalReceipt, e)
	}
	filmReceipt, e := f.store.FilmStepCommandReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, film.CommandID)
	if e != nil || !reflect.DeepEqual(filmReceipt.(domain.FilmStepAcceptedReceiptV1).Result, filmResult) {
		t.Fatal("later Film receipt changed", e)
	}
}
