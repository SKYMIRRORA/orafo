package data

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func takeClearFixture(t *testing.T) (*Store, Principal, domain.Project, string, []string) {
	t.Helper()
	s, p, proj := fixture(t)
	entity := createEntity(t, s, p, proj)
	takes := []string{domain.ID(), domain.ID()}
	for _, take := range takes {
		asset := domain.ID()
		c := envelope(p, proj, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "candidate.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("c", 64), "storage_key": "synthetic/" + asset, "width": 3, "height": 2}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "synthetic; no provider"}}, []string{entity}, nil)
		if _, e := executeWithEditLeases(t, s, context.Background(), p, c); e != nil {
			t.Fatal(e)
		}
	}
	return s, p, proj, entity, takes
}

// Expected revisions are the current ones of the entity and of each listed take.
func takeClearCommand(t *testing.T, s *Store, p Principal, proj domain.Project, entity string, takes ...string) domain.Command {
	t.Helper()
	revs := map[string]int64{}
	read := func(table, id string) {
		var rev int64
		if e := s.Pool.QueryRow(context.Background(), `SELECT revision FROM `+table+` WHERE id=$1`, id).Scan(&rev); e != nil {
			t.Fatal(e)
		}
		revs[id] = rev
	}
	read("creative_entities", entity)
	for _, id := range takes {
		read("takes", id)
	}
	return envelope(p, proj, "take.clear", domain.Row{"entityId": entity}, []string{entity}, revs)
}

func takeClearState(t *testing.T, s *Store, p Principal, proj domain.Project, entity string) (domain.Row, map[string]domain.Row) {
	t.Helper()
	snap, e := s.SnapshotBranch(context.Background(), p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	var card domain.Row
	for _, r := range snap.Entities {
		if domain.String(r, "id") == entity {
			card = r
		}
	}
	takes := map[string]domain.Row{}
	for _, r := range snap.Takes {
		takes[domain.String(r, "id")] = r
	}
	return card, takes
}

func takeClearRevision(r domain.Row) int64 { return int64(domain.Number(r, "revision")) }

// Adoption commands keep a durable refusal: permanent errors arrive as
// command_rejected and the original code is read back from the receipt.
func takeClearRefusal(t *testing.T, s *Store, p Principal, proj domain.Project, c domain.Command, e error) (string, string) {
	t.Helper()
	var de *domain.Error
	if !errors.As(e, &de) {
		t.Fatal("expected a refusal", e)
	}
	if de.Code != "command_rejected" {
		return de.Code, de.Message
	}
	receipt, err := s.CommandReceipt(context.Background(), p, proj.ID, proj.BranchID, c.CommandID)
	if err != nil || receipt.State != "rejected" {
		t.Fatal("refusal receipt", receipt, err)
	}
	return receipt.Code, receipt.Message
}

func TestTakeClearLeavesEntityWithoutAdoption(t *testing.T) {
	s, p, proj, entity, takes := takeClearFixture(t)
	ctx := context.Background()
	if _, e := s.Execute(ctx, p, completeAdopt(t, s, p, proj, entity, takes[0])); e != nil {
		t.Fatal(e)
	}
	card, before := takeClearState(t, s, p, proj, entity)
	if before[takes[0]]["selected"] != true {
		t.Fatal("fixture adoption missing", before[takes[0]])
	}
	clear := takeClearCommand(t, s, p, proj, entity, takes[0])
	result, e := s.Execute(ctx, p, clear)
	if e != nil {
		t.Fatal(e)
	}
	cleared, after := takeClearState(t, s, p, proj, entity)
	for id, take := range after {
		if take["selected"] == true {
			t.Fatal("candidate still adopted", id, take)
		}
	}
	first := after[takes[0]]
	if domain.String(first, "status") != "candidate" || takeClearRevision(first) != takeClearRevision(before[takes[0]])+1 || takeClearRevision(cleared) != takeClearRevision(card)+1 {
		t.Fatal("clear must reset the candidate and bump both revisions", first, cleared)
	}
	if !reflect.DeepEqual(after[takes[1]], before[takes[1]]) {
		t.Fatal("unadopted candidate changed", after[takes[1]])
	}
	receipt, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, clear.CommandID)
	if e != nil || receipt.State != "accepted" || !reflect.DeepEqual(*receipt.Result, result) {
		t.Fatal("clear receipt", receipt, e)
	}
}

func TestTakeClearRequiresRevisions(t *testing.T) {
	s, p, proj, entity, takes := takeClearFixture(t)
	ctx := context.Background()
	if _, e := s.Execute(ctx, p, completeAdopt(t, s, p, proj, entity, takes[0])); e != nil {
		t.Fatal(e)
	}
	before, e := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{takes[0], entity} {
		missing := takeClearCommand(t, s, p, proj, entity, takes[0])
		delete(missing.ExpectedRevisions, id)
		if _, e = s.Execute(ctx, p, missing); errorCode(e) != "revision_required" {
			t.Fatal("clear without a revision", id, e)
		}
		stale := takeClearCommand(t, s, p, proj, entity, takes[0])
		stale.ExpectedRevisions[id]--
		_, e = s.Execute(ctx, p, stale)
		if code, _ := takeClearRefusal(t, s, p, proj, stale, e); code != "revision_conflict" {
			t.Fatal("clear with a stale revision", id, e)
		}
	}
	after, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("refused clear changed the snapshot")
	}
}

