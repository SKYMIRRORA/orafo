package workflows

import (
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/harness"
	"sort"
	"time"
)

const ProductionWorkflowName = "orafo.production.v1"
const ProductionTaskWorkflowName = "orafo.production.task.v1"

type ProductionInput struct {
	PlanID string `json:"planId"`
}

func RegisterProduction(w worker.Worker, a *harness.Activities) {
	w.RegisterWorkflowWithOptions(Production, workflow.RegisterOptions{Name: ProductionWorkflowName})
	w.RegisterWorkflowWithOptions(ProductionTask, workflow.RegisterOptions{Name: ProductionTaskWorkflowName})
	w.RegisterActivityWithOptions(a.ProductionReconcile, activity.RegisterOptions{Name: "ProductionReconcile"})
	w.RegisterActivityWithOptions(a.ProductionExecuteLocal, activity.RegisterOptions{Name: "ProductionExecuteLocal"})
	w.RegisterActivityWithOptions(a.ProductionFinish, activity.RegisterOptions{Name: "ProductionFinish"})
	w.RegisterActivityWithOptions(a.ProductionChildFailed, activity.RegisterOptions{Name: "ProductionChildFailed"})
}
func Production(ctx workflow.Context, in ProductionInput) error {
	db := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 30 * time.Second, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 5}})
	futures := map[string]workflow.ChildWorkflowFuture{}
	dispatched := map[string]harness.ProductionDispatch{}
	for turn := 0; ; turn++ {
		keys := []string{}
		for id := range futures {
			keys = append(keys, id)
		}
		sort.Strings(keys)
		for _, id := range keys {
			if futures[id].IsReady() {
				if err := futures[id].Get(ctx, nil); err != nil {
					if e := workflow.ExecuteActivity(db, "ProductionChildFailed", dispatched[id]).Get(db, nil); e != nil {
						return e
					}
				}
				delete(futures, id)
				delete(dispatched, id)
			}
		}
		active := []string{}
		for id := range futures {
			active = append(active, id)
		}
		sort.Strings(active)
		var tick harness.ProductionTick
		if e := workflow.ExecuteActivity(db, "ProductionReconcile", harness.ProductionTickInput{PlanID: in.PlanID, ActiveRuns: active}).Get(db, &tick); e != nil {
			return e
		}
		for _, task := range tick.Dispatch {
			if _, ok := futures[task.RunID]; ok {
				continue
			}
			childCtx := workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{WorkflowID: "orafo-production-task-" + task.RunID, TaskQueue: workflow.GetInfo(ctx).TaskQueueName, ParentClosePolicy: enumspb.PARENT_CLOSE_POLICY_ABANDON, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
			futures[task.RunID] = workflow.ExecuteChildWorkflow(childCtx, ProductionTaskWorkflowName, task)
			dispatched[task.RunID] = task
		}
		if tick.Done && len(futures) == 0 {
			return nil
		}
		// Only continue when there are no attached children. Their histories and
		// external request relationships are never lost to a coordinator rollover.
		if turn >= 1000 && len(futures) == 0 {
			return workflow.NewContinueAsNewError(ctx, ProductionWorkflowName, in)
		}
		if e := workflow.Sleep(ctx, time.Second); e != nil {
			return e
		}
	}
}
func ProductionTask(ctx workflow.Context, in harness.ProductionDispatch) error {
	if in.Domain != nil && (in.Provider || (in.ExecutionKind != "creative-run" && !(in.ExecutionKind == "local-recipe" && (in.Domain.Kind == "series-adaptation-v1" || in.Domain.Kind == "interview-program-v1" || in.Domain.Kind == "long-video-recut-v1")))) {
		return temporal.NewNonRetryableApplicationError("invalid domain dispatch", "PRODUCTION_DOMAIN_DISPATCH_INVALID", nil)
	}
	db := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 2 * time.Minute, ScheduleToCloseTimeout: 10 * time.Minute, RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, MaximumAttempts: 5}})
	if in.Provider || in.Domain != nil && in.ExecutionKind == "creative-run" {
		child := workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{WorkflowID: "orafo-run-" + in.RunID, TaskQueue: workflow.GetInfo(ctx).TaskQueueName, ParentClosePolicy: enumspb.PARENT_CLOSE_POLICY_ABANDON, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
		if e := workflow.ExecuteChildWorkflow(child, WorkflowName, CreativeInput{RunID: in.RunID}).Get(ctx, nil); e != nil {
			return e
		}
		return workflow.ExecuteActivity(db, "ProductionFinish", in).Get(db, nil)
	}
	// Local operations are deterministic and artifact registration is idempotent;
	// retrying after a worker interruption cannot create a duplicate candidate.
	return workflow.ExecuteActivity(db, "ProductionExecuteLocal", in).Get(db, nil)
}
