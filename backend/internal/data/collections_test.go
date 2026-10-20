package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func collectionSetup(t *testing.T) (*Store, Principal, domain.Project, string, []string, domain.CollectionDefinition) {
	t.Helper()
	s, p, pr := fixture(t)
	ids := []string{createEntity(t, s, p, pr), createEntity(t, s, p, pr)}
	def := domain.CollectionDefinition{Version: 1, Name: "原稿集合", Mode: "mixed", Match: "all", Rules: []domain.CollectionRule{{Field: "title", Operator: "contains", Values: []string{"原"}}}, PinnedIDs: []string{ids[1]}, Order: []string{ids[1], ids[0]}}
	id := domain.ID()
	c := envelope(p, pr, "collection.create", domain.Row{"id": id, "definition": def}, nil, nil)
	a, e := s.Execute(context.Background(), p, c)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Execute(context.Background(), p, c)
	if e != nil || !b.Replayed || b.EventID != a.EventID {
		t.Fatal("collection create must replay exactly", e)
	}
	return s, p, pr, id, ids, def
}
func TestCollectionsCASReadOnlyAndNoImplicitContentChanges(t *testing.T) {
	s, p, pr, id, ids, def := collectionSetup(t)
	ctx := context.Background()
	before, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	preview, e := s.CollectionPreview(ctx, p, pr.ID, pr.BranchID, id, 1, nil)
	if e != nil {
		t.Fatal(e)
	}
	resolved := preview["resolution"].(domain.CollectionResolution)
	if len(resolved.Members) != 2 || resolved.Members[0].ID != ids[1] {
		t.Fatal("saved resolution lost order")
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("GET preview changed persistent project")
	}
	def.Name = "另一份已保存定义"
	cmd := envelope(p, pr, "collection.save", domain.Row{"id": id, "definition": def}, nil, map[string]int64{id: 1})
	if _, e = s.Execute(ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	cmd.CommandID = domain.ID()
	if _, e = s.Execute(ctx, p, cmd); errorCode(e) != "revision_conflict" {
		t.Fatal("stale definition overwritten", e)
	}
	reader := collabMember(t, s, p, "viewer")
	if _, e = s.CollectionCommandReceipt(ctx, reader, pr.ID, pr.BranchID, cmd.CommandID); errorCode(e) != "not_found" {
		t.Fatal("missing receipt not 404 contract", e)
	}
	if _, e = s.CollectionPreview(ctx, reader, pr.ID, pr.BranchID, id, 2, nil); e != nil {
		t.Fatal(e)
	}
	write := envelope(reader, pr, "collection.archive", domain.Row{"id": id, "archived": true}, nil, map[string]int64{id: 2})
	if _, e = s.Execute(ctx, reader, write); errorCode(e) != "forbidden" {
		t.Fatal("viewer wrote", e)
	}
	after, _ = s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before.Entities, after.Entities) || !reflect.DeepEqual(before.BoardItems, after.BoardItems) || !reflect.DeepEqual(before.Takes, after.Takes) || !reflect.DeepEqual(before.Clips, after.Clips) {
		t.Fatal("saving collection changed original work")
	}
}
func TestCollectionsPlacementFreezesSubsetAndPreservesOldLayout(t *testing.T) {
	s, p, pr, id, ids, _ := collectionSetup(t)
	ctx := context.Background()
	snap, _ := s.Snapshot(ctx, p, pr.ID)
	for _, b := range snap.BoardItems {
		if b["entityId"] == ids[1] {
			_, e := s.Execute(ctx, p, envelope(p, pr, "board.item.delete", domain.Row{"id": b["id"]}, []string{ids[1]}, map[string]int64{domain.String(b, "id"): int64(domain.Number(b, "revision"))}))
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	snap, _ = s.Snapshot(ctx, p, pr.ID)
	preview, e := s.CollectionPreview(ctx, p, pr.ID, pr.BranchID, id, 1, nil)
	if e != nil {
		t.Fatal(e)
	}
	resolved := preview["resolution"].(domain.CollectionResolution)
	cmd := envelope(p, pr, "collection.place", domain.Row{"id": id, "digest": resolved.Digest, "projectRevision": preview["projectRevision"], "entityIds": ids, "confirmed": true}, ids, map[string]int64{id: 1, ids[0]: 1, ids[1]: 1})
	a, e := s.Execute(ctx, p, cmd)
	if e != nil {
		t.Fatal(e)
	}
	again, e := s.Execute(ctx, p, cmd)
	if e != nil || !again.Replayed || again.EventID != a.EventID {
		t.Fatal("placement replay duplicated", e)
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if len(after.BoardItems) != 2 || len(after.Clips) != 0 || len(after.Takes) != 0 {
		t.Fatal("placement created content or duplicate")
	}
	for _, old := range snap.BoardItems {
		found := false
		for _, b := range after.BoardItems {
			if b["id"] == old["id"] {
				found = reflect.DeepEqual(b, old)
			}
		}
		if !found {
			t.Fatal("old layout moved")
		}
	}
	stale := cmd
	stale.CommandID = domain.ID()
	if _, e = s.Execute(ctx, p, stale); errorCode(e) != "revision_conflict" {
		t.Fatal("stale place should require review", e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": cmd.CommandID}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	undone, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(undone.BoardItems, snap.BoardItems) {
		t.Fatal("undo did not preserve original layout")
	}
}
func TestCollectionsPortableDefinitionsMissingReferencesAndBranchIndependence(t *testing.T) {
	s, p, pr, id, ids, def := collectionSetup(t)
	ctx := context.Background()
	def.PinnedIDs = append(def.PinnedIDs, ids[0])
	_, e := s.Execute(ctx, p, envelope(p, pr, "collection.save", domain.Row{"id": id, "definition": def}, nil, map[string]int64{id: 1}))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "entity.delete", domain.Row{"id": ids[0]}, []string{ids[0]}, map[string]int64{ids[0]: 1})); e != nil {
		t.Fatal(e)
	}
	snap, _ := s.Snapshot(ctx, p, pr.ID)
	before := snap.Collections[0]
	fork, _ := forkFixture(t, s, p, snap.Project)
	if len(fork.Collections) != 1 || fork.Collections[0]["id"] == id {
		t.Fatal("collection not independently cloned")
	}
	fd, e := collectionDefinition(fork.Collections[0])
	if e != nil {
		t.Fatal(e)
	}
	res, e := domain.ResolveCollection(fd, fork)
	if e != nil || len(res.Members) != 1 || len(res.MissingPinnedIDs) != 1 || res.Members[0].ID == ids[1] {
		t.Fatal("fork collection remap/missing refs failed", e, res)
	}
	operation := domain.ID()
	imported, e := s.ImportProject(ctx, p, operation, "collection-archive-fixture", "集合导入", snap, map[string]domain.Row{}, json.RawMessage(`{}`))
	if e != nil {
		t.Fatal(e)
	}
	fresh, e := s.Snapshot(ctx, p, imported.Project.ID)
	if e != nil || len(fresh.Collections) != 1 {
		t.Fatal("collection import missing", e)
	}
	d, e := collectionDefinition(fresh.Collections[0])
	if e != nil {
		t.Fatal(e)
	}
	r, e := domain.ResolveCollection(d, fresh)
	if e != nil || len(r.Members) != 1 || len(r.MissingPinnedIDs) != 1 || r.MissingPinnedIDs[0] == ids[0] {
		t.Fatal("import must remap both live and missing references", e, r)
	}
	old, _ := s.SnapshotBranch(ctx, p, pr.ID, pr.BranchID)
	if !reflect.DeepEqual(before, old.Collections[0]) {
		t.Fatal("portability mutated source collection")
	}
}
