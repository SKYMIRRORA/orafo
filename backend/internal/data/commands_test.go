package data

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL to run real PostgreSQL isolation tests")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "test_" + domain.ID()[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	s := &Store{Pool: pool}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	if e = s.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	return s
}
func fixture(t *testing.T) (*Store, Principal, domain.Project) {
	t.Helper()
	s := testStore(t)
	ss, e := s.Setup(context.Background(), "test-owner", "test-password-1234")
	if e != nil {
		t.Fatal(e)
	}
	p, e := s.CreateProject(context.Background(), ss.Principal, "可恢复作品", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	return s, ss.Principal, p
}
func envelope(p Principal, proj domain.Project, kind string, body domain.Row, ids []string, revs map[string]int64) domain.Command {
	b, _ := json.Marshal(body)
	return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: proj.ID, BranchID: proj.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: ids}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
}
func errorCode(e error) string {
	var de *domain.Error
	if errors.As(e, &de) {
		return de.Code
	}
	return ""
}
func createEntity(t *testing.T, s *Store, p Principal, proj domain.Project) string {
	t.Helper()
	id := domain.ID()
	_, e := s.Execute(context.Background(), p, envelope(p, proj, "entity.create", domain.Row{"id": id, "type": "note", "title": "原题", "content": "原文"}, nil, nil))
	if e != nil {
		t.Fatal(e)
	}
	return id
}
func TestCommandsIdempotencyConflictAndActor(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	id := domain.ID()
	cmd := envelope(p, proj, "entity.create", domain.Row{"id": id, "type": "note", "title": "开场"}, nil, nil)
	a, e := s.Execute(ctx, p, cmd)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Execute(ctx, p, cmd)
	if e != nil || !b.Replayed || b.EventID != a.EventID {
		t.Fatalf("retry not replayed: %+v %v", b, e)
	}
	cmd.Payload = json.RawMessage(`{"type":"note","title":"changed"}`)
	if _, e = s.Execute(ctx, p, cmd); errorCode(e) != "idempotency_conflict" {
		t.Fatalf("mismatched command reuse accepted: %v", e)
	}
	spoof := envelope(p, proj, "entity.update", domain.Row{"id": id, "title": "攻击"}, []string{id}, map[string]int64{id: 1})
	spoof.Actor.ID = domain.ID()
	if _, e = s.Execute(ctx, p, spoof); errorCode(e) != "actor_mismatch" {
		t.Fatalf("spoof accepted: %v", e)
	}
	stale := envelope(p, proj, "entity.update", domain.Row{"id": id, "title": "冲突"}, []string{id}, map[string]int64{id: 0})
	if _, e = s.Execute(ctx, p, stale); errorCode(e) != "revision_conflict" {
		t.Fatalf("stale revision accepted: %v", e)
	}
	missing := envelope(p, proj, "entity.update", domain.Row{"id": id, "title": "无基线"}, []string{id}, nil)
	if _, e = s.Execute(ctx, p, missing); errorCode(e) != "revision_required" {
		t.Fatalf("missing revision accepted: %v", e)
	}
	scope := envelope(p, proj, "entity.update", domain.Row{"id": id, "title": "扩范围"}, nil, map[string]int64{id: 1})
	if _, e = s.Execute(ctx, p, scope); errorCode(e) != "scope_mismatch" {
		t.Fatalf("scope escape accepted: %v", e)
	}
	var entities, events, outbox int
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities`).Scan(&entities)
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM domain_events`).Scan(&events)
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM outbox`).Scan(&outbox)
	if entities != 1 || events != 2 || outbox != 2 {
		t.Fatalf("retry/failed command leaked facts: %d %d %d", entities, events, outbox)
	}
}
func TestConcurrentConflictAndScopedUndo(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	id := createEntity(t, s, p, proj)
	a := envelope(p, proj, "entity.update", domain.Row{"id": id, "title": "新题"}, []string{id}, map[string]int64{id: 1})
	if _, e := s.Execute(ctx, p, a); e != nil {
		t.Fatal(e)
	}
	b := envelope(p, proj, "entity.update", domain.Row{"id": id, "content": "保留的人工内容"}, []string{id}, map[string]int64{id: 2})
	if _, e := s.Execute(ctx, p, b); e != nil {
		t.Fatal(e)
	}
	undo := envelope(p, proj, "command.undo", domain.Row{"commandId": a.CommandID}, []string{id}, nil)
	if _, e := s.Execute(ctx, p, undo); e != nil {
		t.Fatalf("nonoverlapping undo blocked: %v", e)
	}
	snap, e := s.Snapshot(ctx, p, proj.ID)
	if e != nil {
		t.Fatal(e)
	}
	if snap.Entities[0]["title"] != "原题" || snap.Entities[0]["content"] != "保留的人工内容" {
		t.Fatalf("undo overwrote concurrent edit: %+v", snap.Entities[0])
	}
	c := envelope(p, proj, "entity.update", domain.Row{"id": id, "content": "后续内容"}, []string{id}, map[string]int64{id: 4})
	if _, e = s.Execute(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, proj, "command.undo", domain.Row{"commandId": b.CommandID}, []string{id}, nil)); errorCode(e) != "undo_conflict" {
		t.Fatalf("overlapping undo accepted: %v", e)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, title := range []string{"并发甲", "并发乙"} {
		wg.Add(1)
		go func(title string) {
			defer wg.Done()
			_, e := s.Execute(ctx, p, envelope(p, proj, "entity.update", domain.Row{"id": id, "title": title}, []string{id}, map[string]int64{id: 5}))
			errs <- e
		}(title)
	}
	wg.Wait()
	close(errs)
	success, conflict := 0, 0
	for e := range errs {
		if e == nil {
			success++
		} else if errorCode(e) == "revision_conflict" {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("lost concurrent update: %d successful %d conflicts", success, conflict)
	}
}
func TestProjectionIdentityAtomicBatchAndConstraint(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	id := createEntity(t, s, p, proj)
	snap, _ := s.Snapshot(ctx, p, proj.ID)
	first := domain.String(snap.BoardItems[0], "id")
	second := domain.ID()
	if _, e := s.Execute(ctx, p, envelope(p, proj, "board.item.create", domain.Row{"id": second, "entityId": id, "x": 500, "y": 0}, []string{id}, nil)); e != nil {
		t.Fatal(e)
	}
	move := envelope(p, proj, "board.move", domain.Row{"items": []domain.Row{{"id": first, "x": 100, "y": 100}, {"id": second, "x": 200, "y": 200}}}, []string{id}, map[string]int64{first: 1, second: 0})
	if _, e := s.Execute(ctx, p, move); errorCode(e) != "revision_conflict" {
		t.Fatalf("batch should conflict %v", e)
	}
	snap, _ = s.Snapshot(ctx, p, proj.ID)
	for _, it := range snap.BoardItems {
		if it["id"] == first && domain.Number(it, "x") != 0 {
			t.Fatal("atomic batch partially committed")
		}
	}
	del := envelope(p, proj, "board.item.delete", domain.Row{"id": second}, []string{id}, map[string]int64{second: 1})
	if _, e := s.Execute(ctx, p, del); e != nil {
		t.Fatal(e)
	}
	snap, _ = s.Snapshot(ctx, p, proj.ID)
	if len(snap.Entities) != 1 || len(snap.BoardItems) != 1 {
		t.Fatal("projection deletion removed creative identity")
	}
	lock := envelope(p, proj, "constraint.set", domain.Row{"entityId": id, "field": "content", "reason": "客户确认的文案", "enabled": true}, []string{id}, nil)
	if _, e := s.Execute(ctx, p, lock); e != nil {
		t.Fatal(e)
	}
	change := envelope(p, proj, "entity.update", domain.Row{"id": id, "content": "不得修改"}, []string{id}, map[string]int64{id: 1})
	if _, e := s.Execute(ctx, p, change); errorCode(e) != "constraint_violation" {
		t.Fatalf("locked content edited: %v", e)
	}
}
func TestRevocationAndCrossWorkspace(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	id := createEntity(t, s, p, proj)
	forged := p
	forged.WorkspaceID = domain.ID()
	if _, e := s.Snapshot(ctx, forged, proj.ID); errorCode(e) != "not_found" {
		t.Fatalf("cross-tenant read accepted %v", e)
	}
	_, e := s.Pool.Exec(ctx, `DELETE FROM memberships WHERE user_id=$1`, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	cmd := envelope(p, proj, "entity.update", domain.Row{"id": id, "title": "撤权后"}, []string{id}, map[string]int64{id: 1})
	if _, e = s.Execute(ctx, p, cmd); errorCode(e) != "not_found" {
		t.Fatalf("revoked actor still wrote: %v", e)
	}
}
