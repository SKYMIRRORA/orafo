// Package workflows contains only deterministic Temporal orchestration.
package workflows

import (
	"fmt"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/harness"
	"time"
)

const TaskQueue = "orafo-creative"
const SignalName = "orafo.control.v1"
const WorkflowName = "orafo.creative.v1"

type CreativeInput struct {
	RunID    string `json:"runId"`
	Personal bool   `json:"personal,omitempty"`
}

func Creative(ctx workflow.Context, input CreativeInput) error {
	workflow.GetVersion(ctx, "creative-runtime-v1", workflow.DefaultVersion, 1)
	// Replaying an existing scheduled activity retains its original timeout.
	// Only the new version selects the longer synchronous-image window.
	imageDeadlineVersion := workflow.GetVersion(ctx, "creative-image-deadline-v2", workflow.DefaultVersion, 1)
	control := workflow.GetSignalChannel(ctx, SignalName)
	activityCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 4 * time.Minute, ScheduleToCloseTimeout: 8 * time.Minute, HeartbeatTimeout: 20 * time.Second, WaitForCancellation: true, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
	// Control activities share the bounded worker with provider calls. Waiting
	// for a free slot is not a DB failure: a 3-minute ScheduleToClose implicitly
	// imposed a non-retryable ScheduleToStart timeout and closed queued Runs.
	// Keep actual DB execution/retries bounded, without a queue-wait deadline.
	dbCtx := workflow.WithActivityOptions(ctx, controlActivityOptions())
	set := func(state harness.State, reason string) error {
		return workflow.ExecuteActivity(dbCtx, "RuntimeSetState", harness.StateChange{RunID: input.RunID, State: state, Reason: reason}).Get(dbCtx, nil)
	}
	var completed *harness.StepResult
	var completedPlan int64
	var pendingStep int
	for iteration := 0; iteration < 256; iteration++ {
		var run harness.Run
		if err := workflow.ExecuteActivity(dbCtx, "RuntimeInspect", input.RunID).Get(dbCtx, &run); err != nil {
			return err
		}
		if run.State.Terminal() {
			return nil
		}
		if run.Control == "cancel" {
			if run.State == harness.Running || run.State == harness.Pausing || run.State == harness.WaitingExternal || run.State == harness.Paused {
				if err := set(harness.CancelRequested, "Stopping local advancement; external costs and candidates are retained"); err != nil {
					return err
				}
			}
			return set(harness.Cancelled, "Cancelled locally; provider cancellation and billing may remain unconfirmed")
		}
		if run.Control == "pause" {
			if run.State == harness.Running {
				if err := set(harness.Pausing, "Stopping at a safe boundary"); err != nil {
					return err
				}
			}
			if run.State != harness.Paused {
				if err := set(harness.Paused, "Paused by user; existing requests are unchanged"); err != nil {
					return err
				}
			}
			var message string
			control.Receive(ctx, &message)
			continue
		}
		if run.State == harness.Paused || run.State == harness.WaitingInput || run.State == harness.WaitingApproval || run.State == harness.WaitingExternal || run.State == harness.Interrupted {
			var message string
			control.Receive(ctx, &message)
			continue
		}
		if completed != nil && completedPlan == run.PlanRevision {
			if err := set(harness.Running, ""); err != nil {
				return err
			}
			var finished harness.Run
			reason := "Required output is registered as a candidate; adoption and review are separate"
			if input.Personal {
				reason = "本轮答复已保存；图片提案和制作结果单独核对"
			}
			if err := workflow.ExecuteActivity(dbCtx, "RuntimeSetState", harness.StateChange{RunID: input.RunID, State: harness.Succeeded, Reason: reason}).Get(dbCtx, &finished); err != nil {
				return err
			}
			if finished.State != harness.Succeeded {
				continue
			}
			return nil
		}
		if err := set(harness.Running, ""); err != nil {
			return err
		}
		next := run.Step + 1
		if pendingStep > 0 {
			next = pendingStep
		}
		var step harness.StepResult
		// Provider activities are never automatically retried; durable attempt recovery decides what is safe.
		executeCtx := activityCtx
		if run.Modality == "image" && imageDeadlineVersion == 1 {
			executeCtx = workflow.WithActivityOptions(ctx, imageActivityOptions())
		}
		future := workflow.ExecuteActivity(executeCtx, "RuntimeExecuteStep", harness.StepInput{RunID: input.RunID, Step: next})
		if err := future.Get(executeCtx, &step); err != nil {
			_ = set(harness.Interrupted, "Worker or provider response was interrupted; explicit resume reconciles the existing operation")
			pendingStep = next
			continue
		}
		pendingStep = 0
		switch step.Outcome {
		case "completed":
			completed = &step
			completedPlan = run.PlanRevision
		case "continue", "controlled":
		case "unknown_outcome":
			if err := set(harness.WaitingExternal, step.Reason); err != nil {
				return err
			}
		case "requires_input":
			pendingStep = next
			if err := set(harness.WaitingInput, step.Reason); err != nil {
				return err
			}
		case "blocked":
			pendingStep = next
			if err := set(harness.Pausing, step.Reason); err != nil {
				return err
			}
			if err := set(harness.Paused, step.Reason); err != nil {
				return err
			}
		case "failed":
			return set(harness.Failed, step.Reason)
		default:
			return fmt.Errorf("unknown activity outcome %q", step.Outcome)
		}
	}
	return set(harness.Interrupted, "Control history limit reached; start a linked follow-up run")
}

func imageActivityOptions() workflow.ActivityOptions {
	// The image HTTP cap is at most 10m. Leave 2m for material preparation,
	// decoding, durable spool and settlement, without changing other modalities.
	return workflow.ActivityOptions{StartToCloseTimeout: 12 * time.Minute, ScheduleToCloseTimeout: 16 * time.Minute, HeartbeatTimeout: 20 * time.Second, WaitForCancellation: true, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}}
}

func controlActivityOptions() workflow.ActivityOptions {
	return workflow.ActivityOptions{StartToCloseTimeout: 30 * time.Second, RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, MaximumInterval: 10 * time.Second, MaximumAttempts: 5}}
}