func TestTakeClearRequiresEntityInScope(t *testing.T) {
	s, p, proj, entity, takes := takeClearFixture(t)
	ctx := context.Background()
	if _, e := s.Execute(ctx, p, completeAdopt(t, s, p, proj, entity, takes[0])); e != nil {
		t.Fatal(e)
	}
	c := takeClearCommand(t, s, p, proj, entity, takes[0])
	c.Scope.EntityIDs = []string{}
	_, e := s.Execute(ctx, p, c)
	if code, _ := takeClearRefusal(t, s, p, proj, c, e); code != "scope_mismatch" {
		t.Fatal("clear outside the frozen scope", e)
	}
}

func TestTakeClearWithoutAdoptionIsRejected(t *testing.T) {
	s, p, proj, entity, _ := takeClearFixture(t)
	ctx := context.Background()
	before, e := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	clear := takeClearCommand(t, s, p, proj, entity)
	// The retry with the same identity must read back the recorded refusal.
	for attempt := 0; attempt < 2; attempt++ {
		_, e = s.Execute(ctx, p, clear)
		if code, message := takeClearRefusal(t, s, p, proj, clear, e); code != "invalid_argument" || message != "这张卡片当前没有采用的画面" {
			t.Fatal("clear without adoption", attempt, e)
		}
	}
	after, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("refused clear changed the snapshot")
	}
}

func TestUndoTakeClearRestoresAdoption(t *testing.T) {
	s, p, proj, entity, takes := takeClearFixture(t)
	ctx := context.Background()
	if _, e := s.Execute(ctx, p, completeAdopt(t, s, p, proj, entity, takes[0])); e != nil {
		t.Fatal(e)
	}
	_, adopted := takeClearState(t, s, p, proj, entity)
	clear := takeClearCommand(t, s, p, proj, entity, takes[0])
	if _, e := s.Execute(ctx, p, clear); e != nil {
		t.Fatal(e)
	}
	undo := envelope(p, proj, "command.undo", domain.Row{"commandId": clear.CommandID}, []string{entity}, nil)
	undone, e := s.Execute(ctx, p, undo)
	if e != nil {
		t.Fatal("undo clear", e)
	}
	_, restored := takeClearState(t, s, p, proj, entity)
	if restored[takes[0]]["selected"] != true || domain.String(restored[takes[0]], "status") != "accepted" {
		t.Fatal("first candidate not adopted again", restored[takes[0]])
	}
	for _, id := range takes {
		if restored[id]["selected"] != adopted[id]["selected"] || domain.String(restored[id], "status") != domain.String(adopted[id], "status") {
			t.Fatal("undo did not restore the previous adoption", id, restored[id])
		}
	}
	receipt, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, undo.CommandID)
	if e != nil || receipt.State != "accepted" || !reflect.DeepEqual(*receipt.Result, undone) {
		t.Fatal("undo receipt", receipt, e)
	}
	original, e := s.CommandReceipt(ctx, p, proj.ID, proj.BranchID, clear.CommandID)
	if e != nil || original.UndoneBy == nil || *original.UndoneBy != undo.CommandID {
		t.Fatal("clear receipt does not link its undo", original, e)
	}
}

func TestUndoOlderSelectAfterClearConflicts(t *testing.T) {
	s, p, proj, entity, takes := takeClearFixture(t)
	ctx := context.Background()
	adopt := completeAdopt(t, s, p, proj, entity, takes[0])
	if _, e := s.Execute(ctx, p, adopt); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Execute(ctx, p, takeClearCommand(t, s, p, proj, entity, takes[0])); e != nil {
		t.Fatal(e)
	}
	before, e := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	undo := envelope(p, proj, "command.undo", domain.Row{"commandId": adopt.CommandID}, []string{entity}, nil)
	_, e = s.Execute(ctx, p, undo)
	if code, _ := takeClearRefusal(t, s, p, proj, undo, e); code != "undo_conflict" {
		t.Fatal("older adoption undone over a later clear", e)
	}
	after, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("refused undo changed the snapshot")
	}
}

func TestUndoTakeClearAfterLaterAdoptionConflicts(t *testing.T) {
	s, p, proj, entity, takes := takeClearFixture(t)
	ctx := context.Background()
	if _, e := s.Execute(ctx, p, completeAdopt(t, s, p, proj, entity, takes[0])); e != nil {
		t.Fatal(e)
	}
	clear := takeClearCommand(t, s, p, proj, entity, takes[0])
	if _, e := s.Execute(ctx, p, clear); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Execute(ctx, p, completeAdopt(t, s, p, proj, entity, takes[1])); e != nil {
		t.Fatal(e)
	}
	before, e := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	undo := envelope(p, proj, "command.undo", domain.Row{"commandId": clear.CommandID}, []string{entity}, nil)
	_, e = s.Execute(ctx, p, undo)
	if code, _ := takeClearRefusal(t, s, p, proj, undo, e); code != "undo_conflict" {
		t.Fatal("clear undone over a later adoption", e)
	}
	after, _ := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("refused undo changed the snapshot")
	}
}
