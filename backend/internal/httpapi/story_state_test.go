package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStoryStateHTTPNativeDTOAndOptionalBrowser(t *testing.T) {
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "故事状态HTTP验收", "password": "local-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	pr := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "三集原创虚构测试", "kind": "blank"}, cookie, csrf), 201)
	pid, branch := domain.String(pr, "id"), domain.String(pr, "branchId")
	entity, script := domain.ID(), domain.ID()
	run := func(kind string, payload domain.Row, revs map[string]int64) {
		t.Helper()
		raw, _ := json.Marshal(payload)
		c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: kind, WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), ProjectID: pid, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: domain.String(domain.DecodeRow(session["user"]), "id")}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: revs, Payload: raw}
		asRow(t, request(api, "POST", "/api/v1/projects/"+pid+"/commands", c, cookie, csrf), 200)
	}
	run("entity.create", domain.Row{"id": entity, "type": "script", "title": "三集", "content": "", "properties": domain.Row{}}, nil)
	d := domain.ParseScript("第一集：她先说出了秘密。\n\n第二集：她才读到母亲的来信。\n\n第三集：她决定自己面对过去。", false)
	run("script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": d.Blocks, "scenes": d.Scenes}, map[string]int64{entity: 1})
	path := "/api/v1/projects/" + pid + "/scripts/" + script + "/story-state?branchId=" + branch
	w := request(api, "GET", path, nil, cookie, "")
	view := asRow(t, w, 200)
	if w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("private script cache")
	}
	if domain.String(view, "entityId") != entity || len(domain.DecodeRow(view["projection"])["issues"].([]any)) != 0 {
		t.Fatal(view)
	}
	asRow(t, request(api, "GET", path, nil, nil, ""), 401)
	if os.Getenv("ORAFO_STORY_STATE_BROWSER_TEST") != "1" {
		return
	}
	directory := os.Getenv("ORAFO_STORY_STATE_BROWSER_OUTPUT")
	if directory == "" {
		directory = t.TempDir()
	}
	if e := os.MkdirAll(directory, 0700); e != nil {
		t.Fatal(e)
	}
	runner, _ := filepath.Abs(filepath.Join("..", "..", "..", "e2e", "story-state-http.mjs"))
	node := func(v domain.Row) {
		t.Helper()
		raw, _ := json.Marshal(v)
		cmd := exec.Command("node", runner)
		cmd.Stdin = bytes.NewReader(raw)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("browser native contract: %v\n%s", e, out)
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
	blocks := []string{}
	for _, b := range d.Blocks {
		blocks = append(blocks, b.ID)
	}
	node(domain.Row{"action": "browser", "directory": directory, "baseURL": server.URL, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value}, "session": session, "scope": domain.Row{"projectId": pid, "branchId": branch, "entityId": entity}, "blocks": blocks})
	p := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	saved, e := store.StoryState(context.Background(), p, pid, branch, script)
	if e != nil {
		t.Fatal(e)
	}
	if saved.Revision != 2 || len(saved.Document.StoryState.Facts) != 1 || len(saved.Document.StoryState.Knowledge) != 1 || len(saved.Projection.Issues) != 1 || saved.Projection.Issues[0].Code != "knowledge_before_learning" {
		t.Fatalf("native browser save did not reach original DB: %+v", saved)
	}
}
