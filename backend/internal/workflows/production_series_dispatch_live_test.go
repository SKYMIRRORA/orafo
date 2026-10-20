package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/types/known/durationpb"
	"orafo/internal/harness"
)

// Real Temporal service + actual ProductionTask/Creative workflow code. Only
// boundary activities use synthetic probes; no media, ASR, TTS, translation,
// admission or human-quality completion is claimed by this test.
func TestProductionTaskSeriesLiveTemporalCreativeLocalAndInvalidDispatch(t *testing.T) {
	address := os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if address == "" {
		t.Skip("requires isolated real Temporal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	namespace := "series-routing-" + uuid.NewString()
	if _, e = tc.WorkflowService().RegisterNamespace(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: namespace, WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)}); e != nil {
		tc.Close()
		t.Fatal(e)
	}
	tc.Close()
	tc, e = client.DialContext(ctx, client.Options{HostPort: address, Namespace: namespace})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	cases := []struct {
		name, modality, kind string
		creative, local      int
		mutate               func(*harness.ProductionDispatch)
	}{
		{name: "translation", modality: "text", kind: "creative-run", creative: 1},
		{name: "sound", modality: "speech", kind: "creative-run", creative: 1},
		{name: "board", modality: "coordination", kind: "local-recipe", local: 1},
	}
	for _, negative := range invalidSeriesDispatches() {
		cases = append(cases, struct {
			name, modality, kind string
			creative, local      int
			mutate               func(*harness.ProductionDispatch)
		}{name: negative.name, modality: "text", kind: "creative-run", mutate: negative.mutate})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			probe := newSeriesDispatchProbe(c.modality, c.kind)
			if c.mutate != nil {
				c.mutate(&probe.dispatch)
			}
			queue := "orafo-series-routing-" + uuid.NewString()
			w := worker.New(tc, queue, worker.Options{WorkerStopTimeout: time.Second})
			w.RegisterWorkflowWithOptions(ProductionTask, workflow.RegisterOptions{Name: ProductionTaskWorkflowName})
			w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
			registerSeriesDispatchProbe(w.RegisterActivityWithOptions, probe)
			if e := w.Start(); e != nil {
				t.Fatal(e)
			}
			defer w.Stop()
			run, e := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "orafo-series-routing-task-" + probe.dispatch.RunID, TaskQueue: queue, WorkflowExecutionTimeout: 45 * time.Second, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}}, ProductionTaskWorkflowName, probe.dispatch)
			if e != nil {
				t.Fatal(e)
			}
			defer tc.TerminateWorkflow(context.Background(), run.GetID(), "", "isolated routing test cleanup")
			err := run.Get(ctx, nil)
			if c.mutate == nil {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var failure *temporal.ApplicationError
				if !errors.As(err, &failure) || failure.Type() != "PRODUCTION_DOMAIN_DISPATCH_INVALID" || !failure.NonRetryable() {
					t.Fatal("invalid original dispatch was not rejected", err)
				}
			}
			probe.assertCounts(t, c.creative, c.local)
			children, finishes, locals, steps := 0, 0, 0, 0
			events := []any{}
			history := tc.GetWorkflowHistory(ctx, run.GetID(), run.GetRunID(), false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
			for history.HasNext() {
				event, e := history.Next()
				if e != nil {
					t.Fatal(e)
				}
				events = append(events, event)
				if child := event.GetStartChildWorkflowExecutionInitiatedEventAttributes(); child != nil {
					children++
					if child.WorkflowId != "orafo-run-"+probe.dispatch.RunID || child.WorkflowType.Name != WorkflowName {
						t.Fatal("different Creative child identity", child)
					}
				}
				if a := event.GetActivityTaskScheduledEventAttributes(); a != nil {
					switch a.ActivityType.Name {
					case "ProductionFinish":
						finishes++
					case "ProductionExecuteLocal":
						locals++
					default:
						t.Fatal("unexpected task activity", a.ActivityType.Name)
					}
				}
			}
			if children != c.creative || finishes != c.creative || locals != c.local {
				t.Fatal("real Temporal task history route differs", children, finishes, locals)
			}
			if c.creative == 1 {
				childHistory := tc.GetWorkflowHistory(ctx, "orafo-run-"+probe.dispatch.RunID, "", false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
				for childHistory.HasNext() {
					event, e := childHistory.Next()
					if e != nil {
						t.Fatal(e)
					}
					events = append(events, event)
					if a := event.GetActivityTaskScheduledEventAttributes(); a != nil && a.ActivityType.Name == "RuntimeExecuteStep" {
						steps++
					}
				}
				if steps != 1 {
					t.Fatal("Creative child did not execute exactly one original step", steps)
				}
			}
			proof := map[string]any{"test": t.Name(), "namespace": namespace, "workflowId": run.GetID(), "runId": run.GetRunID(), "dispatch": probe.dispatch, "children": children, "finishActivities": finishes, "localActivities": locals, "creativeStepActivities": steps, "invalidDispatchRejected": c.mutate != nil, "actualTemporal": true, "syntheticBoundaryActivities": true, "providerCalls": 0, "actualDomainAdmission": false, "actualMediaRender": false, "actualHumanQuality": false, "events": events}
			if dir := os.Getenv("ORAFO_SERIES_ROUTING_WIRE"); dir != "" {
				if e := os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				raw, e := json.MarshalIndent(proof, "", "  ")
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(filepath.Join(dir, c.name+".json"), raw, 0600); e != nil {
					t.Fatal(e)
				}
			}
			t.Logf("real Temporal routing %s: child=%d finish=%d local=%d step=%d; synthetic activities; provider=0", c.name, children, finishes, locals, steps)
		})
	}
}
