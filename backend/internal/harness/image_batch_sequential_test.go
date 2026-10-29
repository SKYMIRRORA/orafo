package harness

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
)

func sequentialBatch(t *testing.T, f *imageBatchFixture, n int) ImageBatchCreateRequest {
	t.Helper()
	f.tier(t, "yuhua")
	in := f.body(t, n)
	in.ExecutionPolicy = "sequential-v1"
	got := batchReceipt(t, f.post(t, in))
	if got.State != "accepted" || len(got.Children) != n {
		t.Fatal(got)
	}
	return in
}

func captureBatchStarts(f *imageBatchFixture) *[]string {
	started := []string{}
	tc := &mocks.Client{}
	tc.On("ExecuteWorkflow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, nil).Run(func(args mock.Arguments) { started = append(started, args.Get(1).(client.StartWorkflowOptions).ID) })
	f.svc.Temporal = tc
	return &started
}

func TestImageBatchSequentialOriginalQuoteDispatchAndRecovery(t *testing.T) {
	f := newImageBatchFixture(t)
	in := sequentialBatch(t, f, 3)
	started := captureBatchStarts(f)
	ctx := context.Background()
	for i, item := range in.Items {
		for j := 0; j < 3; j++ {
			if err := f.svc.DispatchOnce(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if len(*started) != i+1 || (*started)[i] != "orafo-run-"+item.ID {
			t.Fatal("later original child started early", *started)
		}
		if _, err := f.a.Repo.Transition(ctx, item.ID, Running, ""); err != nil {
			t.Fatal(err)
		}
		out, err := f.a.ExecuteStep(ctx, StepInput{RunID: item.ID, Step: 1})
		if err != nil || out.Outcome != "completed" || int(f.calls.Load()) != i+1 {
			t.Fatal(out, err, f.calls.Load())
		}
		// A receipt and settled hold do not bypass the predecessor's final
		// successful Run transition / artifact publication gate.
		if err = f.svc.DispatchOnce(ctx); err != nil {
			t.Fatal(err)
		}
		if len(*started) != i+1 {
			t.Fatal("next started before prior Run completed", *started)
		}
		if _, err = f.a.Repo.Transition(ctx, item.ID, Succeeded, ""); err != nil {
			t.Fatal(err)
		}
	}
	var credits int64
	var attempts int
	if err := f.store.Pool.QueryRow(ctx, `SELECT COALESCE(sum(settled_credits),0),count(*) FROM billing_holds`).Scan(&credits, &attempts); err != nil || credits != in.ExpectedQuote.Credits || attempts != 3 {
		t.Fatal("batch exceeded or lost approved total", credits, attempts, err)
	}
	original := batchReceipt(t, f.get(t, in.BatchID))
	replay := batchReceipt(t, f.post(t, in))
	if original.RequestDigest != replay.RequestDigest || len(replay.Children) != 3 || replay.Children[2].RunID != in.Items[2].ID {
		t.Fatal("original identity recovery changed")
	}
	if err := f.svc.DispatchOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(*started) != 3 || f.calls.Load() != 3 {
		t.Fatal("original GET/replay redispatched")
	}
	in.ExecutionPolicy = ""
	if rec := f.post(t, in); rec.Code != 409 {
		t.Fatal("same batch accepted a different scheduling policy", rec.Code, rec.Body.String())
	}
}

func TestImageBatchSequentialUnknownStopsNeverDispatchedTails(t *testing.T) {
	f := newImageBatchFixture(t)
	in := sequentialBatch(t, f, 3)
	started := captureBatchStarts(f)
	ctx := context.Background()
	if err := f.svc.DispatchOnce(ctx); err != nil {
		t.Fatal(err)
	}
	f.unknown.Store(true)
	if _, err := f.a.Repo.Transition(ctx, in.Items[0].ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.ExecuteStep(ctx, StepInput{RunID: in.Items[0].ID, Step: 1}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DispatchOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(*started) != 1 || f.calls.Load() != 1 {
		t.Fatal("unknown advanced sequence", *started, f.calls.Load())
	}
	for _, item := range in.Items[1:] {
		run, err := f.a.Repo.Get(ctx, item.ID)
		if err != nil || run.State != Cancelled || !strings.Contains(run.Reason, "未派发") {
			t.Fatal("tail not visibly stopped", run.State, run.Reason, err)
		}
		var attempts int
		if err = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, item.ID).Scan(&attempts); err != nil || attempts != 0 {
			t.Fatal("tail invented attempt", attempts, err)
		}
	}
	var held, slots int
	if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM billing_holds WHERE status='held'),(SELECT count(*) FROM billing_inflight WHERE action='generation')`).Scan(&held, &slots); err != nil || held != 1 || slots != 1 {
		t.Fatal("original unknown accounting changed", held, slots, err)
	}
	if _, err := f.a.ExecuteStep(ctx, StepInput{RunID: in.Items[0].ID, Step: 1}); err != nil {
		t.Fatal(err)
	}
	if f.calls.Load() != 1 {
		t.Fatal("unknown was resent")
	}
	if got := batchReceipt(t, f.get(t, in.BatchID)); len(got.Children) != 3 {
		t.Fatal("stopped batch lost original members")
	}
}

func TestImageBatchSequentialDirectOutOfOrderAndStops(t *testing.T) {
	for _, kind := range []string{"out-of-order", "cancel", "pause", "failed"} {
		t.Run(kind, func(t *testing.T) {
			f := newImageBatchFixture(t)
			in := sequentialBatch(t, f, 2)
			ctx := context.Background()
			if kind == "out-of-order" {
				if _, err := f.a.Repo.Transition(ctx, in.Items[1].ID, Running, ""); err != nil {
					t.Fatal(err)
				}
				_, _ = f.a.ExecuteStep(ctx, StepInput{RunID: in.Items[1].ID, Step: 1})
				if f.calls.Load() != 0 {
					t.Fatal("direct execution bypassed ordering")
				}
				return
			}
			if kind == "failed" {
				if _, err := f.a.Repo.Transition(ctx, in.Items[0].ID, Failed, "fixture certified no send"); err != nil {
					t.Fatal(err)
				}
			} else {
				run, err := f.a.Repo.Get(ctx, in.Items[0].ID)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.a.Repo.AcceptInput(ctx, Input{RunID: run.ID, MessageID: uuid.NewString(), Kind: kind, ExpectedPlanRevision: run.PlanRevision}); err != nil {
					t.Fatal(err)
				}
			}
			if err := f.a.Repo.stopSequentialImageBatchTails(ctx); err != nil {
				t.Fatal(err)
			}
			tail, err := f.a.Repo.Get(ctx, in.Items[1].ID)
			if err != nil || tail.State != Cancelled || f.calls.Load() != 0 {
				t.Fatal("stop did not prevent tail", tail.State, err)
			}
		})
	}
}

func TestImageBatchSequentialPolicyWireIsClosedAndFrozen(t *testing.T) {
	f := newImageBatchFixture(t)
	in := f.body(t, 2)
	f.tier(t, "yuhua")
	for _, policy := range []any{nil, "parallel-v2", "sequential-v1 ", true} {
		var body map[string]any
		_ = json.Unmarshal(imageBatchTestWire(in), &body)
		body["executionPolicy"] = policy
		if got := f.postRaw(t, marshal(body)); got.Code != 400 {
			t.Fatal("invalid policy accepted", policy, got.Code, got.Body.String())
		}
	}
	// Legacy omission is preserved verbatim and remains concurrently startable.
	got := batchReceipt(t, f.post(t, in))
	if strings.Contains(string(got.Request), "executionPolicy") {
		t.Fatal("legacy request was rewritten")
	}
	started := captureBatchStarts(f)
	for i := 0; i < 2; i++ {
		if err := f.svc.DispatchOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(*started) != 2 {
		t.Fatal("legacy batch scheduling changed", *started)
	}
}

func TestImageBatchSequentialRevocationAfterFirstSuccessStopsRemainingCalls(t *testing.T) {
	f := newImageBatchFixture(t)
	in := sequentialBatch(t, f, 3)
	ctx := context.Background()
	started := captureBatchStarts(f)
	if err := f.svc.DispatchOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.Repo.Transition(ctx, in.Items[0].ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if out, err := f.a.ExecuteStep(ctx, StepInput{RunID: in.Items[0].ID, Step: 1}); err != nil || out.Outcome != "completed" {
		t.Fatal(out, err)
	}
	if _, err := f.a.Repo.Transition(ctx, in.Items[0].ID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DispatchOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(*started) != 2 {
		t.Fatal("next original workflow did not reach its authorization check")
	}
	if _, err := f.a.Repo.Transition(ctx, in.Items[1].ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	_, _ = f.a.ExecuteStep(ctx, StepInput{RunID: in.Items[1].ID, Step: 1})
	if f.calls.Load() != 1 {
		t.Fatal("revoked member sent a later provider request", f.calls.Load())
	}
	if _, err := f.a.Repo.Transition(ctx, in.Items[1].ID, Failed, "AUTH_REVOKED"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DispatchOnce(ctx); err != nil {
		t.Fatal(err)
	}
	tail, err := f.a.Repo.Get(ctx, in.Items[2].ID)
	if err != nil || tail.State != Cancelled || len(*started) != 2 {
		t.Fatal("revocation advanced the remaining tail", tail.State, err)
	}
}
