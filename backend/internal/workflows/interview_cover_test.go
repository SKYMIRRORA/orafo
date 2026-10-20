package workflows

import (
	"context"
	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"testing"
)

func TestInterviewCoverWorkflowRoutesOriginalLocalCanvasOnly(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	handler := func(context.Context, harness.ProductionDispatch) (harness.ProductionTick, error) {
		return harness.ProductionTick{}, nil
	}
	env.RegisterActivityWithOptions(handler, activity.RegisterOptions{Name: "ProductionExecuteLocal"})
	id := domain.ID()
	d := harness.ProductionDispatch{TaskID: domain.ID(), RunID: domain.ID(), Generation: 1, ExecutionKind: "local-recipe", Domain: &harness.ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.InterviewMethodProfileV1, InvocationID: id, OperationID: domain.ID()}}
	d.Domain.ItemID = d.TaskID
	env.OnActivity("ProductionExecuteLocal", mock.Anything, d).Return(harness.ProductionTick{Done: true}, nil).Once()
	env.ExecuteWorkflow(ProductionTask, d)
	if !env.IsWorkflowCompleted() || env.GetWorkflowError() != nil {
		t.Fatal(env.GetWorkflowError())
	}
	env.AssertExpectations(t)
}
