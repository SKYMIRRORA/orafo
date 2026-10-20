package harness

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func textHandoffFixture(t *testing.T) (*Activities, *data.Store, data.Principal, Run, TextRevisionProposal) {
	t.Helper()
	a, store, p, run, _ := textProposalFixture(t)
	attempt := textProposalPrepare(t, a, run)
	proposal, err := a.Repo.SaveTextRevisionProposal(context.Background(), run, attempt.OperationID, textProposalCall(run))
	if err != nil {
		t.Fatal(err)
	}
	return a, store, p, run, proposal
}
func textBindRequest(p TextRevisionProposal) TextRevisionBindRequest {
	return TextRevisionBindRequest{ExpectedPlanRevision: p.PlanRevision, SelectionDigest: p.SelectionDigest, Command: p.ProposedCommand}
}
func textResultRequest(p TextRevisionProposal) TextRevisionResultRequest {
	return TextRevisionResultRequest{MessageID: uuid.NewString(), ExpectedPlanRevision: p.PlanRevision, SelectionDigest: p.SelectionDigest, CommandID: p.ProposedCommand.CommandID}
}
func textBind(t *testing.T, a *Activities, run Run, p TextRevisionProposal) TextRevisionProposal {
	t.Helper()
	bound, err := a.Repo.BindTextRevisionProposal(context.Background(), run.ID, p.ID, textBindRequest(p))
	if err != nil {
		t.Fatal(err)
	}
	return bound
}

func TestHarnessTextProposalHandoffBindingFullSemanticAndTwoDevices(t *testing.T) {
	a, store, _, run, p := textHandoffFixture(t)
	ctx := context.Background()
	count := textProposalCount(t, store, "commands")
	for _, field := range []string{"commandId", "correlationId", "causationId", "actor", "scope", "revision", "payload"} {
		t.Run(field, func(t *testing.T) {
			var c domain.Command
			_ = json.Unmarshal(marshal(p.ProposedCommand), &c)
			switch field {
			case "commandId":
				c.CommandID = uuid.NewString()
			case "correlationId":
				c.CorrelationID = uuid.NewString()
			case "causationId":
				c.CausationID = uuid.NewString()
			case "actor":
				c.Actor.ID = uuid.NewString()
			case "scope":
				c.Scope.EntityIDs = []string{uuid.NewString()}
			case "revision":
				for id := range c.ExpectedRevisions {
					c.ExpectedRevisions[id]++
				}
			case "payload":
				c.Payload = []byte(strings.Replace(string(c.Payload), "改写后", "另一个意图", 1))
			}
			in := textBindRequest(p)
			in.Command = c
			_, err := a.Repo.BindTextRevisionProposal(ctx, run.ID, p.ID, in)
			textProposalError(t, err, "TEXT_REVISION_BIND_CONFLICT")
		})
	}
	var wg sync.WaitGroup
	results := make(chan TextRevisionProposal, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := a.Repo.BindTextRevisionProposal(ctx, run.ID, p.ID, textBindRequest(p))
			results <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	one, two := <-results, <-results
	if one.Binding.State != "bound" || !reflect.DeepEqual(one.Binding, two.Binding) || !sameTextRevisionSemantic(one.ProposedCommand, two.ProposedCommand) {
		t.Fatal("two devices received different original approval")
	}
	if textProposalCount(t, store, "commands") != count {
		t.Fatal("bind executed a business command")
	}
	for name, raw := range map[string]string{"lease": strings.Replace(string(marshal(textBindRequest(p))), `"command":{`, `"command":{"editLeases":[],`, 1), "case": strings.Replace(string(marshal(textBindRequest(p))), "selectionDigest", "SelectionDigest", 1), "duplicate": strings.Replace(string(marshal(textBindRequest(p))), `"expectedPlanRevision":1`, `"expectedPlanRevision":1,"expectedPlanRevision":1`, 1)} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeTextRevisionBind([]byte(raw)); err == nil {
				t.Fatal("invalid exact binding body accepted")
			}
		})
	}
}

