package workflows

import (
	"context"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"strings"
	"testing"
	"time"
)

func testEnv(t *testing.T, run *harness.Run, outcome string) (*testsuite.TestWorkflowEnvironment, *int) {
	t.Helper()
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	calls := new(int)
	env.RegisterActivityWithOptions(func(context.Context, string) (harness.Run, error) { return *run, nil }, activity.RegisterOptions{Name: "RuntimeInspect"})
	env.RegisterActivityWithOptions(func(_ context.Context, in harness.StateChange) (harness.Run, error) {
		if !harness.TransitionAllowed(run.State, in.State) {
			t.Fatalf("invalid transition %s -> %s", run.State, in.State)
		}
		run.State = in.State
		run.Reason = in.Reason
		return *run, nil
	}, activity.RegisterOptions{Name: "RuntimeSetState"})
	env.RegisterActivityWithOptions(func(_ context.Context, in harness.StepInput) (harness.StepResult, error) {
		*calls++
		run.Step = in.Step
		return harness.StepResult{Outcome: outcome, Step: in.Step, Result: gateway.Result{Text: "MOCK WORKFLOW OUTPUT", ArtifactRefs: []string{"test:artifact"}}}, nil
	}, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	return env, calls
}
func TestPauseNeedsExplicitResumeEvenWithLateSignal(t *testing.T) {
	run := harness.Run{ID: "test-run", State: harness.Paused, Control: "pause", PlanRevision: 1}
	env, calls := testEnv(t, &run, "completed")
	env.RegisterDelayedCallback(func() {
		if *calls != 0 || run.State != harness.Paused {
			t.Fatal("paused workflow dispatched")
		}
		env.SignalWorkflow(SignalName, "late-provider-receipt")
	}, time.Second)
	env.RegisterDelayedCallback(func() {
		if *calls != 0 || run.State != harness.Paused {
			t.Fatal("late signal resumed paused workflow")
		}
		run.State = harness.Queued
		run.Control = ""
		env.SignalWorkflow(SignalName, "explicit-resume")
	}, 2*time.Second)
	env.ExecuteWorkflow(Creative, CreativeInput{RunID: run.ID})
	if e := env.GetWorkflowError(); e != nil {
		t.Fatal(e)
	}
	if run.State != harness.Succeeded || *calls != 1 {
		t.Fatalf("state %s calls %d", run.State, *calls)
	}
}
func TestUnknownOutcomeWaitsAndCanCancelWithoutResubmit(t *testing.T) {
	run := harness.Run{ID: "unknown-run", State: harness.Queued, PlanRevision: 1}
	env, calls := testEnv(t, &run, "unknown_outcome")
	env.RegisterDelayedCallback(func() {
		if *calls != 1 || run.State != harness.WaitingExternal {
			t.Fatalf("unknown did not remain waiting: %s calls %d", run.State, *calls)
		}
		run.Control = "cancel"
		env.SignalWorkflow(SignalName, "cancel")
	}, time.Second)
	env.ExecuteWorkflow(Creative, CreativeInput{RunID: run.ID})
	if e := env.GetWorkflowError(); e != nil {
		t.Fatal(e)
	}
	if run.State != harness.Cancelled || *calls != 1 {
		t.Fatal("unknown provider request resubmitted")
	}
}

func TestCancelBeforeFirstInspectBecomesCancelledWithoutProviderCall(t *testing.T) {
	run := harness.Run{ID: "cancel-first-run", State: harness.Queued, Control: "cancel", PlanRevision: 1}
	env, calls := testEnv(t, &run, "completed")
	env.ExecuteWorkflow(Creative, CreativeInput{RunID: run.ID})
	if e := env.GetWorkflowError(); e != nil {
		t.Fatal(e)
	}
	if run.State != harness.Cancelled || *calls != 0 {
		t.Fatalf("state %s provider-step calls %d", run.State, *calls)
	}
}

func TestPersonalReplyCompletionDoesNotClaimACandidate(t *testing.T) {
	run := harness.Run{ID: "personal-completion", State: harness.Queued, PlanRevision: 1}
	env, calls := testEnv(t, &run, "completed")
	env.ExecuteWorkflow(Creative, CreativeInput{RunID: run.ID, Personal: true})
	if e := env.GetWorkflowError(); e != nil {
		t.Fatal(e)
	}
	if run.State != harness.Succeeded || *calls != 1 || !strings.Contains(run.Reason, "答复已保存") || strings.Contains(run.Reason, "candidate") {
		t.Fatal("personal reply claimed media delivery", run)
	}
}
