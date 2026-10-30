package data

import (
	"context"
	"encoding/json"
	"testing"

	"orafo/internal/domain"
)

func TestEntityRevisionRevisitReadonlyPG(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entityID := createEntity(t, s, p, pr)
	if _, e := s.Execute(ctx, p, envelope(p, pr, "entity.update", domain.Row{"id": entityID, "content": "第二版正文"}, []string{entityID}, map[string]int64{entityID: 1})); e != nil {
		t.Fatal(e)
	}
	var history int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM entity_revisions WHERE resource_id=$1 AND resource_type='entity'`, entityID).Scan(&history); e != nil || history < 2 {
		t.Fatalf("expected entity_revisions after create/update, got %d %v", history, e)
	}
	old, e := s.EntityRevision(ctx, p, pr.ID, pr.BranchID, entityID, 1)
	if e != nil {
		t.Fatal(e)
	}
	if old.Revision != 1 || old.ResourceID != entityID || old.ResourceType != "entity" || old.CommandID == "" || old.BranchID != pr.BranchID {
		t.Fatalf("bad revision meta %+v", old)
	}
	var snap domain.Row
	if e := json.Unmarshal(old.Snapshot, &snap); e != nil {
		t.Fatal(e)
	}
	if domain.String(snap, "content") != "原文" {
		t.Fatalf("old snapshot content lost: %+v", snap)
	}
	cur, e := s.EntityRevision(ctx, p, pr.ID, pr.BranchID, entityID, 2)
	if e != nil {
		t.Fatal(e)
	}
	if e := json.Unmarshal(cur.Snapshot, &snap); e != nil {
		t.Fatal(e)
	}
	if domain.String(snap, "content") != "第二版正文" {
		t.Fatalf("current snapshot wrong: %+v", snap)
	}
	list, e := s.ListEntityRevisions(ctx, p, pr.ID, pr.BranchID, entityID)
	if e != nil || len(list) < 2 || list[0].Revision < list[len(list)-1].Revision {
		t.Fatalf("list order/meta %+v %v", list, e)
	}
	if _, e = s.EntityRevision(ctx, p, pr.ID, domain.ID(), entityID, 1); errorCode(e) != "not_found" {
		t.Fatalf("wrong branch leaked revision: %v", e)
	}
	if _, e = s.EntityRevision(ctx, p, domain.ID(), pr.BranchID, entityID, 1); errorCode(e) != "not_found" {
		t.Fatalf("wrong project leaked revision: %v", e)
	}
	if _, e = s.EntityRevision(ctx, p, pr.ID, pr.BranchID, entityID, 99); errorCode(e) != "not_found" {
		t.Fatalf("missing revision: %v", e)
	}
	var after int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM entity_revisions WHERE resource_id=$1`, entityID).Scan(&after); e != nil || after != history {
		t.Fatalf("revisit API wrote entity_revisions: before=%d after=%d err=%v", history, after, e)
	}
}
