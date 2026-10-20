package media

import (
	"context"
	"errors"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
	"time"
)

func TestPictureMotionV5WorkflowRetriesHaveDistinctFencedIDs(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetWorkerOptions(worker.Options{DeadlockDetectionTimeout: 10 * time.Second})
	execute := func(context.Context, string, string) error { return nil }
	finalize := func(context.Context, string, string, string, string) error { return nil }
	env.RegisterActivityWithOptions(execute, activity.RegisterOptions{Name: planActivityV5})
	env.RegisterActivityWithOptions(finalize, activity.RegisterOptions{Name: planFinalizeV5})
	attempts := []string{}
	env.OnActivity(planActivityV5, mock.Anything, mock.Anything, mock.Anything).Return(func(_ context.Context, _, attempt string) error {
		attempts = append(attempts, attempt)
		return errors.New("transient storage error")
	})
	env.OnActivity(planFinalizeV5, mock.Anything, mock.Anything, mock.Anything, "failed", mock.Anything).Return(func(_ context.Context, _, attempt, _, _ string) error {
		if len(attempts) != 3 || attempt != attempts[2] {
			t.Fatal("wrong failure fence", attempts, attempt)
		}
		return nil
	})
	env.ExecuteWorkflow(PlanExportWorkflowV5, domain.ID())
	if env.GetWorkflowError() == nil || len(attempts) != 3 {
		t.Fatalf("missing retries: attempts=%v workflow=%v", attempts, env.GetWorkflowError())
	}
	seen := map[string]bool{}
	for _, a := range attempts {
		if !domain.ValidID(a) || seen[a] {
			t.Fatal("retry attempt reused", attempts)
		}
		seen[a] = true
	}
	env.AssertExpectations(t)
}
func TestPictureMotionV5WorkflowInvalidDoesNotRetry(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetWorkerOptions(worker.Options{DeadlockDetectionTimeout: 10 * time.Second})
	execute := func(context.Context, string, string) error { return nil }
	finalize := func(context.Context, string, string, string, string) error { return nil }
	env.RegisterActivityWithOptions(execute, activity.RegisterOptions{Name: planActivityV5})
	env.RegisterActivityWithOptions(finalize, activity.RegisterOptions{Name: planFinalizeV5})
	env.OnActivity(planActivityV5, mock.Anything, mock.Anything, mock.Anything).Return(temporal.NewNonRetryableApplicationError("bad accepted identity", "MediaInvalid", nil)).Once()
	env.OnActivity(planFinalizeV5, mock.Anything, mock.Anything, mock.Anything, "failed", mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(PlanExportWorkflowV5, domain.ID())
	if env.GetWorkflowError() == nil {
		t.Fatal("invalid job succeeded")
	}
	env.AssertExpectations(t)
}

func TestPictureMotionV5RouteIdentity(t *testing.T) {
	for _, mode := range []string{"final", "animatic"} {
		q, w, e := ExportRoute([]byte(`{"kind":"render-plan-v5","schemaVersion":5,"mode":"` + mode + `"}`))
		if e != nil || q != PlanTaskQueueV5 || w != PlanWorkflowNameV5 {
			t.Fatal("wrong v5 route", q, w, e)
		}
	}
	for _, raw := range []string{`{"schemaVersion":5}`, `{"kind":"render-plan-v5","schemaVersion":4,"mode":"final"}`, `{"kind":"render-plan-v5","schemaVersion":5,"mode":"draft"}`, `{"kind":"render-plan-v5","schemaVersion":5}`} {
		if _, _, e := ExportRoute([]byte(raw)); e == nil {
			t.Fatal("ambiguous route admitted", raw)
		}
	}
	for _, id := range []string{"../escape", "00000000000040008000000000000001", "urn:uuid:00000000-0000-4000-8000-000000000001"} {
		if data.ValidRenderIDV5(id) {
			t.Fatal("noncanonical worker identity")
		}
		if _, e := planSpoolRootV5(t.TempDir(), id); e == nil {
			t.Fatal("noncanonical spool identity")
		}
	}
}
