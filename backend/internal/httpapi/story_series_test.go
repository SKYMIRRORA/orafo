package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStorySeriesHTTPThreeOriginalsPrivateReceiptAndOptionalBrowser(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "跨稿HTTP作者", "password": "local-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), UserID: domain.String(domain.DecodeRow(session["user"]), "id"), Role: "owner"}
	projects := []domain.Row{}
	for _, name := range []string{"跨稿第一集", "跨稿第二集", "跨稿第三集"} {
		projects = append(projects, asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": name, "kind": "narrative"}, cookie, csrf), 201))
	}
	root := projects[2]
	project, branch := domain.String(root, "id"), domain.String(root, "branchId")
	command := func(pr domain.Row, kind string, payload domain.Row, revisions map[string]int64, entities []string) domain.Command {
		raw, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: domain.String(pr, "id"), BranchID: domain.String(pr, "branchId"), Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: entities}, ExpectedRevisions: revisions, Payload: raw, CorrelationID: domain.ID()}
	}
	sources := []domain.StorySeriesSource{}
	membersForBrowser := []domain.Row{}
	for i, pr := range projects {
		entity, script := domain.ID(), domain.ID()
		run := func(kind string, payload domain.Row, revs map[string]int64) {
			t.Helper()
			c := command(pr, kind, payload, revs, []string{entity})
			asRow(t, request(api, "POST", "/api/v1/projects/"+c.ProjectID+"/commands", c, cookie, csrf), 200)
		}
		run("entity.create", domain.Row{"id": entity, "type": "script", "title": "分集原稿", "content": "", "properties": domain.Row{}}, nil)
		doc := domain.ParseScript([]string{"母亲当年来过。跨稿独占源正文。\n\n她看见封口纸包。", "她读到母亲的来信。\n\n她选择暂时保留秘密。", "她说出母亲来过的事实。\n\n她打开纸包解释了保留的原因。"}[i], false)
		run("script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": doc.Blocks, "scenes": doc.Scenes}, map[string]int64{entity: 1})
		if i == 0 {
			view, e := store.StoryState(ctx, p, domain.String(pr, "id"), domain.String(pr, "branchId"), script)
			if e != nil {
				t.Fatal(e)
			}
			anchor := func(n int) domain.ScriptAnchor {
				b := view.Document.Blocks[n]
				return domain.ScriptAnchor{SourceScriptID: script, SourceBranchID: domain.String(pr, "branchId"), BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: domain.ScriptHash(b.Text), ScriptRevision: view.Revision, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: domain.ScriptHash(b.Text)}
			}
			state := domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: domain.ID(), Claim: "母亲来过", Evidence: []domain.ScriptAnchor{anchor(0)}}}, Knowledge: []domain.StoryKnowledge{}, Obligations: []domain.StoryObligation{{ID: domain.ID(), Promise: "解释纸包", Setup: []domain.ScriptAnchor{anchor(1)}, PayoffPlan: "第三集", Payoff: []domain.ScriptAnchor{}, Disposition: "tracking", Reason: ""}}}
			run("script.story-state.save", domain.Row{"id": script, "state": state}, map[string]int64{script: 1})
		}
		q := url.Values{"branchId": {branch}, "sourceProjectId": {domain.String(pr, "id")}, "sourceBranchId": {domain.String(pr, "branchId")}, "entityId": {entity}, "scriptId": {script}, "memberId": {domain.ID()}}
		w := request(api, "GET", "/api/v1/projects/"+project+"/story-series/source?"+q.Encode(), nil, cookie, "")
		raw := asRow(t, w, 200)
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("source cache")
		}
		body, _ := json.Marshal(raw)
		var source domain.StorySeriesSource
		if json.Unmarshal(body, &source) != nil || source.Document == nil || source.Pin.ScriptID != script {
			t.Fatal("source DTO")
		}
		source.Pin.EpisodeOrder = i + 1
		sources = append(sources, source)
		blocks := []string{}
		for _, b := range source.Document.Blocks {
			blocks = append(blocks, b.ID)
		}
		membersForBrowser = append(membersForBrowser, domain.Row{"projectId": source.Pin.ProjectID, "branchId": source.Pin.BranchID, "entityId": entity, "scriptId": script, "blocks": blocks})
	}
	series := domain.StorySeries{SchemaVersion: 1, Title: "HTTP原命令核对", Members: []domain.StorySeriesMember{}, Subjects: []domain.StorySeriesSubject{}, Knowledge: []domain.StorySeriesKnowledge{}, Debts: []domain.StorySeriesDebt{}}
	for _, s := range sources {
		series.Members = append(series.Members, s.Pin)
	}
	id := domain.ID()
	save := command(root, domain.StorySeriesSaveCommand, domain.Row{"id": id, "document": series}, map[string]int64{id: 0}, []string{})
	asRow(t, request(api, "POST", "/api/v1/projects/"+project+"/commands", save, cookie, csrf), 200)
	if asRow(t, request(api, "POST", "/api/v1/projects/"+project+"/commands", save, cookie, csrf), 200)["replayed"] != true {
		t.Fatal("HTTP duplicate command")
	}
	base := "/api/v1/projects/" + project + "/story-series"
	asRow(t, request(api, "GET", base+"/"+id+"?branchId="+branch, nil, cookie, ""), 200)
	asRow(t, request(api, "GET", base+"/commands/"+save.CommandID+"?branchId="+branch, nil, cookie, ""), 200)
	asRow(t, request(api, "GET", base+"/"+id+"?branchId="+branch, nil, nil, ""), 401)
	if os.Getenv("ORAFO_STORY_SERIES_BROWSER_TEST") != "1" {
		return
	}
	directory := os.Getenv("ORAFO_STORY_SERIES_BROWSER_OUTPUT")
	if directory == "" {
		directory = t.TempDir()
	}
	if e := os.MkdirAll(directory, 0700); e != nil {
		t.Fatal(e)
	}
	runner, _ := filepath.Abs(filepath.Join("..", "..", "..", "e2e", "story-series-http.mjs"))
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
			t.Fatalf("series native browser: %v\n%s", e, out)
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
	title := "三集联合<核对>&保全"
	node(domain.Row{"action": "browser", "directory": directory, "baseURL": server.URL, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value}, "session": session, "scope": domain.Row{"projectId": project, "branchId": branch, "entityId": sources[2].Pin.EntityID}, "members": membersForBrowser, "title": title, "uniqueSourceText": "跨稿独占源正文"})
	list, e := store.StorySeriesList(ctx, p, project, branch, "")
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, item := range list.Items {
		if item.Title == title {
			view, e := store.StorySeries(ctx, p, project, branch, item.ID)
			if e != nil || view.Revision != 1 || len(view.Document.Members) != 3 || len(view.Document.Knowledge) != 1 || len(view.Document.Debts) != 1 || view.Projection.Knowledge[0].State != "needs_review" || view.Projection.Debts[0].State != "completed" {
				t.Fatal("actual UI save not persisted", e, view)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("browser did not create original series")
	}
	var runs, usage int
	if e = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM provider_usage)`).Scan(&runs, &usage); e != nil || runs != 0 || usage != 0 {
		t.Fatal("metadata UI created execution", runs, usage, e)
	}
}
