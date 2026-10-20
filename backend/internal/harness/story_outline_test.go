package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func storyFixture(t *testing.T) (*Activities, *data.Store, data.Principal, Scope, CreateStoryOutlineRunRequest) {
	t.Helper()
	a, s, p, project, _ := productionFixture(t)
	a.Repo.ConfigureStoryOutlineStore()
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID}
	brief, err := a.Repo.StoryOutlineContext(context.Background(), scope)
	if err != nil {
		t.Fatal(err)
	}
	in := CreateStoryOutlineRunRequest{SchemaVersion: 1, RunID: uuid.NewString(), SessionID: uuid.NewString(), BranchID: scope.BranchID, Idea: "修钟人把父亲的旧钟送回海岛 {{不是变量}} 😀", BriefID: brief.Brief.BriefID, BriefRevision: brief.Brief.Revision, BriefDigest: brief.BriefDigest, Budget: domain.StoryOutlineBudget{MaxSteps: 3, MaxOutputTokens: 4096, MaxDurationSeconds: 900}}
	return a, s, p, scope, in
}
func storyRun(t *testing.T, a *Activities, scope Scope, in CreateStoryOutlineRunRequest) Run {
	t.Helper()
	v, e := a.Repo.CreateStoryOutlineRun(context.Background(), scope, in)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func storyCall() gateway.ToolCall {
	suggestion := domain.StoryOutlineSuggestion{SchemaVersion: 1, Title: "潮汐与钟", Synopsis: "修钟人循着父亲的笔记回到海岛。", Scenes: []domain.StoryOutlineScene{{LocalKey: "scene-a", Heading: "清晨·码头", ActionKey: "action-a", Action: "她抱钟登船。😀"}}, Shots: []domain.StoryOutlineShot{{LocalKey: "shot-a", SceneKey: "scene-a", SourceKey: "action-a", Title: "手与旧钟", Description: "手掌擦去钟面水汽。", DurationSeconds: 7.5}}, Assumptions: []string{"人物与地点均为待确认创作建议"}}
	c := gateway.ToolCall{ID: "call_story_original", Type: "function"}
	c.Function.Name = "story_outline_preview"
	c.Function.Arguments = string(marshal(suggestion))
	return c
}
func storyCount(t *testing.T, s *data.Store, table string) int {
	t.Helper()
	if table != "runtime_story_outline_proposals" && table != "runtime_story_outline_run_admissions" && table != "runtime_runs" && table != "runtime_outbox" && table != "commands" {
		t.Fatal(table)
	}
	var n int
	if e := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}
func TestHarnessStoryStrictRequestAndFrozenDigest(t *testing.T) {
	in := CreateStoryOutlineRunRequest{SchemaVersion: 1, RunID: uuid.NewString(), SessionID: uuid.NewString(), BranchID: uuid.NewString(), Idea: "😀", BriefID: uuid.NewString(), BriefRevision: 1, BriefDigest: strings.Repeat("a", 64), Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 60}}
	raw := string(marshal(in))
	for name, bad := range map[string]string{"unknown": strings.Replace(raw, `"idea"`, `"unknown"`, 1), "duplicate": strings.Replace(raw, `"idea":"😀"`, `"idea":"😀","idea":"changed"`, 1), "budget-case": strings.Replace(raw, "maxSteps", "MaxSteps", 1), "null": strings.Replace(raw, `"schemaVersion":1`, `"schemaVersion":null`, 1), "surrogate": strings.Replace(raw, "😀", `\ud800`, 1), "trailing": raw + `{}`} {
		t.Run(name, func(t *testing.T) {
			var out CreateStoryOutlineRunRequest
			if json.Unmarshal([]byte(bad), &out) == nil {
				t.Fatal("accepted invalid input")
			}
		})
	}
	var out CreateStoryOutlineRunRequest
	if e := json.Unmarshal([]byte(raw), &out); e != nil || !reflect.DeepEqual(in, out) {
		t.Fatal(e)
	}
	a, _, _, scope, request := storyFixture(t)
	run := storyRun(t, a, scope, request)
	f := *run.StoryOutlineSelection
	f.Brief.Text += "changed"
	f.Digest = ""
	f.Digest = textRevisionHash(f)
	if f.validate() == nil {
		t.Fatal("rehashed envelope bypassed original Brief digest")
	}
}
func TestHarnessStoryDurableAdmissionAndOriginalReplay(t *testing.T) {
	a, s, _, scope, in := storyFixture(t)
	ctx := context.Background()
	none, e := a.Repo.StoryOutlineRunAdmission(ctx, scope, in.RunID)
	if e != nil || none.State != "not_found" || none.Request != nil {
		t.Fatal(none, e)
	}
	run := storyRun(t, a, scope, in)
	again := storyRun(t, a, scope, in)
	if again.ID != run.ID || storyCount(t, s, "runtime_runs") != 1 || storyCount(t, s, "runtime_outbox") != 1 {
		t.Fatal("replay duplicated admission")
	}
	receipt, e := a.Repo.StoryOutlineRunAdmission(ctx, scope, in.RunID)
	if e != nil || receipt.State != "accepted" || receipt.Request == nil || !reflect.DeepEqual(*receipt.Request, in) {
		t.Fatal(receipt, e)
	}
	changed := in
	changed.Idea += "另一结尾"
	_, e = a.Repo.CreateStoryOutlineRun(ctx, scope, changed)
	textProposalError(t, e, "IDEMPOTENCY_CONFLICT")
	foreign := scope
	foreign.ActorID = uuid.NewString()
	if _, e = a.Repo.StoryOutlineRunAdmission(ctx, foreign, in.RunID); e == nil {
		t.Fatal("foreign original exposed")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE briefs SET revision=revision+1 WHERE id=$1`, in.BriefID); e != nil {
		t.Fatal(e)
	}
	again = storyRun(t, a, scope, in)
	if again.ID != run.ID {
		t.Fatal("replay followed new Brief")
	}
}
func TestHarnessStoryConfirmedRejectionTransientAndGlobalIDFence(t *testing.T) {
	a, s, _, scope, in := storyFixture(t)
	ctx := context.Background()
	original := a.Repo.LoadStoryOutlineBrief
	a.Repo.LoadStoryOutlineBrief = func(context.Context, pgx.Tx, Scope) (domain.BriefInputSnapshot, error) {
		return domain.BriefInputSnapshot{}, errors.New("synthetic transient")
	}
	if _, e := a.Repo.CreateStoryOutlineRun(ctx, scope, in); e == nil {
		t.Fatal("missing transient")
	}
	if storyCount(t, s, "runtime_story_outline_run_admissions") != 0 {
		t.Fatal("transient made permanent rejection")
	}
	a.Repo.LoadStoryOutlineBrief = original
	in.BriefRevision++
	_, e := a.Repo.CreateStoryOutlineRun(ctx, scope, in)
	var rejected *storyOutlineAdmissionError
	if !errors.As(e, &rejected) {
		t.Fatal(e)
	}
	if rejected.Admission.State != "rejected" || rejected.Admission.Request == nil || !reflect.DeepEqual(*rejected.Admission.Request, in) {
		t.Fatal("incomplete rejection")
	}
	if storyCount(t, s, "runtime_runs") != 0 || storyCount(t, s, "runtime_outbox") != 0 {
		t.Fatal("rejection admitted Run")
	}
	_, e = a.Repo.CreateStoryOutlineRun(ctx, scope, in)
	if !errors.As(e, &rejected) || storyCount(t, s, "runtime_story_outline_run_admissions") != 1 {
		t.Fatal(e)
	}
	if e = a.Repo.Create(ctx, Run{ID: in.RunID, Scope: scope}); e == nil {
		t.Fatal("generic create reused rejected story id")
	}
	receipt, e := a.Repo.StoryOutlineRunAdmission(ctx, scope, in.RunID)
	if e != nil || receipt.State != "rejected" {
		t.Fatal(receipt, e)
	}
}
func TestHarnessStoryActualMockModelSingleProposalNoBusinessWrite(t *testing.T) {
	a, s, _, scope, in := storyFixture(t)
	run := storyRun(t, a, scope, in)
	ctx := context.Background()
	before := storyCount(t, s, "commands")
	var calls atomic.Int32
	if _, e := a.Repo.CreateMemory(ctx, MemoryEntry{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Kind: "preference", Predicate: "extra", Value: "NOT_SELECTED_STORY_MEMORY_831", Source: "synthetic", Status: "confirmed"}); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		if !bytes.Contains(raw, []byte("story_outline_preview")) || !bytes.Contains(raw, []byte("不是变量")) || bytes.Contains(raw, []byte("NOT_SELECTED_STORY_MEMORY_831")) {
			t.Error("wrong model context")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-only", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []gateway.ToolCall{storyCall()}}, "finish_reason": "tool_calls"}}, "usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 21}})
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-test-only", AllowHTTP: true}, Client: server.Client()}
	if _, e := a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || result.Outcome != "requires_input" {
		t.Fatal(result, e)
	}
	if !strings.HasPrefix(result.Reason, "STORY_OUTLINE_REVIEW_REQUIRED:") {
		t.Fatal("saved proposal did not require explicit review", result.Reason)
	}
	if _, e = a.SetState(ctx, StateChange{RunID: run.ID, State: WaitingInput, Reason: result.Reason}); e != nil {
		t.Fatal(e)
	}
	list, e := a.Repo.StoryOutlineProposals(ctx, run)
	if e != nil || len(list) != 1 || list[0].Proposal.Suggestion.Shots[0].DurationSeconds != 7.5 {
		t.Fatal(list, e)
	}
	if storyCount(t, s, "commands") != before || storyCount(t, s, "runtime_story_outline_proposals") != 1 {
		t.Fatal("business write")
	}
	if bytes.Contains(marshal(result), []byte("潮汐与钟")) {
		t.Fatal("raw suggestion leaked into Temporal projection")
	}
	for _, kind := range []string{"resume", "material", "steer"} {
		if _, e = a.Repo.AcceptInput(ctx, Input{RunID: run.ID, MessageID: uuid.NewString(), Kind: kind, Text: "确认", ExpectedPlanRevision: 1}); e == nil {
			t.Fatal("plain input accepted proposal", kind)
		}
	}
	for _, step := range []int{1, 2} {
		v, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: step})
		if err != nil || v.Outcome != "requires_input" {
			t.Fatal(v, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("model dispatched twice")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	resolved, e := a.Repo.ResolveStoryOutlineProposal(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, data.StoryOutlineProposalRef{RunID: run.ID, ProposalID: list[0].Proposal.ID})
	if e != nil || !reflect.DeepEqual(resolved.Input, in.input()) {
		t.Fatal(resolved, e)
	}
}
func TestHarnessStorySpoolRecoveryAndConflictingCall(t *testing.T) {
	a, s, _, scope, in := storyFixture(t)
	run := storyRun(t, a, scope, in)
	attempt := textProposalPrepare(t, a, run)
	call := storyCall()
	attempt.Result = gateway.Result{ToolCalls: []gateway.ToolCall{call}, InputTokens: 11, OutputTokens: 9}
	if e := a.saveSpool(attempt.OperationID, attempt.Result); e != nil {
		t.Fatal(e)
	}
	p, e := a.Repo.SaveStoryOutlineProposal(context.Background(), run, attempt.OperationID, call)
	if e != nil {
		t.Fatal(e)
	}
	a2 := &Activities{Repo: NewRepository(s.Pool), Gateway: a.Gateway, Authorize: a.Authorize, SpoolRoot: a.SpoolRoot}
	a2.Repo.ConfigureStoryOutlineStore()
	v, e := a2.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
	if e != nil || v.Outcome != "requires_input" {
		t.Fatal(v, e)
	}
	got, e := a2.Repo.StoryOutlineProposal(context.Background(), run, p.Proposal.ID)
	if e != nil || !reflect.DeepEqual(got.Proposal, p.Proposal) {
		t.Fatal(e)
	}
	call.Function.Arguments = strings.Replace(call.Function.Arguments, "潮汐与钟", "不同标题", 1)
	_, e = a2.Repo.SaveStoryOutlineProposal(context.Background(), run, attempt.OperationID, call)
	textProposalError(t, e, "STORY_OUTLINE_PROPOSAL_CONFLICT")
}
func TestHarnessStoryUnknownAttemptNeverDispatchesAgain(t *testing.T) {
	a, _, _, scope, in := storyFixture(t)
	run := storyRun(t, a, scope, in)
	attempt := textProposalPrepare(t, a, run)
	v, e := a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
	if e != nil || v.Outcome != "unknown_outcome" {
		t.Fatal(v, e)
	}
	saved, e := a.Repo.Attempt(context.Background(), attempt.OperationID)
	if e != nil || saved.Status != "unknown_outcome" {
		t.Fatal(saved, e)
	}
	v, e = a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
	if e != nil || v.Outcome != "unknown_outcome" {
		t.Fatal(v, e)
	}
}
func TestHarnessStoryMalformedAndMultipleToolsNoPartialProposal(t *testing.T) {
	for _, mode := range []string{"malformed", "duplicate", "none", "forged-id"} {
		t.Run(mode, func(t *testing.T) {
			a, s, _, scope, in := storyFixture(t)
			run := storyRun(t, a, scope, in)
			attempt := textProposalPrepare(t, a, run)
			call := storyCall()
			calls := []gateway.ToolCall{call}
			switch mode {
			case "malformed":
				calls[0].Function.Arguments = `{"schemaVersion":`
			case "duplicate":
				calls = append(calls, call)
			case "none":
				calls = nil
			case "forged-id":
				calls[0].Function.Arguments = strings.Replace(call.Function.Arguments, `"schemaVersion":1`, `"schemaVersion":1,"id":"`+uuid.NewString()+`"`, 1)
			}
			attempt.Result = gateway.Result{ToolCalls: calls}
			v, e := a.finalize(context.Background(), run, attempt)
			if e != nil || v.Outcome != "requires_input" && v.Outcome != "failed" {
				t.Fatal(v, e)
			}
			if storyCount(t, s, "runtime_story_outline_proposals") != 0 {
				t.Fatal("invalid candidate stored")
			}
		})
	}
}
func TestHarnessStoryHTTPFullOriginalFreshAuthAndReadonlyContext(t *testing.T) {
	a, s, p, scope, in := storyFixture(t)
	svc := NewService(s.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, w, u, project string) error {
		return s.CheckProject(c, data.Principal{WorkspaceID: w, UserID: u}, project)
	})
	checks, revokeAt := 0, 0
	svc.SetStoryOutlineReauthenticate(func(*http.Request, bool) (string, string, error) {
		checks++
		if revokeAt > 0 && checks >= revokeAt {
			return "", "", &RuntimeError{"AUTH_REVOKED", "synthetic credential revoked"}
		}
		return p.WorkspaceID, p.UserID, nil
	})
	handler := svc.Handler()
	request := func(method, path string, body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(body)))
		return w
	}
	base := fmt.Sprintf("/projects/%s/branches/%s", scope.ProjectID, scope.BranchID)
	w := request("GET", base+"/story-outline-context", nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var source StoryOutlineContext
	if json.Unmarshal(w.Body.Bytes(), &source) != nil || source.BriefDigest != in.BriefDigest || len(source.ReadReferences) != 0 {
		t.Fatal("wrong projection")
	}
	path := base + "/story-outline-run-admissions/" + in.RunID
	w = request("GET", path, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"not_found"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request("POST", "/projects/"+scope.ProjectID+"/story-outline-runs", marshal(in))
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var value struct {
		Run       Run                      `json:"run"`
		Admission StoryOutlineRunAdmission `json:"admission"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &value); e != nil || value.Admission.Request == nil || !reflect.DeepEqual(*value.Admission.Request, in) {
		t.Fatal("missing full admission", e)
	}
	w = request("GET", path, nil)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Code, w.Body.String())
	}
	checks = 0
	revokeAt = 3
	w = request("GET", path, nil)
	if w.Code != 403 || strings.Contains(w.Body.String(), in.Idea) {
		t.Fatal("late auth exposed original", w.Code, w.Body.String())
	}
	revokeAt = 0
	w = request("GET", path+"?retry=true", nil)
	if w.Code != 400 {
		t.Fatal("query accepted")
	}
	w = request("GET", path, []byte(`{}`))
	if w.Code != 400 {
		t.Fatal("GET body accepted")
	}
}

