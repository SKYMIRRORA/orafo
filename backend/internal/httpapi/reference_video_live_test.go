package httpapi

import (
	"context"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"google.golang.org/protobuf/types/known/durationpb"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/workflows"
	"os"
	"testing"
	"time"
)

func TestReferenceVideoHTTPRealTemporalOriginalOutbox(t *testing.T) {
	if os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS") == "" {
		t.Skip("isolated Temporal required")
	}
	f := referenceHTTPFixtureNew(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	ns := "reference-video-" + domain.ID()
	nc, e := client.NewNamespaceClient(client.Options{HostPort: os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")})
	if e != nil {
		t.Fatal(e)
	}
	e = nc.Register(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: ns, WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	nc.Close()
	if e != nil {
		t.Fatal(e)
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS"), Namespace: ns})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	f.s.DomainMethods.Temporal = tc
	// Admission and outbox exist before a worker. Restarting the worker cannot
	// authorize a second analysis or any external request.
	ad := f.admit(t)
	if e = f.s.DomainMethods.ProductionDispatchOnce(ctx); e != nil {
		t.Fatal(e)
	}
	w := worker.New(tc, workflows.TaskQueue, worker.Options{WorkerStopTimeout: time.Second})
	workflows.RegisterProduction(w, f.a)
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	done := false
	defer func() {
		if !done {
			_ = tc.CancelWorkflow(context.Background(), "orafo-plan-"+ad.PlanID, "")
		}
	}()
	var view harness.ReferenceVideoViewV1
	for {
		if e = f.s.DomainMethods.ProductionDispatchOnce(ctx); e != nil {
			t.Fatal(e)
		}
		f.call(t, "GET", f.path()+f.query(), nil, &view)
		if view.Production.State == harness.Succeeded {
			break
		}
		if view.Run.State == harness.Failed {
			t.Fatal("real local run", view.Run.Reason)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
	if view.Result == nil || view.Run.State != harness.Succeeded {
		t.Fatal("missing original result")
	}
	var attempts, results, artifacts int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts)
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM reference_video_results`).Scan(&results)
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_artifacts`).Scan(&artifacts)
	if attempts != 0 || results != 1 || artifacts != 1 {
		t.Fatalf("original local counts %d %d %d", attempts, results, artifacts)
	}
	referenceWire(t, "temporal-completed", view)
	// A manual boundary is another original local Production/Run, never a
	// replacement of the accepted analysis. Exercise its real outbox as well.
	doc := f.review(t).Document
	bounds := []int64{doc.Range.StartPTS}
	for _, seg := range doc.Segments {
		bounds = append(bounds, seg.EndPTS)
	}
	bounds[1] = (bounds[0] + bounds[1]) / 2
	manual := f.in
	manual.OperationID = domain.ID()
	manual.Boundary = &harness.ReferenceVideoBoundaryInputV1{AnalysisID: f.in.OperationID, ExpectedReviewRevision: doc.Revision, ExpectedReviewDigest: doc.Digest, Selection: domain.ReferenceVideoBoundariesV1{SchemaVersion: 1, AnalysisDigest: doc.AnalysisDigest, Boundaries: bounds, Confirmed: true, Reason: "实际Temporal人工切点"}}
	var child harness.ReferenceVideoAdmissionV1
	f.call(t, "POST", f.base+"/analyses", manual, &child)
	if child.State != "accepted" {
		t.Fatal(child)
	}
	defer tc.CancelWorkflow(context.Background(), "orafo-plan-"+child.PlanID, "")
	var childView harness.ReferenceVideoViewV1
	for {
		if e = f.s.DomainMethods.ProductionDispatchOnce(ctx); e != nil {
			t.Fatal(e)
		}
		f.call(t, "GET", f.base+"/analyses/"+child.PlanID+f.query(), nil, &childView)
		if childView.Production.State == harness.Succeeded {
			break
		}
		if childView.Run.State == harness.Failed {
			t.Fatal(childView.Run.Reason)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
	if childView.Selection == nil || childView.AppliedReview == nil || childView.AppliedReview.Revision != doc.Revision+1 {
		t.Fatal("manual boundary did not commit original version")
	}
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts)
	if attempts != 0 {
		t.Fatal("manual local work dispatched provider")
	}
	referenceWire(t, "temporal-boundary-completed", childView)
	done = true
}
