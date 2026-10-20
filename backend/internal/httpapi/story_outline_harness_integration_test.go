package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
)

// This fixture exercises the real Harness store and data capability in one
// authenticated HTTP server. Its only model endpoint is this test's loopback.
func TestStoryOutlineHarnessHTTPApplyAndUndoSameOriginalProposal(t *testing.T) {
	ctx := context.Background()
	f := newAssetSearchHTTPFixture(t)
	svc := harness.NewService(f.store.Pool, nil, nil)
	svc.Repo.ConfigureStoryOutlineStore()
	auth := func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", &harness.RuntimeError{Code: "UNAUTHORIZED"}
		}
		return p.WorkspaceID, p.UserID, nil
	}
	access := func(ctx context.Context, ws, actor, project string) error {
		return f.store.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	svc.SetAuthorize(auth)
	svc.SetProjectAccess(access)
	svc.SetStoryOutlineReauthenticate(func(r *http.Request, edit bool) (string, string, error) {
		prior, ok := Principal(r)
		s, has := Session(r)
		if !ok || !has {
			return "", "", &harness.RuntimeError{Code: "UNAUTHORIZED"}
		}
		fresh, e := f.store.Authenticate(r.Context(), s.Token, false)
		if e != nil {
			return "", "", e
		}
		p := fresh.Principal
		if p.UserID != prior.UserID || p.WorkspaceID != prior.WorkspaceID || (edit && !data.CanEdit(p)) {
			return "", "", &harness.RuntimeError{Code: "AUTH_REVOKED"}
		}
		return p.WorkspaceID, p.UserID, nil
	})
	f.api.Runtime = svc.Handler()
	f.api.StoryOutlineResolver = svc.Repo.ResolveStoryOutlineProposal
	server := httptest.NewServer(f.api)
	defer server.Close()
	save := func(name string, b []byte) {
		if root := os.Getenv("ORAFO_STORY_EVIDENCE"); root != "" {
			d := filepath.Join(root, t.Name())
			if e := os.MkdirAll(d, 0755); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(d, name+".json"), b, 0644); e != nil {
				t.Fatal(e)
			}
		}
	}
	call := func(name, method, path string, body any, status int) []byte {
		t.Helper()
		var reader io.Reader
		if body != nil {
			raw, e := json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
			reader = bytes.NewReader(raw)
		}
		q, e := http.NewRequest(method, server.URL+path, reader)
		if e != nil {
			t.Fatal(e)
		}
		q.AddCookie(f.cookie)
		q.Header.Set("Content-Type", "application/json")
		if method != "GET" {
			q.Header.Set("X-CSRF-Token", f.csrf)
		}
		r, e := server.Client().Do(q)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		raw, e := io.ReadAll(r.Body)
		if e != nil {
			t.Fatal(e)
		}
		if r.StatusCode != status {
			t.Fatalf("%s HTTP %d: %s", name, r.StatusCode, raw)
		}
		save(name, raw)
		return raw
	}
	prefix := "/api/v1/projects/" + f.project.ID
	runtime := "/api/v1/runtime"
	var current harness.StoryOutlineContext
	if e := json.Unmarshal(call("context", "GET", runtime+"/projects/"+f.project.ID+"/branches/"+f.project.BranchID+"/story-outline-context", nil, 200), &current); e != nil {
		t.Fatal(e)
	}
	in := harness.CreateStoryOutlineRunRequest{SchemaVersion: 1, RunID: domain.ID(), SessionID: domain.ID(), BranchID: f.project.BranchID, Idea: "旧钟在她回家时重新响起。", BriefID: current.Brief.BriefID, BriefRevision: current.Brief.Revision, BriefDigest: current.BriefDigest, Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 4096, MaxDurationSeconds: 120}}
	var created struct {
		Run       harness.Run                      `json:"run"`
		Admission harness.StoryOutlineRunAdmission `json:"admission"`
	}
	if e := json.Unmarshal(call("created", "POST", runtime+"/projects/"+f.project.ID+"/story-outline-runs", in, 202), &created); e != nil {
		t.Fatal(e)
	}
	if created.Admission.State != "accepted" || created.Run.ID != in.RunID {
		t.Fatal("create identity")
	}
	suggestion := domain.StoryOutlineSuggestion{SchemaVersion: 1, Title: "钟声", Synopsis: "女儿推门时，父亲修好了旧钟。", Scenes: []domain.StoryOutlineScene{{LocalKey: "s1", Heading: "内景 钟表铺 黄昏", ActionKey: "a1", Action: "门铃响，父亲抬起头。"}}, Shots: []domain.StoryOutlineShot{{LocalKey: "sh1", SceneKey: "s1", SourceKey: "a1", Title: "门铃", Description: "手推开门，铃声打断寂静。", DurationSeconds: 6.5}}, Assumptions: []string{"父女关系为创作假设。"}}
	raw, _ := json.Marshal(suggestion)
	tool := gateway.ToolCall{ID: "call_original_story_integration", Type: "function"}
	tool.Function.Name = "story_outline_preview"
	tool.Function.Arguments = string(raw)
	var paid atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paid.Add(1)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-only", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []gateway.ToolCall{tool}}, "finish_reason": "tool_calls"}}, "usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 33}})
	}))
	defer model.Close()
	a := &harness.Activities{Repo: svc.Repo, Gateway: &gateway.Gateway{Text: gateway.Channel{Endpoint: model.URL, Model: "mock-only", APIKey: "synthetic", AllowHTTP: true}, Client: model.Client()}, Authorize: access, SpoolRoot: t.TempDir()}
	if _, e := svc.Repo.Transition(ctx, in.RunID, harness.Running, ""); e != nil {
		t.Fatal(e)
	}
	step, e := a.ExecuteStep(ctx, harness.StepInput{RunID: in.RunID, Step: 1})
	if e != nil || step.Outcome != "requires_input" {
		t.Fatal(step, e)
	}
	if _, e = a.SetState(ctx, harness.StateChange{RunID: in.RunID, State: harness.WaitingInput, Reason: step.Reason}); e != nil {
		t.Fatal(e)
	}
	var before int
	if e = f.store.Pool.QueryRow(ctx, "SELECT count(*) FROM commands WHERE type='script.outline.apply'").Scan(&before); e != nil || before != 0 {
		t.Fatal(before, e)
	}
	var list struct {
		RunID     string                         `json:"runId"`
		Proposals []harness.StoryOutlineProposal `json:"proposals"`
	}
	listPath := runtime + "/runs/" + in.RunID + "/story-outline-proposals"
	json.Unmarshal(call("proposals-before", "GET", listPath, nil, 200), &list)
	if len(list.Proposals) != 1 || list.RunID != in.RunID || paid.Load() != 1 {
		t.Fatal("original proposal")
	}
	original := list.Proposals[0]
	req := domain.StoryOutlineRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Proposal: domain.StoryOutlineProposalRef{RunID: in.RunID, ProposalID: original.Proposal.ID}, Draft: domain.StoryOutlineDraft{Revision: 1, Suggestion: suggestion, SelectedSceneKeys: []string{"s1"}, SelectedShotKeys: []string{"sh1"}}}
	req.Draft.Suggestion.Title = "人改的标题"
	var preview domain.StoryOutlinePreview
	json.Unmarshal(call("preview", "POST", prefix+"/scripts/outline-preview", req, 200), &preview)
	command := textHTTPCommand(f, domain.StoryOutlineApply, domain.StoryOutlineApplyPayload{Request: req, Plan: preview.Plan}, preview.CommandScope.EntityIDs, preview.ExpectedRevisions)
	command.CommandID = req.CommandID
	command.Scope = preview.CommandScope
	commandBody := httpLeaseCommand(t, f.api, f.cookie, f.csrf, command)
	post := call("apply-post", "POST", prefix+"/commands", commandBody, 200)
	var receipt data.StoryOutlineAcceptedReceipt
	json.Unmarshal(call("apply-get", "GET", prefix+"/scripts/outline-commands/"+command.CommandID+"?branchId="+f.project.BranchID, nil, 200), &receipt)
	var actual domain.Result
	json.Unmarshal(post, &actual)
	if !reflect.DeepEqual(actual, receipt.Result) || receipt.Request.CommandID != command.CommandID {
		t.Fatal("POST result / GET receipt mismatch")
	}
	json.Unmarshal(call("proposals-applied", "GET", listPath, nil, 200), &list)
	if len(list.Proposals[0].AppliedCommands) != 1 || list.Proposals[0].AppliedCommands[0].CommandID != command.CommandID || !reflect.DeepEqual(list.Proposals[0].Proposal, original.Proposal) {
		t.Fatal("applied command link or immutable proposal")
	}
	undoReq := domain.StoryOutlineUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: command.CommandID}
	var up domain.StoryOutlineUndoPreview
	json.Unmarshal(call("undo-preview", "POST", prefix+"/scripts/outline-undo-preview", undoReq, 200), &up)
	undo := textHTTPCommand(f, domain.StoryOutlineUndo, domain.Row{"plan": up.Plan}, up.CommandScope.EntityIDs, up.ExpectedRevisions)
	undo.CommandID = undoReq.CommandID
	undo.Scope = up.CommandScope
	undoBody := httpLeaseCommand(t, f.api, f.cookie, f.csrf, undo)
	call("undo-post", "POST", prefix+"/commands", undoBody, 200)
	call("undo-get", "GET", prefix+"/scripts/outline-commands/"+undo.CommandID+"?branchId="+f.project.BranchID, nil, 200)
	json.Unmarshal(call("proposals-undone", "GET", listPath, nil, 200), &list)
	ref := list.Proposals[0].AppliedCommands[0]
	if ref.UndoneBy == nil || *ref.UndoneBy != undo.CommandID || !reflect.DeepEqual(list.Proposals[0].Proposal, original.Proposal) || paid.Load() != 1 {
		t.Fatal("undo changed proposal or dispatched twice")
	}
	var entities, assets int
	if e = f.store.Pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM creative_entities),(SELECT count(*) FROM assets)").Scan(&entities, &assets); e != nil || entities != 0 || assets != 0 {
		t.Fatal(entities, assets, e)
	}
}
