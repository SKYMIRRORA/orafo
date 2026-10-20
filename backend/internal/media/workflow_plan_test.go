package media

import (
	"errors"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"testing"
)

func TestPlanExportRouteNeverSendsV2ToLegacy(t *testing.T) {
	for _, test := range []struct {
		raw, queue, name string
		bad              bool
	}{
		{`{"mode":"final","width":320,"height":180}`, TaskQueue, WorkflowName, false},
		{`{"schemaVersion":2,"mode":"final"}`, PlanTaskQueue, PlanWorkflowName, false},
		{`{"schemaVersion":3}`, PlanTaskQueueV3, PlanWorkflowNameV3, false},
		{`{"schemaVersion":4}`, PlanTaskQueueV4, PlanWorkflowNameV4, false},
		{`{"schemaVersion":5}`, "", "", true},
		{`not-json`, "", "", true},
	} {
		q, n, e := ExportRoute([]byte(test.raw))
		if (e != nil) != test.bad || q != test.queue || n != test.name {
			t.Fatalf("%s: %s %s %v", test.raw, q, n, e)
		}
	}
}
func TestPlanWorkflowRetryUsesOnlyV2ActivityAndFinalizer(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	act := &PlanActivities{}
	legacy := &Activities{}
	env.RegisterActivityWithOptions(act.Execute, activity.RegisterOptions{Name: "MediaPlanExport"})
	env.RegisterActivityWithOptions(legacy.FinalizeFailure, activity.RegisterOptions{Name: "MediaPlanExportFinalizeFailure"})
	env.OnActivity("MediaPlanExport", mock.Anything, "fixed-plan-id").Return(errors.New("temporary disconnect")).Times(3)
	env.OnActivity("MediaPlanExportFinalizeFailure", mock.Anything, "fixed-plan-id", "failed", mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(PlanExportWorkflow, "fixed-plan-id")
	if env.GetWorkflowError() == nil {
		t.Fatal("failed fixed render succeeded")
	}
	env.AssertExpectations(t)
}
