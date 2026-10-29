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

func TestSkillAuthoringHTTPFixedVersionProofStatusCopyAndOptionalBrowser(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "固定方法作者HTTP", "password": "owned-author-version-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), UserID: domain.String(domain.DecodeRow(session["user"]), "id"), Role: "owner"}
	source, e := store.CreateProject(ctx, p, "方法原来源工程", "narrative", "")
	if e != nil {
		t.Fatal(e)
	}
	target, e := store.CreateProject(ctx, p, "新固定方法目标工程", "narrative", "")
	if e != nil {
		t.Fatal(e)
	}
	calls := atomic.Int32{}
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "No model calls allowed in authoring", 500)
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL, Model: "authoring-loopback-only", APIKey: "synthetic-only", AllowHTTP: true}, Client: supplier.Client()}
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
	sourceSkill := harness.BuiltinSkills()[0]
	sourceSkill.ID = "project.source-" + domain.ID()
	sourceSkill.Title = "固定原方法来源"
	sourceSkill.Instructions = "独占来源方法说明，只复制已明确授权的定义，不自动写入本机草稿"
	if _, e = svc.Repo.SaveSkill(ctx, p.WorkspaceID, source.ID, p.UserID, sourceSkill, g); e != nil {
		t.Fatal(e)
	}
	c := harness.SkillAuthoringOperation{SchemaVersion: 1, OperationID: domain.ID(), WorkspaceID: p.WorkspaceID, ProjectID: target.ID, ActorID: p.UserID, Kind: "version.save", Save: &harness.SkillAuthoringSave{ExpectedAbsent: true, Skill: sourceSkill}}
	c.Save.Skill.ID = "project.http-proof-" + domain.ID()
	c.Save.Skill.Title = "新固定版本HTTP证明"
	preview := request(api, "POST", "/api/v1/runtime/skill-authoring/preview", c, cookie, csrf)
	asRow(t, preview, 200)
	var view harness.SkillAuthoringPreview
	if e = json.Unmarshal(preview.Body.Bytes(), &view); e != nil {
		t.Fatal(e)
	}
	c.PreviewDigest = view.Digest
	asRow(t, request(api, "POST", "/api/v1/runtime/skill-authoring/operations", c, cookie, csrf), 200)
	original := request(api, "GET", "/api/v1/runtime/skill-authoring/operations/"+c.OperationID+"?projectId="+target.ID, nil, cookie, "")
	asRow(t, original, 200)
	var receipt harness.SkillAuthoringReceipt
	if e = json.Unmarshal(original.Body.Bytes(), &receipt); e != nil || receipt.Request.OperationID != c.OperationID || data.Hash(receipt.CanonicalRequest) != receipt.RequestHash {
		t.Fatal(receipt, e)
	}
	asRow(t, request(api, "GET", "/api/v1/runtime/skill-authoring/operations/"+c.OperationID+"?projectId="+target.ID, nil, nil, ""), 401)
	if os.Getenv("ORAFO_SKILL_AUTHOR_BROWSER_TEST") != "1" {
		return
	}
	directory := os.Getenv("ORAFO_SKILL_AUTHOR_BROWSER_OUTPUT")
	if directory == "" {
		directory = t.TempDir()
	}
	if e = os.MkdirAll(directory, 0700); e != nil {
		t.Fatal(e)
	}
	runner, _ := filepath.Abs(filepath.Join("..", "..", "..", "e2e", "skill-authoring-http.mjs"))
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
			t.Fatalf("skill author browser: %v\n%s", e, out)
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
	newID, copyID := "project.http-author-"+domain.ID(), "project.http-copy-"+domain.ID()
	node(domain.Row{"action": "browser", "directory": directory, "baseURL": server.URL, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value}, "session": session, "projectId": target.ID, "sourceProjectId": source.ID, "sourceSkillId": sourceSkill.ID, "newSkillId": newID, "copySkillId": copyID, "uniqueSourceText": sourceSkill.Instructions})
	var status string
	if e = store.Pool.QueryRow(ctx, `SELECT status FROM runtime_skill_versions WHERE id=$1 AND version='1.0.0' AND project_id=$2`, newID, target.ID).Scan(&status); e != nil || status != "revoked" {
		t.Fatal(status, e)
	}
	var raw []byte
	if e = store.Pool.QueryRow(ctx, `SELECT definition FROM runtime_skill_versions WHERE id=$1 AND version='2.0.0' AND project_id=$2`, copyID, target.ID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var copied harness.Skill
	if json.Unmarshal(raw, &copied) != nil || copied.Instructions != sourceSkill.Instructions || copied.ID != copyID || copied.Status != "draft" {
		t.Fatal(copied)
	}
	for _, table := range []string{"runtime_runs", "runtime_skill_installs"} {
		var n int
		if e = store.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); e != nil || n != 0 {
			t.Fatal(table, n, e)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("authoring called provider", calls.Load())
	}
}
