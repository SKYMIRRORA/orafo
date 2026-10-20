package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func textProposalFixture(t *testing.T) (*Activities, *data.Store, data.Principal, Run, CreateTextRevisionRunRequest) {
	t.Helper()
	a, store, p, project, create := productionFixture(t)
	id := create("原句 {{不是模板}} 😀")
	a.Repo.ConfigureTextRevisionStore(store)
	in := CreateTextRevisionRunRequest{RunID: uuid.NewString(), SessionID: uuid.NewString(), BranchID: project.BranchID, Goal: "把所选原句改得简洁", Budget: Budget{MaxSteps: 6, MaxOutputTokens: 4096, MaxDurationSeconds: 900}, Selection: TextRevisionSelectionRequest{Targets: []TextRevisionTargetSelection{{Target: domain.TextRevisionTarget{Kind: "entity-content", ResourceID: id}, ExpectedRevision: 1, BeforeSHA256: domain.ScriptHash("原句 {{不是模板}} 😀")}}, SpeechSegments: []domain.SpeechRevisionMark{}}}
	run, err := a.Repo.CreateTextRevisionRun(context.Background(), Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID}, in)
	if err != nil {
		t.Fatal(err)
	}
	return a, store, p, run, in
}
func textProposalCall(run Run) gateway.ToolCall {
	changes := []domain.TextRevisionEdit{}
	for _, s := range run.TextRevisionSelection.Sources {
		changes = append(changes, domain.TextRevisionEdit{Target: s.Target, ExpectedRevision: s.Revision, BeforeSHA256: domain.ScriptHash(s.Text), After: "改写后"})
	}
	request := domain.TextRevisionRequestV1{ProposalID: uuid.NewString(), BranchID: run.Scope.BranchID, Changes: changes, SpeechMarks: []domain.SpeechRevisionMark{}}
	call := gateway.ToolCall{ID: "call_original", Type: "function"}
	call.Function.Name = "text_revision_preview"
	call.Function.Arguments = string(marshal(request))
	return call
}
func textProposalPrepare(t *testing.T, a *Activities, run Run) Attempt {
	t.Helper()
	var err error
	run, err = a.Repo.Transition(context.Background(), run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	attempt := Attempt{OperationID: fmt.Sprintf("%s-step-0001", run.ID), RunID: run.ID, Step: 1, Status: "dispatching", Request: gateway.Request{OperationID: fmt.Sprintf("%s-step-0001", run.ID), Modality: "text", MaxOutputTokens: 4096, Tools: ToolSchemas(run.Scope)}}
	owned, err := a.Repo.PrepareAttempt(context.Background(), run, attempt)
	if err != nil || !owned {
		t.Fatal(owned, err)
	}
	return attempt
}
func textProposalCount(t *testing.T, s *data.Store, table string) int {
	t.Helper()
	if table != "commands" && table != "runtime_text_revision_proposals" && table != "runtime_attempts" {
		t.Fatal("bad fixture table")
	}
	var n int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
func textProposalError(t *testing.T, err error, code string) {
	t.Helper()
	var re *RuntimeError
	if !errors.As(err, &re) || re.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestHarnessTextProposalStrictCreateJSON(t *testing.T) {
	target := uuid.NewString()
	in := CreateTextRevisionRunRequest{RunID: uuid.NewString(), SessionID: uuid.NewString(), BranchID: uuid.NewString(), Goal: "😀", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 100, MaxDurationSeconds: 60}, Selection: TextRevisionSelectionRequest{Targets: []TextRevisionTargetSelection{{Target: domain.TextRevisionTarget{Kind: "entity-content", ResourceID: target}, ExpectedRevision: 1, BeforeSHA256: domain.ScriptHash("旧")}}, SpeechSegments: []domain.SpeechRevisionMark{}}}
	raw := string(marshal(in))
	for name, body := range map[string]string{"case": strings.Replace(raw, "runId", "RunId", 1), "duplicate": strings.Replace(raw, `"goal":"😀"`, `"goal":"😀","goal":"other"`, 1), "null": strings.Replace(raw, `"speechSegments":[]`, `"speechSegments":null`, 1), "surrogate": strings.Replace(raw, "😀", `\ud800`, 1), "trailing": raw + `{}`, "nested-case": strings.Replace(raw, "beforeSHA256", "BeforeSHA256", 1), "budget-alias": strings.Replace(raw, `"maxSteps":1`, `"maxSteps":1,"MaxSteps":2`, 1)} {
		t.Run(name, func(t *testing.T) {
			var out CreateTextRevisionRunRequest
			if json.Unmarshal([]byte(body), &out) == nil {
				t.Fatal("invalid exact JSON accepted")
			}
		})
	}
	for _, good := range []string{raw, strings.Replace(raw, "😀", `\ud83d\ude00`, 1), strings.Replace(raw, "😀", `\ufffd`, 1)} {
		var out CreateTextRevisionRunRequest
		if err := json.Unmarshal([]byte(good), &out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHarnessTextProposalFreezeOriginalAndConcurrentCreate(t *testing.T) {
	a, store, _, run, in := textProposalFixture(t)
	ctx := context.Background()
	original := marshal(run.TextRevisionSelection)
	count := textProposalCount(t, store, "commands")
	const n = 4
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := a.Repo.CreateTextRevisionRun(ctx, run.Scope, in)
			if err == nil && !bytes.Equal(marshal(got.TextRevisionSelection), original) {
				err = errors.New("original freeze changed")
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	// Changing live content after admission must not rebuild an original Run ID.
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET content='later',revision=revision+1 WHERE id=$1`, in.Selection.Targets[0].Target.ResourceID); err != nil {
		t.Fatal(err)
	}
	old, err := a.Repo.CreateTextRevisionRun(ctx, run.Scope, in)
	if err != nil || !bytes.Equal(marshal(old.TextRevisionSelection), original) {
		t.Fatal("retry did not return original", err)
	}
	in.RunID = uuid.NewString()
	_, err = a.Repo.CreateTextRevisionRun(ctx, run.Scope, in)
	textProposalError(t, err, "TEXT_REVISION_SOURCE_CONFLICT")
	if textProposalCount(t, store, "commands") != count {
		t.Fatal("proposal path mutated business log")
	}
}

func TestHarnessTextProposalActualMockModelWaitingOriginalRecovery(t *testing.T) {
	a, store, _, run, _ := textProposalFixture(t)
	ctx := context.Background()
	commandCount := textProposalCount(t, store, "commands")
	call := textProposalCall(run)
	var calls atomic.Int32
	if _, err := a.Repo.CreateMemory(ctx, MemoryEntry{WorkspaceID: run.Scope.WorkspaceID, ProjectID: run.Scope.ProjectID, ActorID: run.Scope.ActorID, Kind: "preference", Predicate: "private-unselected-source", Value: "NOT_SELECTED_MEMORY_927", Source: "synthetic", Status: "confirmed"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		if !bytes.Contains(b, []byte("text_revision_preview")) || !bytes.Contains(b, []byte("不是模板")) {
			t.Error("frozen source/tool missing")
		}
		if bytes.Contains(b, []byte("NOT_SELECTED_MEMORY_927")) {
			t.Error("proposal widened frozen inputs with project memory")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-only", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 15}})
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-test-only", AllowHTTP: true}, Client: server.Client()}
	if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || result.Outcome != "requires_input" {
		t.Fatal(result, err)
	}
	if _, err = a.SetState(ctx, StateChange{RunID: run.ID, State: WaitingInput, Reason: result.Reason}); err != nil {
		t.Fatal(err)
	}
	got, err := a.Repo.Get(ctx, run.ID)
	if err != nil || got.State != WaitingInput {
		t.Fatal(got.State, err)
	}
	for _, kind := range []string{"resume", "material", "steer"} {
		_, err = a.Repo.AcceptInput(ctx, Input{RunID: run.ID, MessageID: uuid.NewString(), Kind: kind, Text: "同意", ExpectedPlanRevision: 1})
		textProposalError(t, err, "TEXT_REVISION_REVIEW_REQUIRED")
	}
	_, err = a.Repo.Transition(ctx, run.ID, Queued, "")
	textProposalError(t, err, "TEXT_REVISION_REVIEW_REQUIRED")
	again, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || again.Outcome != "requires_input" || calls.Load() != 1 {
		t.Fatal(again, err, calls.Load())
	}
	var request domain.TextRevisionRequestV1
	_ = json.Unmarshal([]byte(call.Function.Arguments), &request)
	p, err := a.Repo.TextRevisionProposal(ctx, got, request.ProposalID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Binding.State != "unbound" || p.ProposedCommand.CommandID == "" || p.ProposedCommand.CausationID != p.ID || p.ProposedCommand.Type != "content.revision.apply" || len(p.ProposedCommand.EditLeases) != 0 {
		t.Fatal("proposed command is not a fixed unapproved semantic envelope")
	}
	if !reflect.DeepEqual(p.ProposedCommand.ExpectedRevisions, p.Preview.ExpectedRevisions) || !reflect.DeepEqual(p.ProposedCommand.Scope, p.Preview.CommandScope) {
		t.Fatal("command not bound to full original preview")
	}
	if textProposalCount(t, store, "commands") != commandCount || textProposalCount(t, store, "runtime_text_revision_proposals") != 1 {
		t.Fatal("unexpected business writes")
	}
	if bytes.Contains(marshal(result), []byte("改写后")) {
		t.Fatal("full text leaked into Temporal step projection")
	}
}

func TestHarnessTextProposalPersistBeforeSettleCrashAndSameCallConflict(t *testing.T) {
	a, store, _, run, _ := textProposalFixture(t)
	ctx := context.Background()
	attempt := textProposalPrepare(t, a, run)
	call := textProposalCall(run)
	attempt.Result = gateway.Result{ToolCalls: []gateway.ToolCall{call}, InputTokens: 11, OutputTokens: 7}
	if err := a.saveSpool(attempt.OperationID, attempt.Result); err != nil {
		t.Fatal(err)
	}
	p, err := a.Repo.SaveTextRevisionProposal(ctx, run, attempt.OperationID, call)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a process dying after proposal commit and before Attempt settlement.
	a2 := &Activities{Repo: NewRepository(store.Pool), Gateway: a.Gateway, Authorize: a.Authorize, SpoolRoot: a.SpoolRoot}
	a2.Repo.ConfigureTextRevisionStore(store)
	a2.Repo.PreviewTextRevision = func(context.Context, Scope, domain.TextRevisionRequestV1) (data.TextRevisionPreview, error) {
		t.Fatal("recovery recompiled latest sources")
		return data.TextRevisionPreview{}, nil
	}
	step, err := a2.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "requires_input" {
		t.Fatal(step, err)
	}
	recovered, err := a2.Repo.TextRevisionProposal(ctx, run, p.ID)
	if err != nil || !reflect.DeepEqual(p.ProposedCommand, recovered.ProposedCommand) {
		t.Fatal("lost fixed command", err)
	}
	call.Function.Arguments = strings.Replace(call.Function.Arguments, "改写后", "different", 1)
	_, err = a.Repo.SaveTextRevisionProposal(ctx, run, attempt.OperationID, call)
	textProposalError(t, err, "TEXT_REVISION_PROPOSAL_CONFLICT")
	saved, err := a.Repo.Attempt(ctx, attempt.OperationID)
	if err != nil || saved.Status != "succeeded" || saved.Result.InputTokens != 11 {
		t.Fatal(saved, err)
	}
}

func TestHarnessTextProposalCancelledRevokedAndScopeDenied(t *testing.T) {
	for _, test := range []string{"cancel", "pause", "revoke", "foreign-target", "different-branch", "different-revision", "duplicate-target"} {
		t.Run(test, func(t *testing.T) {
			a, store, p, run, _ := textProposalFixture(t)
			ctx := context.Background()
			attempt := textProposalPrepare(t, a, run)
			call := textProposalCall(run)
			code := "TEXT_REVISION_SCOPE_CONFLICT"
			switch test {
			case "cancel", "pause":
				_, err := a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: test, ExpectedPlanRevision: 1})
				if err != nil {
					t.Fatal(err)
				}
				code = "CONTROL_PENDING"
			case "revoke":
				if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); err != nil {
					t.Fatal(err)
				}
				code = "AUTH_REVOKED"
			default:
				var request domain.TextRevisionRequestV1
				_ = json.Unmarshal([]byte(call.Function.Arguments), &request)
				switch test {
				case "foreign-target":
					request.Changes[0].Target.ResourceID = uuid.NewString()
				case "different-branch":
					request.BranchID = uuid.NewString()
				case "different-revision":
					request.Changes[0].ExpectedRevision++
				case "duplicate-target":
					request.Changes = append(request.Changes, request.Changes[0])
				}
				call.Function.Arguments = string(marshal(request))
			}
			_, err := a.Repo.SaveTextRevisionProposal(ctx, run, attempt.OperationID, call)
			textProposalError(t, err, code)
			if textProposalCount(t, store, "runtime_text_revision_proposals") != 0 {
				t.Fatal("denial left proposal")
			}
		})
	}
}

func TestHarnessTextProposalBatchDuplicateNoPartialProposal(t *testing.T) {
	a, store, _, run, _ := textProposalFixture(t)
	attempt := textProposalPrepare(t, a, run)
	call := textProposalCall(run)
	attempt.Result = gateway.Result{ToolCalls: []gateway.ToolCall{call, call}}
	result, err := a.finalize(context.Background(), run, attempt)
	if err != nil || result.Outcome != "failed" || textProposalCount(t, store, "runtime_text_revision_proposals") != 0 {
		t.Fatal(result, err)
	}
}

func TestHarnessTextProposalTransientPreviewKeepsOriginalAttemptRecoverable(t *testing.T) {
	for _, transient := range []error{errors.New("synthetic database interruption"), context.DeadlineExceeded, domain.E("forbidden", "synthetic legacy permission read failure")} {
		t.Run(transient.Error(), func(t *testing.T) {
			a, store, _, run, _ := textProposalFixture(t)
			ctx := context.Background()
			attempt := textProposalPrepare(t, a, run)
			call := textProposalCall(run)
			attempt.Result = gateway.Result{ToolCalls: []gateway.ToolCall{call}, InputTokens: 3, OutputTokens: 4}
			if err := a.saveSpool(attempt.OperationID, attempt.Result); err != nil {
				t.Fatal(err)
			}
			preview := a.Repo.PreviewTextRevision
			a.Repo.PreviewTextRevision = func(context.Context, Scope, domain.TextRevisionRequestV1) (data.TextRevisionPreview, error) {
				return data.TextRevisionPreview{}, transient
			}
			_, err := a.finalize(ctx, run, attempt)
			var legacyPermission *domain.Error
			if errors.As(transient, &legacyPermission) {
				textProposalError(t, err, "TEXT_REVISION_UNAVAILABLE")
			} else if !errors.Is(err, transient) {
				t.Fatal("transient was swallowed", err)
			}
			saved, err := a.Repo.Attempt(ctx, attempt.OperationID)
			if err != nil || saved.Status != "dispatching" || textProposalCount(t, store, "runtime_text_revision_proposals") != 0 {
				t.Fatal(saved, err)
			}
			a.Repo.PreviewTextRevision = preview
			result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || result.Outcome != "requires_input" || textProposalCount(t, store, "runtime_text_revision_proposals") != 1 {
				t.Fatal(result, err)
			}
		})
	}
}

func TestHarnessTextProposalHTTPFreshAccessAndExactOriginal(t *testing.T) {
	a, store, p, run, in := textProposalFixture(t)
	ctx := context.Background()
	attempt := textProposalPrepare(t, a, run)
	proposal, err := a.Repo.SaveTextRevisionProposal(ctx, run, attempt.OperationID, textProposalCall(run))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(store.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, w, u, project string) error { return store.CheckProject(c, p, project) })
	actor := p.UserID
	checks := 0
	revokeAt := 0
	svc.SetTextRevisionReauthenticate(func(*http.Request) (string, string, error) {
		checks++
		if revokeAt > 0 && checks >= revokeAt {
			return "", "", &RuntimeError{"AUTH_REVOKED", "credential revoked"}
		}
		return p.WorkspaceID, actor, nil
	})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		svc.Handler().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	path := "/runs/" + run.ID + "/text-revision-proposals/" + proposal.ID
	w := get(path)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result TextRevisionProposal
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || !sameTextRevisionSemantic(result.ProposedCommand, proposal.ProposedCommand) {
		t.Fatal("GET did not return original")
	}
	actor = uuid.NewString()
	w = get(path)
	if w.Code != 404 {
		t.Fatal("different actor read proposal", w.Code)
	}
	w = get("/runs/" + run.ID)
	if w.Code != 404 {
		t.Fatal("generic run bypass", w.Code)
	}
	actor = p.UserID
	checks = 0
	revokeAt = 2
	w = get(path)
	if w.Code != 403 || strings.Contains(w.Body.String(), "改写后") {
		t.Fatal("late auth bypass", w.Code, w.Body.String())
	}
	revokeAt = 0
	w = get(path + "?latest=true")
	if w.Code != 400 {
		t.Fatal("unknown query accepted")
	}
	w = httptest.NewRecorder()
	svc.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/projects/"+run.Scope.ProjectID+"/text-revision-runs", bytes.NewReader(marshal(in))))
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestHarnessTextProposalMalformedToolArgumentsSettleWithoutRetryLoop(t *testing.T) {
	a, store, _, run, _ := textProposalFixture(t)
	ctx := context.Background()
	attempt := textProposalPrepare(t, a, run)
	call := textProposalCall(run)
	call.Function.Arguments = `{"proposalId":`
	attempt.Result = gateway.Result{ToolCalls: []gateway.ToolCall{call}}
	step, err := a.finalizeTextRevision(ctx, run, attempt)
	if err != nil || step.Outcome != "requires_input" {
		t.Fatal(step, err)
	}
	saved, err := a.Repo.Attempt(ctx, attempt.OperationID)
	if err != nil || saved.Status != "succeeded" || saved.Result.Outcome != "text_revision_proposal_denied" {
		t.Fatal(saved, err)
	}
	if textProposalCount(t, store, "runtime_text_revision_proposals") != 0 {
		t.Fatal("malformed model result created proposal")
	}
}

func TestHarnessTextProposalInputCharacterBudgetRejectsBeforeCommit(t *testing.T) {
	a, store, actor, project, create := productionFixture(t)
	ctx := context.Background()
	a.Repo.ConfigureTextRevisionStore(store)
	text := strings.Repeat("a", 1000)
	in := CreateTextRevisionRunRequest{RunID: uuid.NewString(), SessionID: uuid.NewString(), BranchID: project.BranchID, Goal: "synthetic response budget", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 100, MaxDurationSeconds: 60}, Selection: TextRevisionSelectionRequest{Targets: []TextRevisionTargetSelection{}, SpeechSegments: []domain.SpeechRevisionMark{}}}
	for i := 0; i < 21; i++ {
		in.Selection.Targets = append(in.Selection.Targets, TextRevisionTargetSelection{Target: domain.TextRevisionTarget{Kind: "entity-content", ResourceID: create(text)}, ExpectedRevision: 1, BeforeSHA256: domain.ScriptHash(text)})
	}
	run, err := a.Repo.CreateTextRevisionRun(ctx, Scope{WorkspaceID: actor.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: actor.UserID}, in)
	if err != nil {
		t.Fatal(err)
	}
	attempt := textProposalPrepare(t, a, run)
	call := textProposalCall(run)
	var request domain.TextRevisionRequestV1
	if err = json.Unmarshal([]byte(call.Function.Arguments), &request); err != nil {
		t.Fatal(err)
	}
	for i := range request.Changes {
		request.Changes[i].After = strings.Repeat("界", 32760)
	}
	call.Function.Arguments = string(marshal(request))
	if len(call.Function.Arguments) > 2<<20 {
		t.Fatal("fixture exceeded input limit")
	}
	_, err = a.Repo.PreviewTextRevision(ctx, run.Scope, request)
	var limit *domain.Error
	if !errors.As(err, &limit) || limit.Code != "invalid_argument" || !strings.Contains(limit.Message, "200000") {
		t.Fatal("existing domain total-character cap was not enforced", err)
	}
	before := textProposalCount(t, store, "commands")
	_, err = a.Repo.SaveTextRevisionProposal(ctx, run, attempt.OperationID, call)
	textProposalError(t, err, "INVALID_ARGUMENT")
	if textProposalCount(t, store, "runtime_text_revision_proposals") != 0 || textProposalCount(t, store, "commands") != before {
		t.Fatal("unreadable oversized proposal was committed")
	}
}

func TestHarnessTextProposalWholeResponseBudgetAdapterFaultRollsBack(t *testing.T) {
	a, store, _, run, _ := textProposalFixture(t)
	ctx := context.Background()
	attempt := textProposalPrepare(t, a, run)
	call := textProposalCall(run)
	realPreview := a.Repo.PreviewTextRevision
	// Fault injection is deliberate: production domain compilation rejects the
	// v6 oversized input first at its existing 200000-character limit. This test
	// independently exercises the complete-response defense if an adapter returns
	// oversized metadata; it is not a claim that this is a valid domain plan.
	a.Repo.PreviewTextRevision = func(ctx context.Context, scope Scope, request domain.TextRevisionRequestV1) (data.TextRevisionPreview, error) {
		preview, err := realPreview(ctx, scope, request)
		if err != nil {
			return preview, err
		}
		preview.Plan.Diagnostics = append(preview.Plan.Diagnostics, domain.TextRevisionDiagnostic{Code: "synthetic_adapter_fault", Severity: "warning", Message: strings.Repeat("x", (2<<20)+1024)})
		if len(marshal(preview)) >= 4<<20 {
			t.Fatal("test exceeded individual preview budget")
		}
		return preview, nil
	}
	before := textProposalCount(t, store, "commands")
	_, err := a.Repo.SaveTextRevisionProposal(ctx, run, attempt.OperationID, call)
	textProposalError(t, err, "TEXT_REVISION_RESPONSE_TOO_LARGE")
	if textProposalCount(t, store, "runtime_text_revision_proposals") != 0 || textProposalCount(t, store, "commands") != before {
		t.Fatal("adapter fault committed unreadable proposal")
	}
}

func TestHarnessTextProposalCollidingModelProposalIDDoesNotOverwriteOrRetryForever(t *testing.T) {
	a, store, _, run, in := textProposalFixture(t)
	ctx := context.Background()
	attempt := textProposalPrepare(t, a, run)
	call := textProposalCall(run)
	original, err := a.Repo.SaveTextRevisionProposal(ctx, run, attempt.OperationID, call)
	if err != nil {
		t.Fatal(err)
	}
	in.RunID = uuid.NewString()
	in.SessionID = uuid.NewString()
	other, err := a.Repo.CreateTextRevisionRun(ctx, run.Scope, in)
	if err != nil {
		t.Fatal(err)
	}
	second := textProposalPrepare(t, a, other)
	second.Result = gateway.Result{ToolCalls: []gateway.ToolCall{call}}
	step, err := a.finalizeTextRevision(ctx, other, second)
	if err != nil || step.Outcome != "requires_input" {
		t.Fatal(step, err)
	}
	saved, err := a.Repo.Attempt(ctx, second.OperationID)
	if err != nil || saved.Result.Outcome != "text_revision_proposal_denied" {
		t.Fatal(saved, err)
	}
	read, err := a.Repo.TextRevisionProposal(ctx, run, original.ID)
	if err != nil || !sameTextRevisionSemantic(original.ProposedCommand, read.ProposedCommand) || textProposalCount(t, store, "runtime_text_revision_proposals") != 1 {
		t.Fatal("collision replaced original", err)
	}
}
