package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

func TestFrozenReviewsAndProjectLifecycle(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	entity := createEntity(t, s, p, proj)
	viewerID := domain.ID()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) SELECT $1,'指定审核人',password_hash FROM users WHERE id=$2`, viewerID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'reviewer')`, domain.ID(), viewerID, p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	open := envelope(p, proj, "review.openRound", domain.Row{"title": "第一轮", "reviewerIds": []string{p.UserID, viewerID}}, nil, nil)
	out, e := s.Execute(ctx, p, open)
	if e != nil {
		t.Fatal(e)
	}
	var roundID string
	for _, c := range out.Changes {
		if c.ResourceType == "review" {
			roundID = c.ResourceID
		}
	}
	if roundID == "" {
		t.Fatal("no frozen review round")
	}
	_, e = s.Execute(ctx, p, envelope(p, proj, "entity.update", domain.Row{"id": entity, "title": "审核后新版本"}, []string{entity}, map[string]int64{entity: 1}))
	if e != nil {
		t.Fatal(e)
	}
	var frozenBytes []byte
	var reviewed int64
	if e = s.Pool.QueryRow(ctx, `SELECT snapshot,reviewed_revision FROM review_rounds WHERE id=$1`, roundID).Scan(&frozenBytes, &reviewed); e != nil {
		t.Fatal(e)
	}
	var frozen domain.Snapshot
	json.Unmarshal(frozenBytes, &frozen)
	if frozen.Entities[0]["title"] != "原题" || reviewed != 2 {
		t.Fatalf("review drifted: %d %+v", reviewed, frozen.Entities)
	}
	approve := envelope(p, proj, "review.decide", domain.Row{"roundId": roundID, "decision": "approved"}, nil, map[string]int64{roundID: 1})
	if _, e = s.Execute(ctx, p, approve); e != nil {
		t.Fatal(e)
	}
	var state string
	s.Pool.QueryRow(ctx, `SELECT status FROM review_rounds WHERE id=$1`, roundID).Scan(&state)
	if state != "open" {
		t.Fatal("one approval prematurely approved all reviewers")
	}
	viewer := Principal{UserID: viewerID, WorkspaceID: p.WorkspaceID, Role: "reviewer"}
	if _, e = s.Execute(ctx, viewer, envelope(viewer, proj, "review.decide", domain.Row{"roundId": roundID, "decision": "approved"}, nil, map[string]int64{roundID: 1})); e != nil {
		t.Fatal(e)
	}
	s.Pool.QueryRow(ctx, `SELECT status FROM review_rounds WHERE id=$1`, roundID).Scan(&state)
	if state != "approved" {
		t.Fatal("required approvals not projected")
	}
	var mismatches int
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM review_decisions WHERE reviewed_revision<>$1`, reviewed).Scan(&mismatches)
	if mismatches != 0 {
		t.Fatal("decisions not bound to frozen revision")
	}
	snap, _ := s.Snapshot(ctx, p, proj.ID)
	_, e = s.Execute(ctx, p, envelope(p, proj, "project.update", domain.Row{"name": "完成作品", "tags": []string{"品牌", "封面"}}, nil, map[string]int64{proj.ID: snap.Project.Revision}))
	if e != nil {
		t.Fatal(e)
	}
	snap, _ = s.Snapshot(ctx, p, proj.ID)
	if snap.Project.Name != "完成作品" || len(snap.Project.Tags) != 2 {
		t.Fatal("project metadata not persisted")
	}
	_, e = s.Execute(ctx, p, envelope(p, proj, "project.archive", domain.Row{"archived": true}, nil, map[string]int64{proj.ID: snap.Project.Revision}))
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Execute(ctx, p, envelope(p, proj, "entity.create", domain.Row{"type": "note", "title": "不得修改"}, nil, nil))
	if errorCode(e) != "project_archived" {
		t.Fatalf("archived project accepted write: %v", e)
	}
	snap, _ = s.Snapshot(ctx, p, proj.ID)
	_, e = s.Execute(ctx, p, envelope(p, proj, "project.archive", domain.Row{"archived": false}, nil, map[string]int64{proj.ID: snap.Project.Revision}))
	if e != nil {
		t.Fatal(e)
	}
}