func TestHarnessTextProposalHandoffUnknownThenOriginalAccepted(t *testing.T) {
	a, store, actor, run, p := textHandoffFixture(t)
	ctx := context.Background()
	in := textResultRequest(p)
	_, err := a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, in)
	textProposalError(t, err, "TEXT_REVISION_BIND_REQUIRED")
	textBind(t, a, run, p)
	before := textProposalCount(t, store, "commands")
	_, err = a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, in)
	textProposalError(t, err, "TEXT_REVISION_RESULT_UNKNOWN")
	var inputs int
	_ = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_inputs WHERE run_id=$1`, run.ID).Scan(&inputs)
	if inputs != 0 {
		t.Fatal("unknown receipt became a settled input")
	}
	if _, err = store.Execute(ctx, actor, p.ProposedCommand); err != nil {
		t.Fatal(err)
	}
	first, err := a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, in)
	if err != nil || first.Decision != "accepted" || first.RunState != Succeeded || first.Input.Kind != "text_revision_result" {
		t.Fatal(first, err)
	}
	second, err := a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, in)
	if err != nil || second.Input.MessageID != first.Input.MessageID || textProposalCount(t, store, "commands") != before+1 {
		t.Fatal(second, err)
	}
	in.SelectionDigest = strings.Repeat("a", 64)
	_, err = a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, in)
	textProposalError(t, err, "TEXT_REVISION_SCOPE_CONFLICT")
}

func TestHarnessTextProposalHandoffCancelBeforeAndAfterBind(t *testing.T) {
	for _, boundFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancel-first", true: "bind-first"}[boundFirst], func(t *testing.T) {
			a, store, actor, run, p := textHandoffFixture(t)
			ctx := context.Background()
			before := textProposalCount(t, store, "commands")
			if boundFirst {
				textBind(t, a, run, p)
			}
			if _, err := a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "cancel", ExpectedPlanRevision: 1}); err != nil {
				t.Fatal(err)
			}
			v, err := a.Repo.BindTextRevisionProposal(ctx, run.ID, p.ID, textBindRequest(p))
			if !boundFirst {
				textProposalError(t, err, "CONTROL_PENDING")
				if textProposalCount(t, store, "commands") != before {
					t.Fatal("cancel-first wrote business")
				}
				return
			}
			if err != nil || v.Binding.State != "bound" {
				t.Fatal("lost prior approval", err)
			}
			if _, err = store.Execute(ctx, actor, p.ProposedCommand); err != nil {
				t.Fatal(err)
			}
			result, err := a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, textResultRequest(p))
			if err != nil || result.Decision != "accepted" {
				t.Fatal(result, err)
			}
			current, err := a.Repo.Get(ctx, run.ID)
			if err != nil || current.Control != "cancel" || current.State == Succeeded {
				t.Fatal("result resurrected cancelled Run", current, err)
			}
		})
	}
}

func TestHarnessTextProposalHandoffActualUndoBeforeResultAndLaterUndo(t *testing.T) {
	for _, resultFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "undo-before-result", true: "undo-after-first-result"}[resultFirst], func(t *testing.T) {
			a, store, actor, run, p := textHandoffFixture(t)
			ctx := context.Background()
			textBind(t, a, run, p)
			if _, err := store.Execute(ctx, actor, p.ProposedCommand); err != nil {
				t.Fatal(err)
			}
			in := textResultRequest(p)
			if resultFirst {
				result, err := a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, in)
				if err != nil || result.Decision != "accepted" {
					t.Fatal(result, err)
				}
			}
			undo, err := store.PreviewTextRevisionUndo(ctx, actor, run.Scope.ProjectID, run.Scope.BranchID, p.ProposedCommand.CommandID)
			if err != nil {
				t.Fatal(err)
			}
			command := domain.Command{CommandID: uuid.NewString(), Type: "content.revision.undo", SchemaVersion: 1, WorkspaceID: actor.WorkspaceID, ProjectID: run.Scope.ProjectID, BranchID: run.Scope.BranchID, Actor: domain.Actor{Kind: "user", ID: actor.UserID}, Scope: undo.CommandScope, ExpectedRevisions: undo.ExpectedRevisions, Payload: marshal(map[string]any{"commandId": p.ProposedCommand.CommandID, "expectedUndoDigest": undo.Plan.Digest}), CorrelationID: uuid.NewString()}
			if _, err = store.Execute(ctx, actor, command); err != nil {
				t.Fatal(err)
			}
			result, err := a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, in)
			if err != nil || result.Decision != "accepted_then_undone" {
				t.Fatal(result, err)
			}
			receipt, ok := result.Receipt.(data.TextRevisionAcceptedReceipt)
			if !ok || receipt.UndoneBy == nil || *receipt.UndoneBy != command.CommandID {
				t.Fatal("actual undo receipt omitted")
			}
		})
	}
}

func TestHarnessTextProposalHandoffActualABARejectionAndMismatchedReceipt(t *testing.T) {
	a, store, actor, run, p := textHandoffFixture(t)
	ctx := context.Background()
	textBind(t, a, run, p)
	target := run.TextRevisionSelection.Sources[0]
	for i, text := range []string{"人工临时改动", target.Text} {
		command := domain.Command{CommandID: uuid.NewString(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: actor.WorkspaceID, ProjectID: run.Scope.ProjectID, BranchID: run.Scope.BranchID, Actor: domain.Actor{Kind: "user", ID: actor.UserID}, Scope: domain.Scope{EntityIDs: []string{target.Target.ResourceID}}, ExpectedRevisions: map[string]int64{target.Target.ResourceID: int64(i + 1)}, Payload: marshal(map[string]any{"id": target.Target.ResourceID, "content": text}), CorrelationID: uuid.NewString()}
		if _, err := store.Execute(ctx, actor, command); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Execute(ctx, actor, p.ProposedCommand); err == nil {
		t.Fatal("ABA applied stale proposal")
	}
	result, err := a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, textResultRequest(p))
	if err != nil || result.Decision != "rejected" || result.RunState != Failed {
		t.Fatal(result, err)
	}
	reader := a.Repo.ReadTextRevisionReceipt
	a.Repo.ReadTextRevisionReceipt = func(c context.Context, s Scope, id string) (TextRevisionReceiptProof, error) {
		proof, e := reader(c, s, id)
		if e == nil {
			proof.Rejected.Request.CorrelationID = uuid.NewString()
		}
		return proof, e
	}
	_, err = a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, textResultRequest(p))
	textProposalError(t, err, "TEXT_REVISION_RESULT_CONFLICT")
}

func TestHarnessTextProposalPublicProjectionHasFixedLowerCamelSources(t *testing.T) {
	_, store, _, run, _ := textProposalFixture(t)
	ctx := context.Background()
	source := run.TextRevisionSelection.Sources[0]
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET title='later-title' WHERE id=$1`, source.Target.ResourceID); err != nil {
		t.Fatal(err)
	}
	raw := marshal(publicRuntimeValue(run))
	if strings.Contains(string(raw), `"Sources"`) || strings.Contains(string(raw), `"Text"`) || strings.Contains(string(raw), "later-title") {
		t.Fatal("internal or latest source leaked")
	}
	var view struct {
		Selection TextRevisionSelectionView `json:"textRevisionSelection"`
	}
	if err := json.Unmarshal(raw, &view); err != nil || len(view.Selection.Sources) != 1 || view.Selection.Sources[0].Before != source.Text || view.Selection.Sources[0].OwnerEntityID != source.OwnerEntityID {
		t.Fatal(view, err)
	}
	frozen := *run.TextRevisionSelection
	document, owner := uuid.NewString(), uuid.NewString()
	target := domain.SpeechRevisionTarget{DocumentID: document, SegmentID: uuid.NewString()}
	frozen.SpeechSources = []domain.TextRevisionSpeechSource{{Target: target, Revision: 7, LinkedTargets: []domain.TextRevisionTarget{source.Target}}}
	frozen.SpeechOwners = []domain.TextRevisionSpeechOwner{{DocumentID: document, OwnerEntityID: owner, Label: "原配音标题"}}
	speech := textRevisionSelectionView(frozen).SpeechSources[0]
	if speech.OwnerEntityID != owner || speech.Label != "原配音标题" || speech.Revision != 7 {
		t.Fatal("speech owner was guessed")
	}
}

