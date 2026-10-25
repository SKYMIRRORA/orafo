package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func testRepository(t *testing.T) *Repository {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL to run isolated PostgreSQL contract tests")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "runtime_test_" + uuid.NewString()[:8]
	if _, e = admin.Exec(ctx, `CREATE SCHEMA `+schema); e != nil {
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
	sql, e := os.ReadFile(filepath.Join("..", "..", "migrations", "002_runtime.sql"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(ctx, string(sql)); e != nil {
		t.Fatal(e)
	}
	privacySQL, e := os.ReadFile(filepath.Join("..", "..", "migrations", "004_runtime_privacy.sql"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(ctx, string(privacySQL)); e != nil {
		t.Fatal(e)
	}
	authorSQL, e := os.ReadFile(filepath.Join("..", "..", "migrations", "005_runtime_authoring.sql"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(ctx, string(authorSQL)); e != nil {
		t.Fatal(e)
	}
	memorySQL, e := os.ReadFile(filepath.Join("..", "..", "migrations", "053_memory_retrieval.sql"))
	if e != nil {
		t.Fatal(e)
	}
	contextSQL, e := os.ReadFile(filepath.Join("..", "..", "migrations", "054_context_compaction.sql"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(ctx, string(contextSQL)); e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(ctx, string(memorySQL)); e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(ctx, `CREATE TABLE memberships(workspace_id text,user_id text,role text,disabled_at timestamptz);INSERT INTO memberships(workspace_id,user_id,role) VALUES('workspace-test','actor-test','owner')`); e != nil {
		t.Fatal(e)
	}
	// Runtime-only tests read the new global admission projection, with no
	// overrides. Full metadata writes, receipts and membership use the actual
	// 127 migration through productionFixture/data/httpapi PostgreSQL tests.
	if _, e = pool.Exec(ctx, `CREATE TABLE model_metadata(id text PRIMARY KEY,revision bigint NOT NULL,document jsonb NOT NULL)`); e != nil {
		t.Fatal(e)
	}
	// These legacy runtime-only fixtures intentionally have no UUID business
	// graph. Model the sole read used by the global Run-ID admission fence here;
	// proposal tests use productionFixture and the complete production migrations,
	// including 049 for film admissions. This fixture only supports the global
	// Run-ID existence checks for every registered adapter; it does not simulate
	// a film, story or character request or receipt.
	if _, e = pool.Exec(ctx, `CREATE TABLE runtime_text_revision_run_admissions(run_id text PRIMARY KEY); CREATE TABLE runtime_story_outline_run_admissions(run_id text PRIMARY KEY); CREATE TABLE runtime_film_run_admissions(run_id text PRIMARY KEY); CREATE TABLE runtime_run_admissions(run_id text PRIMARY KEY); CREATE TABLE character_method_media_admissions(run_id text PRIMARY KEY); CREATE TABLE story_method_media_admissions(run_id text PRIMARY KEY); CREATE TABLE product_visual_method_run_admissions(run_id text PRIMARY KEY); CREATE TABLE research_method_model_admissions(run_id text PRIMARY KEY)`); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { pool.Close(); _, _ = admin.Exec(ctx, `DROP SCHEMA `+schema+` CASCADE`); admin.Close() })
	return NewRepository(pool)
}
func testRun(t *testing.T, r *Repository) Run {
	t.Helper()
	// These repository tests omit the creative graph, but admission still reads
	// the real project lifecycle fields before reserving any provider work.
	if _, err := r.Pool.Exec(context.Background(), `CREATE TABLE IF NOT EXISTS projects(
id text PRIMARY KEY,workspace_id text NOT NULL,status text NOT NULL DEFAULT 'active',
paused_at timestamptz,pause_reason text NOT NULL DEFAULT '');
INSERT INTO projects(id,workspace_id) VALUES('project-test','workspace-test') ON CONFLICT(id) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: "workspace-test", ProjectID: "project-test", ActorID: "actor-test", AllowGeneration: true, AllowedTools: []string{"memory.search", "skill.load"}}, Goal: "MOCK test scoped draft", Modality: "text", Budget: Budget{MaxSteps: 3, MaxImages: 1, MaxOutputTokens: 100, MaxDurationSeconds: 300}}
	if e := r.Create(context.Background(), run); e != nil {
		t.Fatal(e)
	}
	got, e := r.Get(context.Background(), run.ID)
	if e != nil {
		t.Fatal(e)
	}
	return got
}
func TestPostgresReceiptsStopGuardAndTerminalCAS(t *testing.T) {
	r := testRepository(t)
	ctx := context.Background()
	run := testRun(t, r)
	if _, e := r.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	in := Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "pause", ExpectedPlanRevision: 1}
	first, e := r.AcceptInput(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	second, e := r.AcceptInput(ctx, in)
	if e != nil || first.MessageID != second.MessageID {
		t.Fatal("duplicate receipt did not converge", e)
	}
	if _, e = r.Transition(ctx, run.ID, Succeeded, ""); e == nil {
		t.Fatal("pending pause was overwritten by completion")
	}
	applied, e := r.ApplyInputs(ctx, run.ID)
	if e != nil || applied.Control != "pause" {
		t.Fatalf("pause apply failed %v %+v", e, applied)
	}
	receipt, e := r.Input(ctx, in.MessageID)
	if e != nil || receipt.Receipt != "applied" {
		t.Fatal("no durable applied receipt", e)
	}
	events, e := r.Events(ctx, run.ID, 0)
	if e != nil {
		t.Fatal(e)
	}
	for i, event := range events {
		if event.Seq != int64(i+1) {
			t.Fatal("event sequence is not monotonic")
		}
	}
	in.Text = "different"
	if _, e = r.AcceptInput(ctx, in); e == nil {
		t.Fatal("same message id accepted another payload")
	}
}

func TestPostgresDisabledAndReviewerCannotReserveProduction(t *testing.T) {
	repo := testRepository(t)
	ctx := context.Background()
	run := testRun(t, repo)
	run, err := repo.Transition(ctx, run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 100}}
	for _, update := range []string{`UPDATE memberships SET role='reviewer'`, `UPDATE memberships SET role='owner',disabled_at=now()`} {
		if _, err = repo.Pool.Exec(ctx, update); err != nil {
			t.Fatal(err)
		}
		if owned, e := repo.PrepareAttempt(ctx, run, attempt); e == nil || owned {
			t.Fatal("inactive/reviewer membership admitted provider operation", e)
		}
	}
	var reserved int
	if err = repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_budget WHERE run_id=$1`, run.ID).Scan(&reserved); err != nil || reserved != 0 {
		t.Fatal("denied principal reserved budget", err)
	}
}
func TestPostgresUnknownAttemptDoesNotCallProviderAgain(t *testing.T) {
	r := testRepository(t)
	ctx := context.Background()
	run := testRun(t, r)
	run, _ = r.Transition(ctx, run.ID, Running, "")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "MOCK SHOULD NOT BE CALLED"}}}})
	}))
	defer server.Close()
	request := gateway.Request{OperationID: run.ID + "-step-0001", Modality: "text", Count: 1, MaxOutputTokens: 100}
	attempt := Attempt{OperationID: request.OperationID, RunID: run.ID, Step: 1, Status: "dispatching", Request: request}
	if owned, e := r.PrepareAttempt(ctx, run, attempt); e != nil || !owned {
		t.Fatal(e)
	}
	a := Activities{Repo: r, Gateway: &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "test", APIKey: "test-only", AllowHTTP: true}, Client: server.Client()}, Authorize: func(context.Context, string, string, string) error { return nil }, SpoolRoot: t.TempDir()}
	out, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || out.Outcome != "unknown_outcome" || calls.Load() != 0 {
		t.Fatalf("unsafe recovery %+v %v requests %d", out, e, calls.Load())
	}
	var status string
	if e = r.Pool.QueryRow(ctx, `SELECT status FROM runtime_budget WHERE operation_id=$1`, attempt.OperationID).Scan(&status); e != nil || status != "pending_reconciliation" {
		t.Fatal("unknown reservation released", e, status)
	}
}
func TestPostgresFinalizationRetryReusesSpool(t *testing.T) {
	r := testRepository(t)
	ctx := context.Background()
	run := testRun(t, r)
	_, _ = r.Transition(ctx, run.ID, Running, "")
	var calls, sinks atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "MOCK durable candidate"}}}, "usage": map[string]int{"prompt_tokens": 2, "completion_tokens": 4}})
	}))
	defer server.Close()
	a := Activities{Repo: r, Gateway: &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "test", APIKey: "test-only", AllowHTTP: true}, Client: server.Client()}, Authorize: func(context.Context, string, string, string) error { return nil }, SpoolRoot: t.TempDir(), Sink: func(context.Context, Run, string, gateway.Artifact) (string, error) {
		if sinks.Add(1) == 1 {
			return "", &RuntimeError{"TEST_STORAGE_OFFLINE", "deliberate test failure"}
		}
		return "test:candidate", nil
	}}
	one, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || one.Outcome != "requires_input" {
		t.Fatalf("unexpected first outcome %+v %v", one, e)
	}
	two, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || two.Outcome != "completed" || calls.Load() != 1 || len(two.Result.ArtifactRefs) != 1 {
		t.Fatalf("unsafe finalization retry %+v %v calls %d", two, e, calls.Load())
	}
	time.Sleep(time.Millisecond)
	third, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || third.Outcome != "completed" || calls.Load() != 1 || sinks.Load() != 2 {
		t.Fatal("settled attempt performed side effects again")
	}
}
