package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
)

type diagnosticsCookieFixture struct {
	api   *httpapi.Server
	store *data.Store
	owner data.Session
	run   harness.Run
	path  string
}

func diagnosticsCookiePG(t *testing.T) diagnosticsCookieFixture {
	t.Helper()
	dsn := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("owned isolated PostgreSQL required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "diagnostics_cookie_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	// One connection belongs to the controlled table lock, one to the actual
	// readonly resolver; the remaining connections perform the authority change.
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); _, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	store := &data.Store{Pool: pool}
	if err = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	owner, err := store.Setup(ctx, "diagnostics-owner", "diagnostics-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.CreateProject(ctx, owner.Principal, "private diagnostics", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORAFO_DEVELOPER_USER_IDS", owner.Principal.UserID)
	files := &assets.Service{Store: store, Root: t.TempDir()}
	api := httpapi.New(store, files)
	t.Cleanup(api.Media.Close)
	svc := harness.NewService(pool, nil, nil)
	// These are the actual production wiring functions. The outer Server
	// authenticates a real database cookie; no identity/developer stub is used.
	configureHarnessAccess(svc, store)
	configureRunDiagnosticsAccess(svc, api)
	api.Runtime = svc.Handler()
	run := harness.Run{ID: uuid.NewString(), SessionID: uuid.NewString(), State: harness.Queued, Scope: harness.Scope{WorkspaceID: owner.Principal.WorkspaceID, ActorID: owner.Principal.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{}}, Goal: "PRIVATE COOKIE DIAGNOSTIC GOAL", Modality: "text", Mode: "discuss", Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 64, MaxDurationSeconds: 60}}
	if err = svc.Repo.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	run, err = svc.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return diagnosticsCookieFixture{api, store, owner, run, "/api/v1/runtime/runs/" + run.ID + "/diagnostics?projectId=" + project.ID + "&branchId=" + project.BranchID}
}

func (f diagnosticsCookieFixture) request(method, path, token, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if token != "" {
		r.AddCookie(&http.Cookie{Name: "orafo_session", Value: token})
	}
	if csrf != "" {
		r.Header.Set("X-CSRF-Token", csrf)
	}
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	return w
}

func (f diagnosticsCookieFixture) fingerprint(t *testing.T) string {
	t.Helper()
	var value string
	if err := f.store.Pool.QueryRow(context.Background(), `SELECT md5(concat((SELECT string_agg(to_jsonb(t)::text,'' ORDER BY id) FROM runtime_runs t),(SELECT string_agg(to_jsonb(t)::text,'' ORDER BY operation_id) FROM runtime_attempts t),(SELECT string_agg(to_jsonb(t)::text,'' ORDER BY event_id) FROM runtime_events t),(SELECT string_agg(to_jsonb(t)::text,'' ORDER BY operation_id) FROM runtime_budget t),(SELECT string_agg(to_jsonb(t)::text,'' ORDER BY id) FROM billing_holds t),(SELECT string_agg(to_jsonb(t)::text,'' ORDER BY id) FROM billing_grants t)))`).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestRunDiagnosticsFreshCookiePGPositiveAndBearerDenied(t *testing.T) {
	f := diagnosticsCookiePG(t)
	before := f.fingerprint(t)
	if w := f.request("GET", f.path, f.owner.Token, ""); w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(w.Body.String(), "PRIVATE COOKIE") {
		t.Fatal("real developer cookie read failed", w.Code, w.Body.String())
	}
	ctx := context.Background()
	singleCfg := f.store.Pool.Config().Copy()
	singleCfg.MaxConns = 1
	singlePool, err := pgxpool.NewWithConfig(ctx, singleCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer singlePool.Close()
	singleStore := &data.Store{Pool: singlePool}
	singleAPI := httpapi.New(singleStore, &assets.Service{Store: singleStore, Root: t.TempDir()})
	defer singleAPI.Media.Close()
	singleService := harness.NewService(singlePool, nil, nil)
	configureHarnessAccess(singleService, singleStore)
	configureRunDiagnosticsAccess(singleService, singleAPI)
	singleAPI.Runtime = singleService.Handler()
	singleContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	singleRequest := httptest.NewRequest("GET", f.path, nil).WithContext(singleContext)
	singleRequest.AddCookie(&http.Cookie{Name: "orafo_session", Value: f.owner.Token})
	singleResponse := httptest.NewRecorder()
	singleAPI.ServeHTTP(singleResponse, singleRequest)
	if singleResponse.Code != 200 {
		t.Fatal("fresh-cookie route borrowed another connection while Repo held one", singleResponse.Code, singleResponse.Body.String())
	}
	for _, scope := range []string{"read", "write"} {
		token := "diagnostics-valid-bearer-" + scope
		if _, err := f.store.Pool.Exec(ctx, `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,'diagnostics fixture',$4,$5,now()+interval '1 day')`, domain.ID(), f.owner.Principal.UserID, f.owner.Principal.WorkspaceID, data.Hash(token), scope); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", f.path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, r)
		if w.Code != 403 || strings.Contains(w.Body.String(), f.run.ID) {
			t.Fatal("valid bearer substituted a developer browser cookie", w.Code)
		}
	}
	other, err := f.store.Register(ctx, "diagnostics-other", "diagnostics-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request("GET", f.path, other.Token, ""); w.Code != 403 {
		t.Fatal("non-developer cookie read metadata", w.Code)
	}
	if _, err = f.store.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'editor')`, domain.ID(), f.owner.Principal.UserID, other.Principal.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	// The real switch endpoint creates another cookie and intentionally leaves
	// the old cookie valid. Do not pretend this is server-side old-session revoke.
	switched := f.request("POST", "/api/v1/workspaces/"+other.Principal.WorkspaceID+"/switch", f.owner.Token, f.owner.CSRFToken)
	if switched.Code != 200 {
		t.Fatal("real workspace switch failed", switched.Code)
	}
	newToken := ""
	for _, cookie := range switched.Result().Cookies() {
		if cookie.Name == "orafo_session" {
			newToken = cookie.Value
		}
	}
	if newToken == "" || newToken == f.owner.Token {
		t.Fatal("switch did not create a distinct browser cookie")
	}
	if w := f.request("GET", f.path, newToken, ""); w.Code != 404 || strings.Contains(w.Body.String(), f.run.ID) {
		t.Fatal("new workspace cookie read the original workspace Run", w.Code, w.Body.String())
	}
	if w := f.request("GET", f.path, f.owner.Token, ""); w.Code != 200 {
		t.Fatal("original still-valid cookie lost its original scope", w.Code)
	}
	if after := f.fingerprint(t); before != after {
		t.Fatal("diagnostic reads changed original execution or ledger")
	}
}

func (f diagnosticsCookieFixture) blockedRead(t *testing.T) (pgx.Tx, <-chan *httptest.ResponseRecorder) {
	t.Helper()
	ctx := context.Background()
	lock, err := f.store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Rollback(ctx) })
	if _, err = lock.Exec(ctx, `LOCK TABLE runtime_attempts IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- f.request("GET", f.path, f.owner.Token, "") }()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var waiting bool
		if err = f.store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE relation='runtime_attempts'::regclass AND NOT granted)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return lock, done
		}
		select {
		case early := <-done:
			t.Fatalf("diagnostics returned before the real Repo read barrier: HTTP %d", early.Code)
		case <-deadline.C:
			t.Fatal("real Repo did not reach the controlled read barrier")
		case <-tick.C:
		}
	}
}

