package workflows

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

// Exercise the actual ProductionTask and Creative workflows. The activities
// below are explicitly synthetic boundary probes, not provider/media evidence.
// In particular this catches a workflow guard that rejects a valid dispatch
// before any of the separately tested domain activities can be reached.
type seriesDispatchProbe struct {
	mu                              sync.Mutex
	run                             harness.Run
	dispatch                        harness.ProductionDispatch
	inspect, execute, finish, local int
}

func newSeriesDispatchProbe(modality, executionKind string) *seriesDispatchProbe {
	runID, itemID := uuid.NewString(), uuid.NewString()
	return &seriesDispatchProbe{
		run:      harness.Run{ID: runID, State: harness.Queued, PlanRevision: 1, Modality: modality},
		dispatch: harness.ProductionDispatch{RunID: runID, TaskID: itemID, Generation: 1, ExecutionKind: executionKind, Domain: &harness.ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: uuid.NewString(), OperationID: uuid.NewString(), ItemID: itemID}},
	}
}
func (p *seriesDispatchProbe) inspectRun(_ context.Context, id string) (harness.Run, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id != p.run.ID {
		return harness.Run{}, fmt.Errorf("different original run")
	}
	p.inspect++
	return p.run, nil
}
func (p *seriesDispatchProbe) setState(_ context.Context, in harness.StateChange) (harness.Run, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if in.RunID != p.run.ID || !harness.TransitionAllowed(p.run.State, in.State) {
		return harness.Run{}, fmt.Errorf("invalid original state transition")
	}
	p.run.State = in.State
	return p.run, nil
}
func (p *seriesDispatchProbe) executeStep(_ context.Context, in harness.StepInput) (harness.StepResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if in.RunID != p.run.ID || in.Step != 1 || p.execute != 0 || p.run.State != harness.Running {
		return harness.StepResult{}, fmt.Errorf("unexpected or repeated original step")
	}
	p.execute++
	p.run.Step = in.Step
	return harness.StepResult{Outcome: "completed", Step: in.Step}, nil
}
func (p *seriesDispatchProbe) finishRun(_ context.Context, in harness.ProductionDispatch) (harness.ProductionTick, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !reflect.DeepEqual(in, p.dispatch) || p.run.State != harness.Succeeded || p.execute != 1 || p.finish != 0 {
		return harness.ProductionTick{}, fmt.Errorf("finish did not follow original Creative completion")
	}
	p.finish++
	return harness.ProductionTick{Done: true}, nil
}
func (p *seriesDispatchProbe) executeLocal(_ context.Context, in harness.ProductionDispatch) (harness.ProductionTick, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !reflect.DeepEqual(in, p.dispatch) || in.ExecutionKind != "local-recipe" || p.local != 0 {
		return harness.ProductionTick{}, fmt.Errorf("unexpected or repeated original local dispatch")
	}
	p.local++
	return harness.ProductionTick{Done: true}, nil
}
func (p *seriesDispatchProbe) assertCounts(t *testing.T, creative, local int) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.execute != creative || p.finish != creative || p.local != local || (creative == 0 && p.inspect != 0) || (creative == 1 && (p.inspect != 2 || p.run.State != harness.Succeeded)) {
		t.Fatalf("dispatch route differs: inspect=%d execute=%d finish=%d local=%d state=%s", p.inspect, p.execute, p.finish, p.local, p.run.State)
	}
}
func registerSeriesDispatchProbe(register func(interface{}, activity.RegisterOptions), p *seriesDispatchProbe) {
	register(p.inspectRun, activity.RegisterOptions{Name: "RuntimeInspect"})
	register(p.setState, activity.RegisterOptions{Name: "RuntimeSetState"})
	register(p.executeStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	register(p.finishRun, activity.RegisterOptions{Name: "ProductionFinish"})
	register(p.executeLocal, activity.RegisterOptions{Name: "ProductionExecuteLocal"})
}

func TestProductionTaskSeriesCreativeAndLocalWorkflowRoutes(t *testing.T) {
	for _, tc := range []struct {
		name, modality, kind string
		creative, local      int
	}{
		{"translation", "text", "creative-run", 1, 0},
		{"sound", "speech", "creative-run", 1, 0},
		{"board", "coordination", "local-recipe", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := newSeriesDispatchProbe(tc.modality, tc.kind)
			suite := &testsuite.WorkflowTestSuite{}
			env := suite.NewTestWorkflowEnvironment()
			env.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
			registerSeriesDispatchProbe(env.RegisterActivityWithOptions, probe)
			env.ExecuteWorkflow(ProductionTask, probe.dispatch)
			if e := env.GetWorkflowError(); e != nil {
				t.Fatal(e)
			}
			probe.assertCounts(t, tc.creative, tc.local)
		})
	}
}

func invalidSeriesDispatches() []struct {
	name   string
	mutate func(*harness.ProductionDispatch)
} {
	return []struct {
		name   string
		mutate func(*harness.ProductionDispatch)
	}{
		{"series-provider", func(d *harness.ProductionDispatch) { d.Provider = true }},
		{"series-unknown-executor", func(d *harness.ProductionDispatch) { d.ExecutionKind = "provider-direct" }},
		{"series-empty-executor", func(d *harness.ProductionDispatch) { d.ExecutionKind = "" }},
		{"other-domain-local", func(d *harness.ProductionDispatch) {
			d.Domain.Kind = domain.NarrationMethodProfileV1
			d.ExecutionKind = "local-recipe"
		}},
		{"other-domain-provider", func(d *harness.ProductionDispatch) {
			d.Domain.Kind = domain.NarrationMethodProfileV1
			d.Provider = true
		}},
	}
}
func TestProductionTaskSeriesInvalidWorkflowRoutesNeverDispatch(t *testing.T) {
	for _, tc := range invalidSeriesDispatches() {
		t.Run(tc.name, func(t *testing.T) {
			probe := newSeriesDispatchProbe("text", "creative-run")
			tc.mutate(&probe.dispatch)
			suite := &testsuite.WorkflowTestSuite{}
			env := suite.NewTestWorkflowEnvironment()
			env.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
			registerSeriesDispatchProbe(env.RegisterActivityWithOptions, probe)
			env.ExecuteWorkflow(ProductionTask, probe.dispatch)
			var failure *temporal.ApplicationError
			if e := env.GetWorkflowError(); !errors.As(e, &failure) || failure.Type() != "PRODUCTION_DOMAIN_DISPATCH_INVALID" || !failure.NonRetryable() {
				t.Fatal("invalid dispatch did not fail closed", e)
			}
			probe.assertCounts(t, 0, 0)
		})
	}
}
