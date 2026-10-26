package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
)

func TestRuntimeArchiveProductionWiringViewerPrivateMetadata(t *testing.T) {
	dsn := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "runtime_archive_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	store := &data.Store{Pool: pool}
	if err = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	owner, err := store.Setup(ctx, "runtime-archive-owner", "runtime-archive-test-password")
	if err != nil {
		t.Fatal(err)
	}
	files := &assets.Service{Store: store, Root: t.TempDir()}
	api := httpapi.New(store, files)
	t.Cleanup(api.Media.Close)
	// No process/dispatch lifecycle is started. This is the same configuration
	// called by configureRuntime, exercised below through outer cookie/CSRF,
	// StripPrefix and the real matched inner chi route, without fake contexts.
	svc := harness.NewService(pool, nil, nil)
	configureHarnessAccess(svc, store)
	api.Runtime = svc.Handler()
	call := func(method, path string, body any, session data.Session, bearer bool) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(raw))
		if session.Token != "" {
			r.AddCookie(&http.Cookie{Name: "orafo_session", Value: session.Token})
		}
		if session.CSRFToken != "" {
			r.Header.Set("X-CSRF-Token", session.CSRFToken)
		}
		r.Header.Set("Content-Type", "application/json")
		if bearer {
			r.Header.Set("Authorization", "Bearer invalid-test-only")
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	want := func(t *testing.T, w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("HTTP%d want%d %s", w.Code, status, w.Body.String())
		}
	}
	project, err := store.CreateProject(ctx, owner.Principal, "runtime archive private", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	target := uuid.NewString()
	raw, _ := json.Marshal(domain.Row{"id": target, "type": "note", "title": "private title", "content": "private content"})
	if _, err = store.Execute(ctx, owner.Principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: owner.Principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: owner.Principal.UserID}, Payload: raw}); err != nil {
		t.Fatal(err)
	}
	root := "/api/v1/runtime/node-conversations"
	thread := uuid.NewString()
	create := harness.CreateNodeConversationRequest{ID: thread, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target}
	want(t, call("POST", root, create, owner, false), 201)
	peer, err := store.Register(ctx, "runtime-archive-peer", "runtime-archive-test-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role)VALUES($1,$2,$3,'editor')`, uuid.NewString(), owner.Principal.WorkspaceID, peer.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	peer, err = store.LoginWorkspace(ctx, "runtime-archive-peer", "runtime-archive-test-password", owner.Principal.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	other := create
	other.ID = uuid.NewString()
	want(t, call("POST", root, other, peer, false), 201)
	if _, err = pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, owner.Principal.WorkspaceID, owner.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	path := root + "/" + thread + "/archive-operations"
	in := harness.NodeConversationArchiveRequest{OperationID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, ExpectedMetadataRevision: "1", Archived: true}
	t.Run("original-viewer-archive-and-restore", func(t *testing.T) {
		want(t, call("POST", path, in, owner, false), 200)
		want(t, call("GET", path+"/"+in.OperationID, nil, owner, false), 200)
		restore := in
		restore.OperationID = uuid.NewString()
		restore.ExpectedMetadataRevision = "2"
		restore.Archived = false
		want(t, call("POST", path, restore, owner, false), 200)
	})
	t.Run("other-author-thread", func(t *testing.T) {
		foreign := in
		foreign.OperationID = uuid.NewString()
		want(t, call("POST", root+"/"+other.ID+"/archive-operations", foreign, owner, false), 404)
	})
	t.Run("csrf-bearer-anonymous", func(t *testing.T) {
		missing := owner
		missing.CSRFToken = ""
		want(t, call("POST", path, in, missing, false), 403)
		want(t, call("POST", path, in, owner, true), 401)
		want(t, call("POST", path, in, data.Session{}, false), 401)
	})
	t.Run("adjacent-registered-write-routes", func(t *testing.T) {
		fresh := create
		fresh.ID = uuid.NewString()
		want(t, call("POST", root, fresh, owner, false), 403)
		notice := harness.NodeConversationNoticeRequest{ID: uuid.NewString(), BaseHead: "0", Instruction: "must not save", CreativeMode: "general", Notice: harness.NodeConversationNotice{Kind: "general_prerequisite", Text: "not a model call", Issues: []string{}}}
		want(t, call("POST", root+"/"+thread+"/notices", notice, owner, false), 403)
		run := harness.CreateCanvasAgentRunRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Instruction: "must not dispatch", Mode: "general", ThreadID: thread, BaseHead: "0"}
		want(t, call("POST", "/api/v1/runtime/canvas-agent/runs", run, owner, false), 403)
		// This is the existing GET-only operation route, not an archive POST.
		want(t, call("POST", path+"/extra", in, owner, false), 405)
	})
	t.Run("reviewer-same-private-exception-only", func(t *testing.T) {
		if _, err = pool.Exec(ctx, `UPDATE memberships SET role='reviewer' WHERE workspace_id=$1 AND user_id=$2`, owner.Principal.WorkspaceID, owner.Principal.UserID); err != nil {
			t.Fatal(err)
		}
		request := in
		request.OperationID = uuid.NewString()
		request.ExpectedMetadataRevision = "3"
		want(t, call("POST", path, request, owner, false), 200)
		fresh := create
		fresh.ID = uuid.NewString()
		want(t, call("POST", root, fresh, owner, false), 403)
	})
	t.Run("revoked-current-membership", func(t *testing.T) {
		if _, err = pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, owner.Principal.WorkspaceID, owner.Principal.UserID); err != nil {
			t.Fatal(err)
		}
		want(t, call("POST", path, in, owner, false), 401)
		want(t, call("GET", path+"/"+in.OperationID, nil, owner, false), 401)
	})
	for _, table := range []string{"runtime_runs", "runtime_attempts", "billing_holds", "provider_usage", "node_conversation_turns"} {
		var n int
		if err = pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Fatal(table, n, err)
		}
	}
	t.Log("production configureHarnessAccess + actual cookie/CSRF/StripPrefix/inner chi + MaxConns1; no loops, provider, Run/attempt/hold/usage/turn")
}
