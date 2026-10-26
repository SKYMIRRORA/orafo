package data

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

func TestProjectTeamUpgradeFrom135PreservesOriginalRowsAndReplays(t *testing.T) {
	dsn := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL to run real PostgreSQL upgrade")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	schema := "test_team_upgrade_" + domain.ID()[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		admin.Close()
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
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	s := &Store{Pool: pool}
	oldDir := t.TempDir()
	source := filepath.Join("..", "..", "migrations")
	entries, e := os.ReadDir(source)
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") || entry.Name() >= "136_" {
			continue
		}
		raw, e := os.ReadFile(filepath.Join(source, entry.Name()))
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(oldDir, entry.Name()), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.Migrate(ctx, oldDir); e != nil {
		t.Fatal(e)
	}
	// The predecessor is the real mainline schema, not the older 134 baseline.
	// This assertion deliberately requires integration of the upstream 135 file.
	var predecessor string
	if e = pool.QueryRow(ctx, `SELECT version FROM schema_migrations WHERE version='135_runtime_image_batch_admissions.sql'`).Scan(&predecessor); e != nil {
		t.Fatalf("upgrade baseline must include upstream runtime image-batch migration 135: %v", e)
	}
	ss, e := s.Setup(ctx, "upgrade-team-owner", "upgrade-password-1234")
	if e != nil {
		t.Fatal(e)
	}
	p := ss.Principal
	pr, e := s.CreateProject(ctx, p, "保留既有工程", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	entity := createEntity(t, s, p, pr)
	if _, e = s.Execute(ctx, p, envelope(p, pr, "review.openRound", domain.Row{"title": "升级前固定整项目审核"}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	runID := domain.ID()
	if _, e = pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$1,'running','{"originalGuard":"inflight original request, no redispatch"}')`, runID, p.WorkspaceID, pr.ID, p.UserID); e != nil {
		t.Fatal(e)
	}
	capture := func(after bool) any {
		t.Helper()
		review := "to_jsonb(r)"
		if after {
			review = "to_jsonb(r)-'purpose'-'scope'"
		}
		query := `SELECT jsonb_build_object('users',(SELECT jsonb_agg(to_jsonb(u) ORDER BY id) FROM users u),'members',(SELECT jsonb_agg(to_jsonb(m) ORDER BY id) FROM memberships m),'projects',(SELECT jsonb_agg(to_jsonb(p) ORDER BY id) FROM projects p),'entities',(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM creative_entities e),'reviews',(SELECT jsonb_agg(` + review + ` ORDER BY id) FROM review_rounds r),'runs',(SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM runtime_runs r),'commands',(SELECT jsonb_agg(to_jsonb(c) ORDER BY id) FROM commands c),'revisions',(SELECT jsonb_agg(to_jsonb(v) ORDER BY id) FROM entity_revisions v),'events',(SELECT jsonb_agg(to_jsonb(e) ORDER BY seq) FROM domain_events e),'outbox',(SELECT jsonb_agg(to_jsonb(o) ORDER BY id) FROM outbox o))`
		var raw []byte
		if e := pool.QueryRow(ctx, query).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		var value any
		if e := json.Unmarshal(raw, &value); e != nil {
			t.Fatal(e)
		}
		return value
	}
	before := capture(false)
	if e = s.Migrate(ctx, source); e != nil {
		t.Fatal(e)
	}
	after := capture(true)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("upgrade changed existing rows")
	}
	var purpose string
	var empty bool
	if e = pool.QueryRow(ctx, `SELECT purpose,scope='{}'::jsonb FROM review_rounds LIMIT 1`).Scan(&purpose, &empty); e != nil || purpose != "project" || !empty {
		t.Fatal(purpose, empty, e)
	}
	if e = s.Migrate(ctx, source); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, capture(true)) {
		t.Fatal("migration replay changed existing data")
	}
	teamApply(t, s, p, pr, teamCreate(pr, p.UserID, p.UserID, entity))
}
