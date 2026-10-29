package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestMethodReuseCenterHTTPOriginalProofAndOptionalBrowser(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "方法复用HTTP作者", "password": "owned-method-reuse-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), UserID: domain.String(domain.DecodeRow(session["user"]), "id"), Role: "owner"}
	project, e := store.CreateProject(ctx, p, "方法固定版本实际管理", "narrative", "")
	if e != nil {
		t.Fatal(e)
	}
	calls := atomic.Int32{}
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "No supplier call allowed for method management", 500)
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL, Model: "method-http-loopback-only", APIKey: "synthetic-only", AllowHTTP: true}, Client: supplier.Client()}
	svc := harness.NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		who, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "login required")
		}
		return who.WorkspaceID, who.UserID, nil
	})
	svc.SetProjectAccess(func(c context.Context, ws, actor, pr string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, pr)
	})
	api.Runtime = svc.Handler()
	api.DomainMethods = svc
	api.Gateway = g
	skill := harness.BuiltinSkills()[0]
	skill.ID = "project.http-method-reuse-proof"
	skill.Title = "HTTP项目方法固定版本"
	for i, version := range []string{"1.0.0", "1.0.1"} {
		skill.Version = version
		skill.Instructions = "原方法明确说明，不执行。"
		if i == 1 {
			skill.Instructions = "新版明确说明，保持原Run及旧版本。"
		}
		if _, e = svc.Repo.SaveSkill(ctx, p.WorkspaceID, project.ID, p.UserID, skill, g); e != nil {
			t.Fatal(e)
		}
	}
	scope := harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, ActorID: p.UserID}
	install := domain.ID()
	preview, e := svc.Repo.MethodInstallPreview(ctx, scope, "install.add", install, skill.ID+"@1.0.0", g)
	if e != nil {
		t.Fatal(e)
	}
	command := harness.MethodInstallCommand{ID: domain.ID(), ProjectID: project.ID, InstallID: install, Kind: "install.add", TargetRef: preview.TargetRef, ExpectedRevision: preview.ExpectedRevision, PreviewDigest: preview.Digest}
	rr := request(api, "POST", "/api/v1/runtime/method-installs/commands", command, cookie, csrf)
	asRow(t, rr, 200)
	original := request(api, "GET", "/api/v1/runtime/method-installs/commands/"+command.ID+"?projectId="+project.ID, nil, cookie, "")
	asRow(t, original, 200)
	var receipt harness.MethodInstallReceipt
	if e = json.Unmarshal(original.Body.Bytes(), &receipt); e != nil || receipt.RequestProof == nil || receipt.RequestProof.Request != command {
		t.Fatal(receipt, e)
	}
	// The browser uses a separate clean install scope; ordinary direct source
	// readback above must not silently attach or enable another project.
	browserProject, e := store.CreateProject(ctx, p, "方法界面独立工程", "narrative", "")
	if e != nil {
		t.Fatal(e)
	}
	skill.ID = "project.http-method-reuse"
	for _, version := range []string{"1.0.0", "1.0.1"} {
		skill.Version = version
		skill.Instructions = "版本 " + version + " 的原方法，未运行"
		if _, e = svc.Repo.SaveSkill(ctx, p.WorkspaceID, browserProject.ID, p.UserID, skill, g); e != nil {
			t.Fatal(e)
		}
	}
	if os.Getenv("ORAFO_METHOD_REUSE_BROWSER_TEST") != "1" {
		return
	}
	directory := os.Getenv("ORAFO_METHOD_REUSE_BROWSER_OUTPUT")
	if directory == "" {
		directory = t.TempDir()
	}
	if e = os.MkdirAll(directory, 0700); e != nil {
		t.Fatal(e)
	}
	runner, _ := filepath.Abs(filepath.Join("..", "..", "..", "e2e", "method-reuse-http.mjs"))
	node := func(input domain.Row) {
		t.Helper()
		raw, _ := json.Marshal(input)
		nodeCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
		defer cancel()
		cmd := exec.CommandContext(nodeCtx, "node", runner)
		cmd.WaitDelay = 5 * time.Second
		cmd.Stdin = bytes.NewReader(raw)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("method reuse browser: %v\n%s", e, out)
		}
		t.Log(string(out))
	}
	node(domain.Row{"action": "build", "directory": directory})
	mux := http.NewServeMux()
	mux.Handle("/api/v1/", api)
	mux.Handle("/", http.FileServer(http.Dir(directory)))
	server := httptest.NewServer(mux)
	defer server.Close()
	api.AllowedOrigins[server.URL] = true
	node(domain.Row{"action": "browser", "directory": directory, "baseURL": server.URL, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value}, "session": session, "projectId": browserProject.ID, "projectSkillId": skill.ID})
	var status, selected string
	var revision int64
	if e = store.Pool.QueryRow(ctx, `SELECT status,selected_version,revision FROM runtime_skill_installs WHERE workspace_id=$1 AND project_id=$2 AND skill_id=$3`, p.WorkspaceID, browserProject.ID, skill.ID).Scan(&status, &selected, &revision); e != nil || status != "removed" || selected != "1.0.1" || revision != 5 {
		t.Fatal(status, selected, revision, e)
	}
	if calls.Load() != 0 {
		t.Fatal("UI method management sent a model call", calls.Load())
	}
	var runs int
	if e = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 0 {
		t.Fatal(runs, e)
	}
}