func TestRunDiagnosticsFreshCookiePGLogoutDuringRead(t *testing.T) {
	f := diagnosticsCookiePG(t)
	before := f.fingerprint(t)
	lock, done := f.blockedRead(t)
	// Exercise the actual cookie/CSRF logout endpoint while the original
	// authenticated request is waiting inside its real readonly Repo query.
	if w := f.request("POST", "/api/v1/auth/logout", f.owner.Token, f.owner.CSRFToken); w.Code != 200 {
		t.Fatal("actual logout failed", w.Code)
	}
	if err := lock.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case w := <-done:
		if w.Code != 403 || strings.Contains(w.Body.String(), f.run.ID) || strings.Contains(w.Body.String(), "attempts") {
			t.Fatal("revoked cookie received private diagnostics", w.Code, w.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("diagnostic response did not finish after releasing the read barrier")
	}
	if before != f.fingerprint(t) {
		t.Fatal("revoked diagnostic read changed execution or ledger")
	}
}

func TestRunDiagnosticsFreshCookiePGStoredScopeChangedDuringRead(t *testing.T) {
	f := diagnosticsCookiePG(t)
	ctx := context.Background()
	other, err := f.store.Register(ctx, "diagnostics-other", "diagnostics-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.store.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'editor')`, domain.ID(), f.owner.Principal.UserID, other.Principal.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	before := f.fingerprint(t)
	lock, done := f.blockedRead(t)
	// This is an explicit stored-session rebind fixture, not the real switch
	// endpoint (whose distinct-cookie behavior is covered by the positive test).
	if _, err = f.store.Pool.Exec(ctx, `UPDATE auth_sessions SET workspace_id=$1 WHERE token_hash=$2`, other.Principal.WorkspaceID, data.Hash(f.owner.Token)); err != nil {
		t.Fatal(err)
	}
	if err = lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case w := <-done:
		if w.Code != 403 || strings.Contains(w.Body.String(), f.run.ID) {
			t.Fatal("rebound stored scope received original diagnostics", w.Code, w.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("diagnostic response did not finish after releasing the read barrier")
	}
	if before != f.fingerprint(t) {
		t.Fatal("scope-rebound read changed execution or ledger")
	}
}