func TestHarnessStoryConcurrentAdmissionAndReadOnlyRecovery(t *testing.T) {
	a, s, _, scope, in := storyFixture(t)
	ctx := context.Background()
	var wait sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() { defer wait.Done(); _, err := a.Repo.CreateStoryOutlineRun(ctx, scope, in); errs <- err }()
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if storyCount(t, s, "runtime_runs") != 1 || storyCount(t, s, "runtime_outbox") != 1 {
		t.Fatal("concurrent same-ID admission duplicated")
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); err != nil {
		t.Fatal(err)
	}
	receipt, err := a.Repo.StoryOutlineRunAdmission(ctx, scope, in.RunID)
	if err != nil || receipt.State != "accepted" {
		t.Fatal("read-only original receipt unavailable", err)
	}
	if _, err = a.Repo.StoryOutlineContext(ctx, scope); err != nil {
		t.Fatal("read-only Brief unavailable", err)
	}
	newInput := in
	newInput.RunID = uuid.NewString()
	_, err = a.Repo.CreateStoryOutlineRun(ctx, scope, newInput)
	textProposalError(t, err, "AUTH_REVOKED")
	if storyCount(t, s, "runtime_story_outline_run_admissions") != 0 {
		t.Fatal("permission failure became durable content rejection")
	}
}

