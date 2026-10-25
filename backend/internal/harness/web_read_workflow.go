package harness

import (
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"time"
)

type WebReadWorkflowInput struct {
	RunID string `json:"runId"`
}

func WebReadWorkflow(ctx workflow.Context, in WebReadWorkflowInput) error {
	db := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 20 * time.Second, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 3}})
	exec := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{TaskQueue: WebReadExecuteQueue, StartToCloseTimeout: 3 * time.Minute, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
	signals := workflow.GetSignalChannel(ctx, "orafo.control.v1")
	set := func(state State, reason string) error {
		return workflow.ExecuteActivity(db, "RuntimeSetState", StateChange{RunID: in.RunID, State: state, Reason: reason}).Get(db, nil)
	}
	for {
		var run Run
		if e := workflow.ExecuteActivity(db, "RuntimeInspect", in.RunID).Get(db, &run); e != nil {
			return e
		}
		if run.State.Terminal() {
			return nil
		}
		if run.Control == "cancel" {
			if run.State == Running || run.State == Pausing || run.State == Paused || run.State == WaitingExternal {
				if e := set(CancelRequested, "正在核对浏览容器终止"); e != nil {
					return e
				}
			}
			if e := workflow.ExecuteActivity(exec, "WebReadStop", in.RunID).Get(exec, nil); e != nil {
				if e = workflow.Sleep(ctx, 3*time.Second); e != nil {
					return e
				}
				continue
			}
			return set(Cancelled, "浏览器终止已核对；原操作不重发")
		}
		if run.Control == "pause" {
			if run.State == Running {
				if e := set(Pausing, "暂停新读取"); e != nil {
					return e
				}
			}
			if run.State != Interrupted {
				if e := set(Paused, "已暂停；继续时只查询原操作"); e != nil {
					return e
				}
			}
			var v string
			signals.Receive(ctx, &v)
			continue
		}
		if run.State == WaitingInput || run.State == Interrupted || run.State == Paused {
			var v string
			signals.Receive(ctx, &v)
			continue
		}
		if e := set(Running, ""); e != nil {
			return e
		}
		var result StepResult
		if e := workflow.ExecuteActivity(exec, "WebReadStep", in.RunID).Get(exec, &result); e != nil {
			if e = set(Interrupted, "浏览worker中断；继续只查原操作，不重新派发"); e != nil {
				return e
			}
			continue
		}
		switch result.Outcome {
		case "completed":
			var finished Run
			if e := workflow.ExecuteActivity(db, "RuntimeSetState", StateChange{RunID: in.RunID, State: Succeeded, Reason: "来源、正文与Chromium截图已保存；网页内容仅作低信任资料"}).Get(db, &finished); e != nil {
				return e
			}
			if finished.State == Succeeded {
				return nil
			}
		case "controlled":
		case "failed":
			return set(Failed, result.Reason)
		default:
			if e := set(WaitingInput, result.Reason); e != nil {
				return e
			}
		}
	}
}
