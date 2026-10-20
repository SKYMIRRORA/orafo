package httpapi

import (
	"context"
	"encoding/json"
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
	"orafo/internal/media"
	"orafo/internal/workflows"
)

// The entire original HTTP fixture runs against production workflow/activity
// implementations in an isolated namespace. Only source/model provider replies
// and author review declarations are synthetic; no business SQL repairs occur.
type interviewHTTPTemporal struct {
	ctx                   context.Context
	tc                    client.Client
	svc                   *harness.Service
	worker                worker.Worker
	audio                 worker.Worker
	build                 func() worker.Worker
	active                bool
	invocation, namespace string
	audioJobs             []string
}

func startInterviewHTTPTemporal(t *testing.T, f assetSearchHTTPFixture, a *harness.Activities, inv string) *interviewHTTPTemporal {
	t.Helper()
	address := os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if address == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		cancel()
		t.Fatal(e)
	}
	namespace := "interview-http-" + domain.ID()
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
	d := &interviewHTTPTemporal{ctx: ctx, tc: tc, svc: harness.NewService(a.Repo.Pool, tc, a.Gateway), invocation: inv, namespace: namespace}
	d.build = func() worker.Worker {
		w := worker.New(tc, workflows.TaskQueue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 2})
		workflows.RegisterProduction(w, a)
		w.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
		w.RegisterActivityWithOptions(a.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(a.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(a.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
		return w
	}
	d.audio = worker.New(tc, media.AudioDeliveryTaskQueueV1, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 2})
	media.RegisterAudioDeliveryV1(d.audio, f.store, f.api.Assets)
	if e = d.audio.Start(); e != nil {
		tc.Close()
		cancel()
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if d.active {
			d.worker.Stop()
		}
		d.audio.Stop()
		_ = tc.TerminateWorkflow(context.Background(), "orafo-plan-"+inv, "", "isolated interview HTTP test cleanup")
		for _, id := range d.audioJobs {
			_ = tc.TerminateWorkflow(context.Background(), "orafo-export-"+id, "", "isolated interview audio cleanup")
		}
		tc.Close()
		cancel()
	})
	d.start(t)
	return d
}
func (d *interviewHTTPTemporal) start(t *testing.T) {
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
func (d *interviewHTTPTemporal) wait(t *testing.T, ready func() bool) {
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
			t.Fatal("actual interview workflow timed out", d.ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
func (d *interviewHTTPTemporal) children(t *testing.T) ([]string, int) {
	t.Helper()
	ids := []string{}
	done := 0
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
			done++
		}
		if e.GetChildWorkflowExecutionFailedEventAttributes() != nil {
			t.Fatalf("actual interview child failed: %s", protojson.Format(e))
		}
	}
	return ids, done
}
func (d *interviewHTTPTemporal) pauseAfter(t *testing.T, n int) {
	t.Helper()
	d.wait(t, func() bool { _, done := d.children(t); return done == n })
	d.worker.Stop()
	d.active = false
}
func (d *interviewHTTPTemporal) renderAudio(t *testing.T, f assetSearchHTTPFixture, id string) {
	t.Helper()
	d.audioJobs = append(d.audioJobs, id)
	for {
		if e := media.Dispatch(d.ctx, f.store, d.tc); e != nil {
			t.Fatal(e)
		}
		var state string
		if e := f.store.Pool.QueryRow(d.ctx, `SELECT state FROM media_exports WHERE id=$1`, id).Scan(&state); e != nil {
			t.Fatal(e)
		}
		if state == "succeeded" {
			if e := d.tc.GetWorkflow(d.ctx, "orafo-export-"+id, "").Get(d.ctx, nil); e != nil {
				t.Fatal(e)
			}
			return
		}
		if state == "failed" || state == "cancelled" {
			t.Fatal("actual audio workflow did not complete", state)
		}
		select {
		case <-d.ctx.Done():
			t.Fatal(d.ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
func (d *interviewHTTPTemporal) prove(t *testing.T) {
	t.Helper()
	d.start(t)
	if e := d.tc.GetWorkflow(d.ctx, "orafo-plan-"+d.invocation, "").Get(d.ctx, nil); e != nil {
		t.Fatal("original parent workflow did not complete", e)
	}
	ids, done := d.children(t)
	if len(ids) != 2 || done != 2 || len(d.audioJobs) != 2 {
		t.Fatal("actual model/cover/audio workflow count differs", ids, done, d.audioJobs)
	}
	events := map[string][]string{}
	locals, finishes, creative, audio := 0, 0, 0, 0
	all := append([]string{"orafo-plan-" + d.invocation}, ids...)
	for _, id := range d.audioJobs {
		all = append(all, "orafo-export-"+id)
	}
	for at := 0; at < len(all); at++ {
		id := all[at]
		it := d.tc.GetWorkflowHistory(d.ctx, id, "", false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
		for it.HasNext() {
			e, err := it.Next()
			if err != nil {
				t.Fatal(err)
			}
			events[id] = append(events[id], protojson.Format(e))
			if a := e.GetActivityTaskScheduledEventAttributes(); a != nil {
				switch a.ActivityType.Name {
				case "ProductionExecuteLocal":
					locals++
				case "ProductionFinish":
					finishes++
				case "AudioDeliveryExecuteV1":
					audio++
				}
			}
			if a := e.GetChildWorkflowExecutionStartedEventAttributes(); a != nil && a.WorkflowType.Name == workflows.WorkflowName {
				creative++
				all = append(all, a.WorkflowExecution.WorkflowId)
			}
		}
	}
	if locals != 1 || finishes != 1 || creative != 1 || audio != 2 {
		t.Fatal("actual Temporal routing differs", locals, finishes, creative, audio)
	}
	var starts, signals int
	if e := d.svc.Repo.Pool.QueryRow(d.ctx, `SELECT count(*) FILTER(WHERE kind='start'),count(*) FILTER(WHERE kind='signal') FROM production_outbox WHERE plan_id=$1 AND delivered_at IS NOT NULL`, d.invocation).Scan(&starts, &signals); e != nil || starts != 1 || signals < 1 {
		t.Fatal("original outbox delivery absent", e, starts, signals)
	}
	if base := os.Getenv("ORAFO_INTERVIEW_WIRE"); base != "" {
		dir := filepath.Join(base, t.Name())
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		raw, _ := json.MarshalIndent(domain.Row{"namespace": d.namespace, "parent": "orafo-plan-" + d.invocation, "children": ids, "audioJobs": d.audioJobs, "localActivities": locals, "creativeChildren": creative, "audioActivities": audio, "finishActivities": finishes, "events": events, "realProviderCalls": 0, "syntheticAuthorDeclarations": true, "actualHumanListening": false}, "", "  ")
		if e := os.WriteFile(filepath.Join(dir, "actual-temporal-history.json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
