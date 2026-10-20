package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type promptFixture struct {
	a        *Activities
	s        *data.Store
	p        data.Principal
	project  domain.Project
	scope    Scope
	svc      *Service
	calls    atomic.Int32
	messages []string
	mu       sync.Mutex
}

func newPromptFixture(t *testing.T) *promptFixture {
	a, s, p, project, create := productionFixture(t)
	target := create("原稿")
	f := &promptFixture{a: a, s: s, p: p, project: project, scope: Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{target}, AllowGeneration: true}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		var body struct {
			Messages []gateway.Message `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		f.mu.Lock()
		f.messages = append(f.messages, body.Messages[0].Content)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"LOCAL HTTP MOCK candidate"}}],"usage":{"prompt_tokens":7,"completion_tokens":5}}`))
	}))
	t.Cleanup(server.Close)
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "mock-only", AllowHTTP: true}, Client: server.Client()}
	f.svc = NewService(s.Pool, nil, a.Gateway)
	f.svc.SetProjectAccess(func(ctx context.Context, ws, actor, project string) error {
		return s.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	})
	f.svc.SetAssetLoader(a.LoadAsset)
	f.svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		var role string
		e := s.Pool.QueryRow(r.Context(), `SELECT role FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL`, p.UserID, p.WorkspaceID).Scan(&role)
		if e != nil {
			return "", "", &RuntimeError{"UNAUTHORIZED", "session unavailable"}
		}
		if r.Method != "GET" && role != "owner" && role != "editor" {
			return "", "", &RuntimeError{"AUTH_REVOKED", "read only"}
		}
		return p.WorkspaceID, p.UserID, nil
	})
	return f
}
func (f *promptFixture) command(t *testing.T, c PromptCommand) PromptReceipt {
	t.Helper()
	out, e := f.a.Repo.ExecutePromptCommand(context.Background(), f.scope, c)
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func (f *promptFixture) compile(t *testing.T, p PromptDefinition) PromptPreview {
	t.Helper()
	out, e := f.svc.CompilePromptPreview(context.Background(), f.scope, PromptCompileRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.scope.ObjectIDs[0], Prompt: p, Goal: "保留原稿生成候选"})
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func (f *promptFixture) publish(t *testing.T, p PromptDefinition, head int64) PromptDefinition {
	t.Helper()
	id := p.ID
	if id == "" || id == "prompt" {
		id = uuid.NewString()
	}
	saved := f.command(t, PromptCommand{ID: uuid.NewString(), ProjectID: f.project.ID, DefinitionID: id, Kind: "draft.save", ExpectedHeadRevision: head, Prompt: &p})
	draft, e := f.a.Repo.Prompt(context.Background(), f.p.WorkspaceID, f.project.ID, id, saved.Revision)
	if e != nil {
		t.Fatal(e)
	}
	preview := f.compile(t, draft)
	if !preview.Ready {
		t.Fatal(preview.Diagnostics)
	}
	result := f.command(t, PromptCommand{ID: uuid.NewString(), ProjectID: f.project.ID, DefinitionID: id, Kind: "version.publish", ExpectedHeadRevision: saved.HeadRevision, Revision: saved.Revision, PreviewID: preview.ID})
	published, e := f.a.Repo.Prompt(context.Background(), f.p.WorkspaceID, f.project.ID, id, result.Revision)
	if e != nil {
		t.Fatal(e)
	}
	return published
}
func (f *promptFixture) http(method, path string, body any) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.svc.Handler().ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(marshal(body))))
	return w
}
func TestPromptAuthorPGVersionDefaultCASAndGETReceipts(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	p := f.publish(t, authorPromptFixture(), 0)
	if f.calls.Load() != 0 {
		t.Fatal("publishing called provider")
	}
	list, e := f.a.Repo.PromptRecords(ctx, f.p.WorkspaceID, f.project.ID)
	if e != nil || len(list) != 1 || list[0].DefaultRevision != nil || len(list[0].Versions) != 2 {
		t.Fatal(list, e)
	}
	command := PromptCommand{ID: uuid.NewString(), ProjectID: f.project.ID, DefinitionID: p.ID, Kind: "default.set", Revision: p.Version, ExpectedMetadataRevision: 1}
	var wg sync.WaitGroup
	results := make(chan PromptReceipt, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := f.a.Repo.ExecutePromptCommand(ctx, f.scope, command)
			results <- r
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	for r := range results {
		if r.MetadataRevision != 2 {
			t.Fatal(r)
		}
	}
	stale := command
	stale.ID = uuid.NewString()
	_, e = f.a.Repo.ExecutePromptCommand(ctx, f.scope, stale)
	referenceErrorCode(t, e, "PROMPT_DEFAULT_CONFLICT")
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	got := f.http("GET", "/prompt-authoring/commands/"+command.ID+"?projectId="+f.project.ID, nil)
	if got.Code != 200 {
		t.Fatal(got.Code, got.Body.String())
	}
	missing := f.http("GET", "/prompt-authoring/commands/"+uuid.NewString()+"?projectId="+f.project.ID, nil)
	if missing.Code != 404 {
		t.Fatal(missing.Code)
	}
	denied := f.http("POST", "/prompt-authoring/commands", stale)
	if denied.Code != 403 {
		t.Fatal(denied.Code)
	}
	if f.calls.Load() != 0 {
		t.Fatal("receipt query called provider")
	}
}
func TestPromptAuthorPGFrozenPreviewSourcesAndMissingZeroCalls(t *testing.T) {
	f := newPromptFixture(t)
	p := authorPromptFixture()
	delete(p.Bindings, "task.value")
	preview := f.compile(t, p)
	if preview.Ready || len(preview.Diagnostics) == 0 || f.calls.Load() != 0 {
		t.Fatal(preview)
	}
	p = authorPromptFixture()
	p.Variables[0].Type = "object-ref"
	p.Bindings["task.value"] = Binding{Value: map[string]any{"id": f.scope.ObjectIDs[0], "revision": float64(1), "field": "content"}}
	draft := f.command(t, PromptCommand{ID: uuid.NewString(), ProjectID: f.project.ID, DefinitionID: uuid.NewString(), Kind: "draft.save", Prompt: &p})
	p, e := f.a.Repo.Prompt(context.Background(), f.p.WorkspaceID, f.project.ID, draft.DefinitionID, draft.Revision)
	if e != nil {
		t.Fatal(e)
	}
	preview = f.compile(t, p)
	if !preview.Ready || !strings.Contains(preview.Render.Messages[0].Content, "原稿") {
		t.Fatal(preview.Diagnostics)
	}
	_, e = f.s.Execute(context.Background(), f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: f.scope.ObjectIDs}, ExpectedRevisions: map[string]int64{f.scope.ObjectIDs[0]: 1}, Payload: marshal(domain.Row{"id": f.scope.ObjectIDs[0], "content": "另一个客户端的新稿"})})
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.a.Repo.ExecutePromptCommand(context.Background(), f.scope, PromptCommand{ID: uuid.NewString(), ProjectID: f.project.ID, DefinitionID: p.ID, Kind: "version.publish", ExpectedHeadRevision: p.Version, Revision: p.Version, PreviewID: preview.ID})
	referenceErrorCode(t, e, "PROMPT_SOURCE_CONFLICT")
	old, e := f.a.Repo.PromptPreview(context.Background(), f.p.WorkspaceID, f.project.ID, preview.ID)
	if e != nil || old.Render.Hash != preview.Render.Hash || strings.Contains(old.Render.Messages[0].Content, "新稿") {
		t.Fatal("frozen snapshot mutated", e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("compile used provider")
	}
}
func TestPromptAuthorPGDefaultRollbackKeepsAcceptedVersion(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	p := f.publish(t, authorPromptFixture(), 0)
	var nextDraft PromptDefinition
	_ = json.Unmarshal(marshal(p), &nextDraft)
	nextDraft.Bindings["task.value"] = Binding{Value: "新方向"}
	next := f.publish(t, nextDraft, p.Version)
	set := f.command(t, PromptCommand{ID: uuid.NewString(), ProjectID: f.project.ID, DefinitionID: p.ID, Kind: "default.set", Revision: next.Version, ExpectedMetadataRevision: 1})
	makeRun := func(p PromptDefinition, meta int64) Run {
		preview := f.compile(t, p)
		if !preview.Ready {
			t.Fatal(preview.Diagnostics)
		}
		rev := p.Version
		in := CreateRunRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.scope.ObjectIDs[0], Goal: preview.Goal, Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 100, MaxDurationSeconds: 300}, PromptSelection: &PromptSelection{DefinitionID: p.ID, Policy: "default", ExpectedDefaultRevision: &rev, ExpectedMetadataRevision: meta}, PromptPreviewID: preview.ID}
		response := f.http("POST", "/runs", in)
		if response.Code != 202 {
			t.Fatal(response.Code, response.Body.String())
		}
		var run Run
		if e := json.Unmarshal(response.Body.Bytes(), &run); e != nil {
			t.Fatal(e)
		}
		return run
	}
	newer := makeRun(next, set.MetadataRevision)
	rollback := f.command(t, PromptCommand{ID: uuid.NewString(), ProjectID: f.project.ID, DefinitionID: p.ID, Kind: "default.set", Revision: p.Version, ExpectedMetadataRevision: set.MetadataRevision, ExpectedDefaultRevision: set.DefaultRevision})
	older := makeRun(p, rollback.MetadataRevision)
	// Recreate the repository/activities handle before dispatch: accepted inputs
	// live in PostgreSQL, not a process-local default cache.
	f.a.Repo = NewRepository(f.s.Pool)
	for _, run := range []Run{newer, older} {
		if _, e := f.a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
			t.Fatal(e)
		}
		result, e := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if e != nil || result.Outcome != "completed" {
			t.Fatal(result, e)
		}
	}
	if f.calls.Load() != 2 || len(f.messages) != 2 || !strings.Contains(f.messages[0], "新方向") || !strings.Contains(f.messages[1], "你好🌅") {
		t.Fatal(f.calls.Load(), f.messages)
	}
	got, e := f.a.Repo.Get(ctx, newer.ID)
	if e != nil || got.FrozenPrompt.ResolvedRevision != next.Version {
		t.Fatal(got, e)
	}
	var selected int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1 AND selected`, f.project.ID).Scan(&selected); e != nil || selected != 0 {
		t.Fatal("candidate auto-adopted", e)
	}
}
