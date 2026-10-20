package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/durationpb"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/workflows"
)

// The original HTTP fixture uses this driver only when a real isolated Temporal
// address is explicitly supplied. All registered activities are production
// implementations; only the fixture's ASR/text provider replies are synthetic.
type longVideoHTTPTemporal struct {
	ctx                   context.Context
	cancel                context.CancelFunc
	tc                    client.Client
	svc                   *harness.Service
	worker                worker.Worker
	build                 func() worker.Worker
	active                bool
	invocation, namespace string
	expectedCovers        int
	exports               []string
	packageCompleted      bool
}

func startLongVideoHTTPTemporal(t *testing.T, a *harness.Activities, inv string) *longVideoHTTPTemporal {
	t.Helper()
	address := os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if address == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		cancel()
		t.Fatal(e)
	}
	namespace := "long-video-http-" + domain.ID()
	_, e = tc.WorkflowService().RegisterNamespace(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: namespace, WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	tc.Close()
	if e != nil {
		cancel()
		t.Fatal(e)
	}
	tc, e = client.DialContext(ctx, client.Options{HostPort: address, Namespace: namespace})
	if e != nil {
		cancel()
		t.Fatal(e)
	}
	d := &longVideoHTTPTemporal{ctx: ctx, cancel: cancel, tc: tc, svc: harness.NewService(a.Repo.Pool, tc, a.Gateway), invocation: inv, namespace: namespace}
	d.build = func() worker.Worker {
		w := worker.New(tc, workflows.TaskQueue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 2})
		workflows.RegisterProduction(w, a)
		w.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
		w.RegisterActivityWithOptions(a.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(a.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(a.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
		return w
	}
	t.Cleanup(func() {
		if d.active {
			d.worker.Stop()
		}
		_ = tc.TerminateWorkflow(context.Background(), "orafo-plan-"+inv, "", "isolated long-video HTTP test cleanup")
		tc.Close()
		cancel()
	})
	d.start(t)
	return d
}
func (d *longVideoHTTPTemporal) start(t *testing.T) {
	t.Helper()
	if !d.active {
		d.worker = d.build()
		if e := d.worker.Start(); e != nil {
			t.Fatal(e)
		}
		d.active = true
	}
	if e := d.svc.ProductionDispatchOnce(d.ctx); e != nil {
		t.Fatal(e)
	}
}
func (d *longVideoHTTPTemporal) wait(t *testing.T, ready func() bool) {
	t.Helper()
	for {
		if ready() {
			return
		}
		if e := d.svc.ProductionDispatchOnce(d.ctx); e != nil {
			t.Fatal(e)
		}
		select {
		case <-d.ctx.Done():
			t.Fatal("actual Temporal original chain timed out", d.ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
func (d *longVideoHTTPTemporal) children(t *testing.T) ([]string, int) {
	t.Helper()
	ids := []string{}
	completed := 0
	it := d.tc.GetWorkflowHistory(d.ctx, "orafo-plan-"+d.invocation, "", false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	for it.HasNext() {
		e, err := it.Next()
		if err != nil {
			t.Fatal(err)
		}
		if a := e.GetChildWorkflowExecutionStartedEventAttributes(); a != nil {
			ids = append(ids, a.WorkflowExecution.WorkflowId)
		}
		if e.GetChildWorkflowExecutionCompletedEventAttributes() != nil {
			completed++
		}
		if e.GetChildWorkflowExecutionFailedEventAttributes() != nil {
			t.Fatalf("original production child failed: %s", protojson.Format(e))
		}
	}
	return ids, completed
}
func (d *longVideoHTTPTemporal) pauseAfter(t *testing.T, n int) {
	t.Helper()
	d.wait(t, func() bool { _, done := d.children(t); return done == n })
	d.worker.Stop()
	d.active = false
}
func (d *longVideoHTTPTemporal) prove(t *testing.T) {
	t.Helper()
	ids, completed := d.children(t)
	if len(ids) != 1+d.expectedCovers || completed != 1+d.expectedCovers {
		t.Fatal("expected actual text and two actual local cover children", ids, completed)
	}
	locals, finishes, creative := 0, 0, 0
	events := map[string][]string{}
	allIDs := append([]string{"orafo-plan-" + d.invocation}, ids...)
	for _, id := range d.exports {
		allIDs = append(allIDs, "orafo-export-"+id)
	}
	for _, id := range allIDs {
		it := d.tc.GetWorkflowHistory(d.ctx, id, "", false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
		for it.HasNext() {
			e, err := it.Next()
			if err != nil {
				t.Fatal(err)
			}
			events[id] = append(events[id], protojson.Format(e))
			if a := e.GetActivityTaskScheduledEventAttributes(); a != nil {
				if a.ActivityType.Name == "ProductionExecuteLocal" {
					locals++
				}
				if a.ActivityType.Name == "ProductionFinish" {
					finishes++
				}
			}
			if a := e.GetChildWorkflowExecutionStartedEventAttributes(); a != nil && a.WorkflowType.Name == workflows.WorkflowName {
				creative++
			}
		}
	}
	if locals != d.expectedCovers || finishes != 1 || creative != 1 {
		t.Fatal("actual workflow routing differs", locals, finishes, creative)
	}
	var starts, signals int
	if e := d.svc.Repo.Pool.QueryRow(d.ctx, `SELECT count(*) FILTER(WHERE kind='start'),count(*) FILTER(WHERE kind='signal') FROM production_outbox WHERE plan_id=$1 AND delivered_at IS NOT NULL`, d.invocation).Scan(&starts, &signals); e != nil || starts != 1 || signals < 4 {
		t.Fatal("original production outbox was not delivered", e, starts, signals)
	}
	if base := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); base != "" {
		dir := filepath.Join(base, t.Name())
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "actual-temporal-history.json"), mustLongVideoHTTPJSON(domain.Row{"namespace": d.namespace, "parent": "orafo-plan-" + d.invocation, "children": ids, "localActivities": locals, "creativeChildren": creative, "finishActivities": finishes, "deliveredStart": starts, "deliveredSignals": signals, "events": events, "realProviderCalls": 0, "completeMethod": false, "technicalPackageCompleted": d.packageCompleted, "realFinalExports": d.exports}), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
