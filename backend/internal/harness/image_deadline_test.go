package harness

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/gateway"
)

type deadlinePendingTransport func(*http.Request) (*http.Response, error)

func (f deadlinePendingTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestImageHTTPDeadlineSettlesOriginalUnknownAndReplayDoesNotDispatch(t *testing.T) {
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	f.a.Gateway.ImageRequestTimeout = 50 * time.Millisecond
	var sends atomic.Int32
	f.a.Gateway.Client = &http.Client{Timeout: 180 * time.Second, Transport: deadlinePendingTransport(func(r *http.Request) (*http.Response, error) {
		sends.Add(1)
		if r.Method != http.MethodPost || r.Header.Get("X-Client-Request-Id") == "" {
			t.Error("original operation correlation missing")
		}
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	in := v.referenceRequest()
	run := f.start(t, in)
	for i := 0; i < 2; i++ {
		step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || step.Outcome != "unknown_outcome" {
			t.Fatal("HTTP deadline could not persist original unknown", step, err)
		}
		// A later deadline setting or configuration change is never permission
		// to send an unknown operation a second time.
		f.a.Gateway.ImageRequestTimeout = gateway.MaxImageRequestTimeout
		f.a.Gateway.ImageEditEndpoint += "/changed"
	}
	if sends.Load() != 1 || len(v.bodies) != 0 || v.ordinary != 0 || ctx.Err() != nil {
		t.Fatal("unknown sent again or parent settlement context expired", sends.Load())
	}
	attempt, err := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if err != nil || attempt.Status != "unknown_outcome" || attempt.Error == nil || attempt.Error.Code != "PROVIDER_OUTCOME_UNKNOWN" || attempt.Error.Retryable || attempt.Result.ProviderJob != nil || attempt.Result.ProviderRequestID != "" || len(attempt.Result.ArtifactRefs) != 0 {
		t.Fatal("unknown receipt was invented or incorrectly settled", attempt, err)
	}
	var status string
	var count int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("more than one durable attempt", count, err)
	}
	if err = f.s.Pool.QueryRow(ctx, `SELECT status FROM runtime_budget WHERE operation_id=$1`, attempt.OperationID).Scan(&status); err != nil || status != "pending_reconciliation" {
		t.Fatal("unknown was charged/released as if confirmed", status, err)
	}
	if _, err = f.a.loadSpool(attempt.OperationID); err == nil {
		t.Fatal("unknown acquired a fabricated result spool")
	}
}

func TestImageRunDeadlineNeverRenewsOriginalBudgetOrParentDeadline(t *testing.T) {
	created := time.Now().Add(-590 * time.Second)
	run := Run{Modality: "image", CreatedAt: created, Budget: Budget{MaxDurationSeconds: 600}}
	ctx, cancel := imageRunContext(context.Background(), run)
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok || !deadline.Equal(created.Add(600*time.Second)) || time.Until(deadline) > 10*time.Second {
		t.Fatal("image activity renewed the original Run budget")
	}
	parentDeadline := time.Now().Add(50 * time.Millisecond)
	parent, parentCancel := context.WithDeadline(context.Background(), parentDeadline)
	defer parentCancel()
	ctx, cancel = imageRunContext(parent, run)
	defer cancel()
	deadline, _ = ctx.Deadline()
	if !deadline.Equal(parentDeadline) {
		t.Fatal("image activity overrode an earlier control context")
	}
	parentCancel()
	if ctx.Err() != context.Canceled {
		t.Fatal("parent cancellation did not propagate")
	}
	run.CreatedAt = time.Now().Add(-601 * time.Second)
	ctx, cancel = imageRunContext(context.Background(), run)
	defer cancel()
	if ctx.Err() != context.DeadlineExceeded {
		t.Fatal("expired Run acquired a fresh HTTP budget")
	}
}
