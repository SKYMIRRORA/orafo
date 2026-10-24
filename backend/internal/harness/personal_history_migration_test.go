package harness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
)

func personalHistoryBefore95Fixture(t *testing.T) (*data.Store, Scope, string) {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("real isolated PostgreSQL required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "history_upgrade_" + uuid.NewString()[:8]
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	// Use the real old migration bytes and real upgrade, not a hand-written
	// imitation of the backfill query. Each fixture owns its random schema.
	migrations := filepath.Join("..", "..", "migrations")
	before := t.TempDir()
	entries, err := os.ReadDir(migrations)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") || entry.Name() >= "114_personal_history.sql" {
			continue
		}
		body, err := os.ReadFile(filepath.Join(migrations, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(before, entry.Name()), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	store := &data.Store{Pool: pool}
	if err = store.Migrate(ctx, before); err != nil {
		t.Fatal(err)
	}
	session, err := store.Setup(ctx, "history-upgrade-owner", "history-upgrade-password")
	if err != nil {
		t.Fatal(err)
	}
	scope := Scope{WorkspaceID: session.Principal.WorkspaceID, ActorID: session.Principal.UserID}
	return store, scope, migrations
}

func TestPersonalHistoryMigrationPreservesLegacyOrderAndSource(t *testing.T) {
	store, scope, migrations := personalHistoryBefore95Fixture(t)
	ctx := context.Background()
	pool := store.Pool
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := seedPersonalHistoryConversation(t, pool, scope, stamp, "legacy original")
	other := seedPersonalHistoryConversation(t, pool, scope, stamp, "legacy second")
	for i := 0; i < 5; i++ {
		seedPersonalHistoryTurn(t, pool, scope, c, stamp.Add(time.Duration(i%2)*time.Second), "legacy original text")
	}
	seedPersonalHistoryTurn(t, pool, scope, other, stamp, "separate original")
	rows, err := pool.Query(ctx, `SELECT id,run_id,text FROM personal_agent_turns WHERE conversation_id=$1 ORDER BY created_at,id`, c)
	if err != nil {
		t.Fatal(err)
	}
	type original struct{ id, run, text string }
	originals := []original{}
	for rows.Next() {
		var value original
		if err = rows.Scan(&value.id, &value.run, &value.text); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		originals = append(originals, value)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx, migrations); err != nil {
		t.Fatal(err)
	}
	for i, original := range originals {
		var run, text string
		var order int64
		if err = pool.QueryRow(ctx, `SELECT run_id,text,history_order FROM personal_agent_turns WHERE id=$1`, original.id).Scan(&run, &text, &order); err != nil || run != original.run || text != original.text || order != int64(i+1) {
			t.Fatal("upgrade changed original identity/text/order", i, original, run, text, order, err)
		}
	}
	newID := seedPersonalHistoryTurn(t, pool, scope, c, stamp.Add(-time.Hour), "new server accepted order")
	var newOrder int64
	if err = pool.QueryRow(ctx, `SELECT history_order FROM personal_agent_turns WHERE id=$1`, newID).Scan(&newOrder); err != nil || newOrder <= int64(len(originals)) {
		t.Fatal("new conversation counter reused a legacy order", newOrder, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE personal_agent_turns SET history_order=history_order+1 WHERE id=$1`, newID); err == nil {
		t.Fatal("server ordering key was mutable")
	}
	newRun, explicitID := uuid.NewString(), uuid.NewString()
	if _, err = pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result) SELECT $1,workspace_id,project_id,actor_id,session_id,state,data,result FROM runtime_runs WHERE id=$2`, newRun, originals[0].run); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO personal_agent_turns(id,conversation_id,run_id,request,text,history_order) VALUES($1,$2,$3,'{}'::jsonb,'explicit client order is ignored',-999) RETURNING history_order`, explicitID, c, newRun).Scan(&newOrder); err != nil || newOrder <= int64(len(originals)) {
		t.Fatal("insert accepted client ordering key", newOrder, err)
	}
}
