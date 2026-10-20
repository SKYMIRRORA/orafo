package media

import (
	"errors"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"testing"
)

func TestPictureV3WorkflowUsesOnlyVersionedActivityAndFinalizer(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	act := &PlanActivitiesV3{}
	legacy := &Activities{}
	env.RegisterActivityWithOptions(act.Execute, activity.RegisterOptions{Name: "MediaPlanExportV3"})
	env.RegisterActivityWithOptions(legacy.FinalizeFailure, activity.RegisterOptions{Name: "MediaPlanExportV3FinalizeFailure"})
	env.OnActivity("MediaPlanExportV3", mock.Anything, "v3-fixed").Return(errors.New("disconnected")).Times(3)
	env.OnActivity("MediaPlanExportV3FinalizeFailure", mock.Anything, "v3-fixed", "failed", mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(PlanExportWorkflowV3, "v3-fixed")
	if env.GetWorkflowError() == nil {
		t.Fatal("failed render completed")
	}
	env.AssertExpectations(t)
}
