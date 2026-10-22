package workflows

import (
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/harness"
	"time"
)

const SandboxExecuteQueue = "orafo-sandbox-execute-v1"

// Sandbox inspection shares Run/input identity, but never occupies creative
// control/provider worker slots. An interrupted activity only queries its
// durable operation journal on explicit resume.
func Sandbox(ctx workflow.Context, input CreativeInput) error {
	db := workflow.WithActivityOptions(ctx, controlActivityOptions())
	exec := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{TaskQueue: SandboxExecuteQueue, StartToCloseTimeout: 4 * time.Minute, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
	signals := workflow.GetSignalChannel(ctx, SignalName)
	set := func(state harness.State, reason string) error {
		return workflow.ExecuteActivity(db, "RuntimeSetState", harness.StateChange{RunID: input.RunID, State: state, Reason: reason}).Get(db, nil)
	}
	for {
		var run harness.Run
		if e := workflow.ExecuteActivity(db, "RuntimeInspect", input.RunID).Get(db, &run); e != nil {
			return e
		}
		if run.State.Terminal() {
			return nil
		}
		if run.Control == "cancel" {
			_ = workflow.ExecuteActivity(exec, "SandboxStop", input.RunID).Get(exec, nil)
			if run.State == harness.Running || run.State == harness.Pausing || run.State == harness.Paused || run.State == harness.WaitingExternal {
				if e := set(harness.CancelRequested, "正在停止本地检查；不重发原操作"); e != nil {
					return e
				}
			}
			return set(harness.Cancelled, "已停止本地推进；执行环境终止与原检查回执单独核对")
		}
		if run.Control == "pause" {
			if run.State == harness.Running {
				if e := set(harness.Pausing, "正在暂停新动作"); e != nil {
					return e
				}
			}
			if run.State != harness.Interrupted {
				if e := set(harness.Paused, "已暂停新动作；原检查仍可查询"); e != nil {
					return e
				}
			}
			var message string
			signals.Receive(ctx, &message)
			continue
		}
		if run.State == harness.WaitingInput || run.State == harness.Interrupted || run.State == harness.Paused {
			var message string
			signals.Receive(ctx, &message)
			continue
		}
		if e := set(harness.Running, ""); e != nil {
			return e
		}
		var result harness.StepResult
		e := workflow.ExecuteActivity(exec, "SandboxStep", input.RunID).Get(exec, &result)
		if e != nil {
			if e = set(harness.Interrupted, "检查worker中断；继续时只核对原操作，不重新执行"); e != nil {
				return e
			}
			continue
		}
		switch result.Outcome {
		case "completed":
			var finished harness.Run
			reason := "技术报告与接触表已保存；未修改或采用作品"
			if run.SandboxInspection != nil && run.SandboxInspection.Purpose == harness.SandboxPythonPurpose {
				reason = "Python执行报告与声明结果已保存；未修改或采用作品"
			}
			if e = workflow.ExecuteActivity(db, "RuntimeSetState", harness.StateChange{RunID: input.RunID, State: harness.Succeeded, Reason: reason}).Get(db, &finished); e != nil {
				return e
			}
			if finished.State == harness.Succeeded {
				return nil
			}
			// A pause/cancel can win after publication. Observe the returned
			// authoritative state before closing the workflow.
		case "controlled":
		case "failed":
			return set(harness.Failed, result.Reason)
		default:
			if e = set(harness.WaitingInput, result.Reason); e != nil {
				return e
			}
		}
	}
}
