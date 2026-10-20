package media

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func previewPG(t *testing.T) (*PlanService, data.Principal, domain.RenderScope) {
	t.Helper()
	dsn := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	schema := "preview_" + domain.ID()[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	store := &data.Store{Pool: pool}
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := store.Setup(ctx, "preview-isolated-owner", "preview-test-password-123")
	if e != nil {
		t.Fatal(e)
	}
	project, e := store.CreateProject(ctx, session.Principal, "预览过期隔离夹具", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	snap, e := store.Snapshot(ctx, session.Principal, project.ID)
	if e != nil {
		t.Fatal(e)
	}
	svc := NewPlanService(store, &assets.Service{Store: store, Root: t.TempDir()})
	t.Cleanup(func() {
		svc.Close()
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	return svc, session.Principal, domain.RenderScope{WorkspaceID: project.WorkspaceID, ProjectID: project.ID, ProjectRevision: project.Revision, BranchID: project.BranchID, BranchHeadRevision: project.BranchHeadRevision, TimelineID: project.TimelineID, TimelineRevision: int64(domain.Number(snap.Timeline, "revision")), SnapshotDigest: domain.RenderDigest(snap)}
}
func TestPreviewExpiryDuringActualDatabaseWaitDoesNotPublishReady(t *testing.T) {
	svc, p, scope := previewPG(t)
	m := svc.Preview
	entry := &previewEntry{plan: domain.RenderPlan{Scope: scope}, state: "ready", interests: map[string]bool{}}
	id := domain.ID()
	ticket := &previewTicket{id: id, request: domain.ID(), scope: domain.PreviewScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID, ProjectID: scope.ProjectID, BranchID: scope.BranchID}, entry: entry, created: time.Now(), expires: time.Now().Add(150 * time.Millisecond)}
	m.tickets[id] = ticket
	entry.interests[id] = true
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tx, e := svc.Store.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "LOCK TABLE projects IN ACCESS EXCLUSIVE MODE"); e != nil {
		t.Fatal(e)
	}
	result := make(chan error, 1)
	go func() { _, e := m.Read(ctx, p, scope.ProjectID, scope.BranchID, id, false); result <- e }()
	// Real SELECT authorization is waiting at PostgreSQL, not a mocked read.
	time.Sleep(220 * time.Millisecond)
	if e = tx.Rollback(ctx); e != nil {
		t.Fatal(e)
	}
	e = <-result
	if de, ok := e.(*domain.Error); !ok || de.Code != "render_preview_not_found" {
		t.Fatalf("expired ticket published after wait: %v", e)
	}
}
func TestPreviewLookupExpiryAndBoundedStaticCache(t *testing.T) {
	m := NewPreviewManager(&PlanService{Assets: &assets.Service{Root: t.TempDir()}})
	defer m.Close()
	p := data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID()}
	project, branch, id := domain.ID(), domain.ID(), domain.ID()
	m.tickets[id] = &previewTicket{scope: domain.PreviewScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID, ProjectID: project, BranchID: branch}, expires: time.Now().Add(-time.Nanosecond)}
	if _, e := m.lookup(p, project, branch, id, false); e == nil {
		t.Fatal("expired lookup succeeded")
	}
	if e := m.initRoot(); e != nil {
		t.Fatal(e)
	}
	own := filepath.Join(m.root, domain.ID()+".m4a")
	if e := os.WriteFile(own, []byte("test"), 0600); e != nil {
		t.Fatal(e)
	}
	size, e := m.diskUsage()
	if e != nil || size != 4 {
		t.Fatal("actual orphan bytes excluded", size, e)
	}
	outside := filepath.Join(filepath.Dir(m.root), "original.bin")
	os.WriteFile(outside, []byte("original"), 0600)
	m.safeRemove(outside)
	if _, e = os.Stat(outside); e != nil {
		t.Fatal("cache cleanup crossed root")
	}
}