func TestHarnessTextProposalLateWorkflowTransitionPreservesObservedTerminalResult(t *testing.T) {
	a, store, actor, run, p := textHandoffFixture(t)
	ctx := context.Background()
	textBind(t, a, run, p)
	if _, err := store.Execute(ctx, actor, p.ProposedCommand); err != nil {
		t.Fatal(err)
	}
	result, err := a.Repo.RecordTextRevisionResult(ctx, run.ID, p.ID, textResultRequest(p))
	if err != nil || result.RunState != Succeeded {
		t.Fatal(result, err)
	}
	before, err := a.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	// This is the exact late activity issued by Creative after ExecuteStep has
	// already persisted its proposal and later returns requires_input.
	late, err := a.SetState(ctx, StateChange{RunID: run.ID, State: WaitingInput, Reason: "late original model step"})
	if err != nil || late.State != Succeeded || late.TextRevisionSelection != nil {
		t.Fatal("late activity failed/resurrected/leaked payload", late, err)
	}
	inspected, err := a.Inspect(ctx, run.ID)
	if err != nil || !inspected.State.Terminal() {
		t.Fatal("workflow cannot finish on next inspection", inspected, err)
	}
	after, err := a.Repo.Get(ctx, run.ID)
	if err != nil || after.Revision != before.Revision || after.Reason != before.Reason {
		t.Fatal("terminal fact mutated", after, err)
	}
	_, err = a.Repo.Transition(ctx, run.ID, WaitingInput, "direct transition must remain forbidden")
	textProposalError(t, err, "STATE_CONFLICT")
	legacy := run
	legacy.ID = uuid.NewString()
	legacy.SessionID = uuid.NewString()
	legacy.TextRevisionSelection = nil
	if err = a.Repo.Create(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Transition(ctx, legacy.ID, Failed, "legacy failed"); err != nil {
		t.Fatal(err)
	}
	_, err = a.SetState(ctx, StateChange{RunID: legacy.ID, State: WaitingInput})
	textProposalError(t, err, "STATE_CONFLICT")
}
