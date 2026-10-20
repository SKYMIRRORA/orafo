package workflows

import (
	"context"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/harness"
	"testing"
	"time"
)

func TestCreativeImageDeadlineVersionAndOtherModalities(t *testing.T) {
	for _, tc := range []struct {
		name, modality string
		version        workflow.Version
		start, total   time.Duration
	}{{"future-image", "image", 1, 12 * time.Minute, 16 * time.Minute}, {"historical-image", "image", workflow.DefaultVersion, 4 * time.Minute, 8 * time.Minute}, {"text-unchanged", "text", 1, 4 * time.Minute, 8 * time.Minute}, {"video-unchanged", "video", 1, 4 * time.Minute, 8 * time.Minute}, {"speech-unchanged", "speech", 1, 4 * time.Minute, 8 * time.Minute}} {
		t.Run(tc.name, func(t *testing.T) {
			run := harness.Run{ID: "original-" + tc.name, Modality: tc.modality, State: harness.Queued, PlanRevision: 1}
			env, _ := testEnv(t, &run, "completed")
			env.OnGetVersion("creative-image-deadline-v2", workflow.DefaultVersion, 1).Return(tc.version)
			calls := 0
			env.RegisterActivityWithOptions(func(ctx context.Context, in harness.StepInput) (harness.StepResult, error) {
				calls++
				info := activity.GetInfo(ctx)
				if info.StartToCloseTimeout != tc.start || info.ScheduleToCloseTimeout != tc.total || info.HeartbeatTimeout != 20*time.Second || info.Attempt != 1 || in.RunID != run.ID {
					t.Fatalf("wrong activity budget/identity: %+v", info)
				}
				run.Step = in.Step
				return harness.StepResult{Outcome: "completed", Step: in.Step}, nil
			}, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
			env.ExecuteWorkflow(Creative, CreativeInput{RunID: run.ID})
			if err := env.GetWorkflowError(); err != nil || calls != 1 || run.State != harness.Succeeded {
				t.Fatal("workflow did not settle one original attempt", calls, run.State, err)
			}
		})
	}
	options := imageActivityOptions()
	if options.RetryPolicy == nil || options.RetryPolicy.MaximumAttempts != 1 || !options.WaitForCancellation {
		t.Fatal("longer image timeout added retries or detached cancellation")
	}
}