func TestHarnessStoryLargeContextIsDurablyRejectedWithoutTruncation(t *testing.T) {
	a, s, _, scope, in := storyFixture(t)
	ctx := context.Background()
	original := a.Repo.LoadStoryOutlineBrief
	a.Repo.LoadStoryOutlineBrief = func(c context.Context, tx pgx.Tx, sc Scope) (domain.BriefInputSnapshot, error) {
		v, e := original(c, tx, sc)
		v.Text = strings.Repeat("界", 30000)
		return v, e
	}
	current, err := a.Repo.StoryOutlineContext(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	in.BriefDigest = current.BriefDigest
	_, err = a.Repo.CreateStoryOutlineRun(ctx, scope, in)
	var rejected *storyOutlineAdmissionError
	if !errors.As(err, &rejected) || rejected.Admission.Code != "STORY_OUTLINE_CONTEXT_TOO_LARGE" {
		t.Fatal(err)
	}
	if storyCount(t, s, "runtime_runs") != 0 || storyCount(t, s, "runtime_outbox") != 0 {
		t.Fatal("oversized context dispatched")
	}
}

func TestHarnessStoryLateProposalHonorsStopAndRevocation(t *testing.T) {
	for _, mode := range []string{"pause", "cancel", "revoke"} {
		t.Run(mode, func(t *testing.T) {
			a, s, _, scope, in := storyFixture(t)
			run := storyRun(t, a, scope, in)
			attempt := textProposalPrepare(t, a, run)
			ctx := context.Background()
			want := "CONTROL_PENDING"
			if mode == "revoke" {
				want = "AUTH_REVOKED"
				if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := a.Repo.AcceptInput(ctx, Input{RunID: run.ID, MessageID: uuid.NewString(), Kind: mode, ExpectedPlanRevision: 1}); err != nil {
					t.Fatal(err)
				}
			}
			_, err := a.Repo.SaveStoryOutlineProposal(ctx, run, attempt.OperationID, storyCall())
			textProposalError(t, err, want)
			if storyCount(t, s, "runtime_story_outline_proposals") != 0 {
				t.Fatal("late result created proposal")
			}
		})
	}
}

func TestHarnessStoryActualHTTPWireFixtures(t *testing.T) {
	a, s, p, scope, in := storyFixture(t)
	svc := NewService(s.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, w, u, project string) error {
		return s.CheckProject(c, data.Principal{WorkspaceID: w, UserID: u}, project)
	})
	svc.SetStoryOutlineReauthenticate(func(*http.Request, bool) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	handler := svc.Handler()
	request := func(name, method, path string, body []byte, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(body)))
		if w.Code != status {
			t.Fatal(name, w.Code, w.Body.String())
		}
		if dir := os.Getenv("ORAFO_STORY_HARNESS_EVIDENCE"); dir != "" {
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			v := map[string]any{"syntheticFixture": true, "method": method, "path": path, "status": w.Code, "request": json.RawMessage(`null`), "response": json.RawMessage(w.Body.Bytes())}
			if len(body) > 0 {
				v["request"] = json.RawMessage(body)
			}
			f, err := os.OpenFile(filepath.Join(dir, name+".json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = f.Write(marshal(v)); err != nil {
				t.Fatal(err)
			}
			if err = f.Close(); err != nil {
				t.Fatal(err)
			}
		}
		return w
	}
	base := fmt.Sprintf("/projects/%s/branches/%s", scope.ProjectID, scope.BranchID)
	admission := base + "/story-outline-run-admissions/" + in.RunID
	request("context", "GET", base+"/story-outline-context", nil, 200)
	request("not-found", "GET", admission, nil, 200)
	w := request("created", "POST", "/projects/"+scope.ProjectID+"/story-outline-runs", marshal(in), 202)
	var created struct {
		Run Run `json:"run"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	request("accepted", "GET", admission, nil, 200)
	attempt := textProposalPrepare(t, a, created.Run)
	proposal, err := a.Repo.SaveStoryOutlineProposal(context.Background(), created.Run, attempt.OperationID, storyCall())
	if err != nil {
		t.Fatal(err)
	}
	request("proposal", "GET", "/runs/"+in.RunID+"/story-outline-proposals/"+proposal.Proposal.ID, nil, 200)
	request("proposals", "GET", "/runs/"+in.RunID+"/story-outline-proposals", nil, 200)
	request("original-run", "GET", "/runs/"+in.RunID, nil, 200)
	in.RunID = uuid.NewString()
	in.BriefRevision++
	request("rejected-post", "POST", "/projects/"+scope.ProjectID+"/story-outline-runs", marshal(in), 409)
	request("rejected-get", "GET", base+"/story-outline-run-admissions/"+in.RunID, nil, 200)
}

func TestHarnessStoryHTTPUnavailableAuthenticationPreservesUnknown(t *testing.T) {
	svc := NewService(nil, nil, nil)
	svc.SetStoryOutlineReauthenticate(func(*http.Request, bool) (string, string, error) {
		return "", "", &RuntimeError{"AUTH_UNAVAILABLE", "synthetic database interruption"}
	})
	// A nil database makes accidental admission observable as a panic. The
	// transport failure must remain retryable uncertainty, never a rejection.
	in := CreateStoryOutlineRunRequest{SchemaVersion: 1, RunID: uuid.NewString(), SessionID: uuid.NewString(), BranchID: uuid.NewString(), Idea: "起稿原话", BriefID: uuid.NewString(), BriefRevision: 1, BriefDigest: strings.Repeat("a", 64), Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 60}}
	for _, method := range []string{"GET", "POST"} {
		path := "/projects/" + uuid.NewString() + "/branches/" + in.BranchID + "/story-outline-context"
		var body []byte
		if method == "POST" {
			path = "/projects/" + uuid.NewString() + "/story-outline-runs"
			body = marshal(in)
		}
		w := httptest.NewRecorder()
		svc.Handler().ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(body)))
		if w.Code != 503 || !strings.Contains(w.Body.String(), "AUTH_UNAVAILABLE") || strings.Contains(w.Body.String(), "admission") || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestHarnessStoryInvalidProviderTextRemainsAuthorizedAndNeverRedispatched(t *testing.T) {
	for _, mode := range []string{"plain-text-only", "invalid-tool-arguments"} {
		t.Run(mode, func(t *testing.T) {
			a, s, p, scope, in := storyFixture(t)
			run := storyRun(t, a, scope, in)
			ctx := context.Background()
			original := "这是待核对的原输出 {{不是已写入作品}} 😀"
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				message := map[string]any{"role": "assistant", "content": original}
				if mode == "invalid-tool-arguments" {
					call := storyCall()
					call.Function.Arguments = `{"schemaVersion":`
					message["tool_calls"] = []gateway.ToolCall{call}
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-invalid-output", "choices": []any{map[string]any{"message": message, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 8, "completion_tokens": 12}})
			}))
			defer server.Close()
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-test-only", AllowHTTP: true}, Client: server.Client()}
			a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
				t.Fatal("invalid output entered asset sink")
				return "", nil
			}
			if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			step, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || step.Outcome != "failed" && step.Outcome != "requires_input" {
				t.Fatal(step, err)
			}
			if mode == "invalid-tool-arguments" && (!strings.HasPrefix(step.Reason, "STORY_OUTLINE_PROPOSAL_DENIED:") || strings.Contains(step.Reason, "REVIEW_REQUIRED")) {
				t.Fatal("denied output was described as a saved proposal", step.Reason)
			}
			if strings.Contains(string(marshal(step)), original) {
				t.Fatal("raw output leaked into Temporal projection")
			}
			attempt, err := a.Repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil || attempt.Result.Text != original {
				t.Fatal("original text lost", err)
			}
			saved, err := a.Repo.Get(ctx, run.ID)
			if err != nil || saved.Result.Text != original {
				t.Fatal("Run original output lost", err)
			}
			svc := NewService(s.Pool, nil, a.Gateway)
			svc.Repo = a.Repo
			svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
			svc.SetProjectAccess(func(c context.Context, w, u, project string) error {
				return s.CheckProject(c, data.Principal{WorkspaceID: w, UserID: u}, project)
			})
			svc.SetStoryOutlineReauthenticate(func(*http.Request, bool) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
			for _, suffix := range []string{"", "/attempts"} {
				w := httptest.NewRecorder()
				svc.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/runs/"+run.ID+suffix, nil))
				if w.Code != 200 || !strings.Contains(w.Body.String(), original) {
					t.Fatal("authorized original unavailable", w.Code, w.Body.String())
				}
			}
			if _, err = a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil {
				t.Fatal(err)
			}
			if calls.Load() != 1 || storyCount(t, s, "runtime_story_outline_proposals") != 0 {
				t.Fatal("invalid output retried or partially proposed")
			}
		})
	}
}

func TestHarnessStoryRealDeniedRawRemainsStrictAndUnmodified(t *testing.T) {
	raw, err := os.ReadFile("testdata/story-outline-minimax-denied-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	before := sha256.Sum256(raw)
	v, err := domain.DecodeStoryOutlineSuggestion(raw)
	var invalid *domain.Error
	if !errors.As(err, &invalid) || invalid.Details.(domain.Row)["field"] != "shots[0].sourceKey" {
		t.Fatal("original raw was not rejected by strict decoder", err)
	}
	if len(v.Scenes) != 3 || len(v.Shots) != 6 {
		t.Fatal("wrong original fixture")
	}
	for i, shot := range v.Shots {
		// Isolate each original shot without changing any of its field values.
		one := v
		one.Shots = []domain.StoryOutlineShot{shot}
		err = domain.ValidateStoryOutlineSuggestion(one)
		if !errors.As(err, &invalid) || invalid.Details.(domain.Row)["field"] != "shots[0].sourceKey" {
			t.Fatal(i, err)
		}
		t.Logf("original shots[%d].sourceKey=%q rejected by actual strict validator", i, shot.SourceKey)
	}
	// This is an explicitly synthetic diagnostic control, never a recovered or
	// publishable provider proposal. It proves no other original fields fail.
	control := v
	control.Shots = append([]domain.StoryOutlineShot(nil), v.Shots...)
	for i := range control.Shots {
		for _, scene := range control.Scenes {
			if scene.LocalKey == control.Shots[i].SceneKey {
				control.Shots[i].SourceKey = scene.ActionKey
			}
		}
	}
	if err = domain.ValidateStoryOutlineSuggestion(control); err != nil {
		t.Fatal("additional invalid fields", err)
	}
	if _, err = domain.DecodeStoryOutlineSuggestion(marshal(control)); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile("testdata/story-outline-minimax-denied-v1.json")
	if err != nil || sha256.Sum256(again) != before {
		t.Fatal("original bytes changed", err)
	}
	if _, err = domain.DecodeStoryOutlineSuggestion(again); err == nil {
		t.Fatal("original was silently repaired")
	}
}

func TestHarnessStoryToolAnnotationsPreserveStrictCompilerContract(t *testing.T) {
	annotated := storyOutlineToolDefinition().Parameters
	var generic any
	if err := json.Unmarshal(marshal(annotated), &generic); err != nil {
		t.Fatal(err)
	}
	var strip func(any, bool)
	strip = func(v any, properties bool) {
		switch x := v.(type) {
		case map[string]any:
			if !properties {
				delete(x, "description")
			}
			for name, child := range x {
				strip(child, name == "properties" && !properties)
			}
		case []any:
			for _, child := range x {
				strip(child, false)
			}
		}
	}
	strip(generic, false)
	if !bytes.Equal(marshal(generic), marshal(domain.StoryOutlineSuggestionSchema())) {
		t.Fatal("annotations changed compiler validation constraints")
	}
	text := string(marshal(annotated))
	for _, required := range []string{"COPY THAT SCENE'S actionKey", "NEVER use this shot.localKey", "globally distinct", "conflicting idea/Brief values", "128 KiB"} {
		if !strings.Contains(text, required) {
			t.Fatal("missing tool contract guidance", required)
		}
	}
	if strings.Contains(string(marshal(domain.StoryOutlineSuggestionSchema())), "COPY THAT") {
		t.Fatal("compiler schema was mutated")
	}
}

func TestHarnessStoryPromptRelationsAndCreativeTargetPriority(t *testing.T) {
	a, _, _, scope, in := storyFixture(t)
	in.Idea = "约一分钟的温暖短片，保留原始创作意图"
	run := storyRun(t, a, scope, in)
	var render PromptRender
	if err := appendStoryOutlineContext(run, &render); err != nil {
		t.Fatal(err)
	}
	if len(render.Messages) != 2 {
		t.Fatal("wrong prompt projection")
	}
	system := render.Messages[0].Content
	for _, required := range []string{"sourceKey is never the shot.localKey", "explicit request in idea takes priority", "BOTH conflicting values", "never silently rewrite the Brief", "60/30-second conflict", "Do not silently discard explicit Brief constraints"} {
		if !strings.Contains(system, required) {
			t.Fatal(required)
		}
	}
	var source struct {
		Idea  string          `json:"idea"`
		Brief json.RawMessage `json:"brief"`
	}
	if err := json.Unmarshal([]byte(render.Messages[1].Content), &source); err != nil {
		t.Fatal(err)
	}
	if source.Idea != in.Idea || !bytes.Equal(source.Brief, marshal(run.StoryOutlineSelection.Brief.Document)) {
		t.Fatal("prompt rewrote original idea or Brief")
	}
}
