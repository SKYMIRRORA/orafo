package media

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
)

func TestExportWorkflowPersistsFailureOnlyAfterRetryExhaustion(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	a := &Activities{}
	env.RegisterActivityWithOptions(a.Execute, activity.RegisterOptions{Name: "MediaExport"})
	env.RegisterActivityWithOptions(a.FinalizeFailure, activity.RegisterOptions{Name: "MediaExportFinalizeFailure"})
	env.OnActivity("MediaExport", mock.Anything, "render-id").Return(errors.New("temporary render failure")).Times(3)
	env.OnActivity("MediaExportFinalizeFailure", mock.Anything, "render-id", "failed", mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(ExportWorkflow, "render-id")
	if env.GetWorkflowError() == nil {
		t.Fatal("exhausted render incorrectly reported success")
	}
	env.AssertExpectations(t)
}

func TestExportWorkflowRecoveredAttemptNeverPersistsTerminalFailure(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	a := &Activities{}
	env.RegisterActivityWithOptions(a.Execute, activity.RegisterOptions{Name: "MediaExport"})
	env.RegisterActivityWithOptions(a.FinalizeFailure, activity.RegisterOptions{Name: "MediaExportFinalizeFailure"})
	env.OnActivity("MediaExport", mock.Anything, "render-id").Return(errors.New("worker disconnected")).Once()
	env.OnActivity("MediaExport", mock.Anything, "render-id").Return(nil).Once()
	env.ExecuteWorkflow(ExportWorkflow, "render-id")
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	env.AssertNotCalled(t, "MediaExportFinalizeFailure", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	env.AssertExpectations(t)
}
