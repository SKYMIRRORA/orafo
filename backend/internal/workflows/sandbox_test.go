package workflows

import (
	"context"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"orafo/internal/harness"
	"testing"
	"time"
)

func sandboxWorkflowFixture(t *testing.T, run *harness.Run, step func() harness.StepResult) (*testsuite.TestWorkflowEnvironment, *int) {
	t.Helper()
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	stops := new(int)
	env.RegisterActivityWithOptions(func(context.Context, string) (harness.Run, error) { return *run, nil }, activity.RegisterOptions{Name: "RuntimeInspect"})
	env.RegisterActivityWithOptions(func(_ context.Context, in harness.StateChange) (harness.Run, error) {
		if (in.State == harness.Running || in.State == harness.Succeeded) && run.Control != "" {
			return *run, nil
		}
		if !harness.TransitionAllowed(run.State, in.State) {
			t.Errorf("invalid state transition %s→%s", run.State, in.State)
		}
		run.State = in.State
		return *run, nil
	}, activity.RegisterOptions{Name: "RuntimeSetState"})
	env.RegisterActivityWithOptions(func(context.Context, string) (harness.StepResult, error) { return step(), nil }, activity.RegisterOptions{Name: "SandboxStep"})
	env.RegisterActivityWithOptions(func(context.Context, string) error { *stops++; return nil }, activity.RegisterOptions{Name: "SandboxStop"})
	return env, stops
}
func TestSandboxWorkflowCancelWinsAfterReportPublication(t *testing.T) {
	run := harness.Run{ID: "fixture", State: harness.Queued, PlanRevision: 1}
	calls := 0
	env, stops := sandboxWorkflowFixture(t, &run, func() harness.StepResult {
		calls++
		run.Control = "cancel"
		return harness.StepResult{Outcome: "completed"}
	})
	env.ExecuteWorkflow(Sandbox, CreativeInput{RunID: run.ID})
	if e := env.GetWorkflowError(); e != nil {
		t.Fatal(e)
	}
	if run.State != harness.Cancelled || *stops != 1 || calls != 1 {
		t.Fatal(run, *stops, calls)
	}
}
func TestSandboxWorkflowPausedNeedsExplicitResume(t *testing.T) {
	run := harness.Run{ID: "fixture", State: harness.Running, Control: "pause", PlanRevision: 1}
	calls := 0
	env, _ := sandboxWorkflowFixture(t, &run, func() harness.StepResult { calls++; return harness.StepResult{Outcome: "completed"} })
	env.RegisterDelayedCallback(func() {
		if calls != 0 || run.State != harness.Paused {
			t.Fatal("pause did not fence execution")
		}
		env.SignalWorkflow(SignalName, "late-signal")
	}, time.Second)
	env.RegisterDelayedCallback(func() {
		if calls != 0 {
			t.Fatal("late signal resumed")
		}
		run.Control = ""
		run.State = harness.Queued
		env.SignalWorkflow(SignalName, "explicit-resume")
	}, 2*time.Second)
	env.ExecuteWorkflow(Sandbox, CreativeInput{RunID: run.ID})
	if e := env.GetWorkflowError(); e != nil {
		t.Fatal(e)
	}
	if run.State != harness.Succeeded || calls != 1 {
		t.Fatal(run, calls)
	}
}

func TestSandboxWorkflowInterruptedPauseCanStillResume(t *testing.T) {
	run := harness.Run{ID: "fixture", State: harness.Interrupted, Control: "pause", PlanRevision: 1}
	calls := 0
	env, _ := sandboxWorkflowFixture(t, &run, func() harness.StepResult { calls++; return harness.StepResult{Outcome: "completed"} })
	env.RegisterDelayedCallback(func() {
		if calls != 0 {
			t.Fatal("interrupted pause executed")
		}
		run.Control = ""
		run.State = harness.Queued
		env.SignalWorkflow(SignalName, "explicit-resume")
	}, time.Second)
	env.ExecuteWorkflow(Sandbox, CreativeInput{RunID: run.ID})
	if e := env.GetWorkflowError(); e != nil {
		t.Fatal(e)
	}
	if run.State != harness.Succeeded || calls != 1 {
		t.Fatal(run, calls)
	}
}
