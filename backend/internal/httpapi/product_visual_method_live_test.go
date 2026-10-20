package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/types/known/durationpb"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/workflows"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// All author actions pass through the actual HTTP routes. Real PG, Chromium,
// Temporal parent/children and the original Sink are used; the sole provider
// POST is a local synthetic image endpoint. QC declarations are human fixtures.
func TestProductVisualMethodHTTPLiveTemporalCompleteAndLostSinkReply(t *testing.T) {
	if os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS") == "" {
		t.Skip("isolated Temporal required")
	}
	f := newProductMethodFixture(t)
	f.request.Input.Outputs = []string{"square", "portrait", "landscape"}
	f.confirmNoPackagingText(t)
	f.request.Input.Copy = []domain.ProductVisualCopyV1{{ID: domain.ID(), Text: "作者填写的真实可编辑文案", Nature: "marketing", FactKeys: []string{}}}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	ns := "product-visual-" + domain.ID()
	nc, e := client.NewNamespaceClient(client.Options{HostPort: os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")})
	if e != nil {
		t.Fatal(e)
	}
	e = nc.Register(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: ns, Description: "Isolated synthetic G04 complete chain", WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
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
	var sinkCalls, lost atomic.Int32
	sink := f.a.Sink
	f.a.Sink = func(c context.Context, r harness.Run, op string, file gateway.Artifact) (string, error) {
		ref, e := sink(c, r, op, file)
		if e != nil {
			return ref, e
		}
		sinkCalls.Add(1)
		if strings.HasSuffix(op, "-product-visual-render-v1") && lost.CompareAndSwap(0, 1) {
			return "", errors.New("synthetic lost registered PNG sink reply")
		}
		return ref, nil
	}
	start := func() worker.Worker {
		w := worker.New(tc, workflows.TaskQueue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 4})
		workflows.RegisterProduction(w, f.a)
		w.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
		w.RegisterActivityWithOptions(f.a.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(f.a.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(f.a.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
		if e := w.Start(); e != nil {
			t.Fatal(e)
		}
		return w
	}
	w := start()
	defer func() { w.Stop() }()
	workflowsIDs := []string{}
	completed := false
	defer func() {
		if !completed {
			for _, id := range workflowsIDs {
				_ = tc.CancelWorkflow(context.Background(), id, "")
			}
		}
	}()
	base := "/api/v1/projects/" + f.project.ID + "/product-visual-methods"
	path := base + "/invocations/" + f.request.InvocationID
	query := "?branchId=" + f.scope.BranchID
	postCount := 0
	post := func(url string, input, out any) []byte {
		t.Helper()
		r := request(f.s, "POST", url, input, f.cookie, f.csrf)
		v := asRow(t, r, 200)
		postCount++
		basename := fmt.Sprintf("http-%02d-%s", postCount, url[strings.LastIndex(url, "/")+1:])
		productRenderWire(t, basename+"-request", input)
		productRenderWire(t, basename+"-response", json.RawMessage(r.Body.Bytes()))
		if v["state"] == "rejected" {
			t.Fatal(url, r.Body.String())
		}
		if out != nil {
			if e = json.Unmarshal(r.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		return append([]byte(nil), r.Body.Bytes()...)
	}
	same := func(suffix, id string, original []byte) {
		t.Helper()
		r := request(f.s, "GET", path+"/"+suffix+"/"+id+query, nil, f.cookie, "")
		asRow(t, r, 200)
		if !bytes.Equal(original, r.Body.Bytes()) {
			t.Fatal("original recovery differs", suffix, r.Body.String())
		}
	}
	read := func() harness.ProductVisualMethodViewV1 {
		t.Helper()
		r := request(f.s, "GET", path+query, nil, f.cookie, "")
		asRow(t, r, 200)
		var v harness.ProductVisualMethodViewV1
		if e = json.Unmarshal(r.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	action := func() domain.ProductVisualActionV1 {
		v := read()
		return domain.ProductVisualActionV1{InvocationID: f.request.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Record.Revision, SourceDigest: v.Record.Source.Digest, PlanDigest: v.Record.Plan.Digest}
	}
	dispatch := func() {
		t.Helper()
		if e = f.s.DomainMethods.ProductionDispatchOnce(ctx); e != nil {
			t.Fatal(e)
		}
	}
	wait := func(check func(harness.ProductVisualMethodViewV1) bool) harness.ProductVisualMethodViewV1 {
		t.Helper()
		for {
			dispatch()
			v := read()
			if check(v) {
				return v
			}
			select {
			case <-ctx.Done():
				t.Fatal("actual Temporal chain timeout", ctx.Err(), v.State, v.Reason)
			case <-time.After(150 * time.Millisecond):
			}
		}
	}
	var preview harness.ProductVisualInvocationPreviewV1
	post(base+"/preview", f.request, &preview)
	var admission harness.ProductVisualInvocationReceiptV1
	post(base+"/invocations", harness.CreateProductVisualInvocationV1{Request: f.request, ExpectedPreviewDigest: preview.Digest}, &admission)
	workflowsIDs = append(workflowsIDs, "orafo-plan-"+f.request.InvocationID)
	background := harness.ProductVisualBackgroundRequestV1{Action: action(), SessionID: domain.ID(), DirectionID: f.request.Input.Directions[0].ID, Generation: 1}
	var bp harness.ProductVisualBackgroundPreviewV1
	post(path+"/background-preview", background, &bp)
	var ba harness.ProductVisualBackgroundReceiptV1
	raw := post(path+"/backgrounds", harness.CreateProductVisualBackgroundV1{Request: background, ExpectedPreviewDigest: bp.Digest}, &ba)
	same("backgrounds", background.Action.MessageID, raw)
	v := wait(func(v harness.ProductVisualMethodViewV1) bool {
		return len(v.Backgrounds) == 1 && v.Backgrounds[0].State == "succeeded"
	})
	if v.Backgrounds[0].Candidate == nil || f.calls.Load() != 1 || f.prompt != bp.Prompt {
		t.Fatal("actual visual-only original result missing", f.calls.Load())
	}
	bg := *v.Backgrounds[0].Candidate
	// Restart only this private worker once the actual background is durable.
	w.Stop()
	w = start()
	v = read()
	if v.Backgrounds[0].RunID != ba.Preview.Selection.RunID || f.calls.Load() != 1 {
		t.Fatal("restart changed original generation")
	}
	choose := domain.ProductVisualBackgroundActionV1{Action: action(), Kind: "background.select", Candidate: bg, Reason: "明确合成测试人工选择；不声称真实模型视觉质量"}
	raw = post(path+"/background-decisions", choose, nil)
	same("background-decisions", choose.Action.MessageID, raw)
	for _, size := range f.request.Input.Outputs {
		req := f.designRequest(t, admission, bg, size)
		req.Action = action()
		cp := f.request.Input.Copy[0]
		req.Properties.Elements = append(req.Properties.Elements, domain.ProductVisualDesignLayerV1{ID: cp.ID, Type: "text", X: 100, Y: 120, Width: 750, Height: 100, Opacity: 1, Text: cp.Text, FontFamily: "noto-sans-sc-v1", FontSize: 28, FontWeight: 400, LineHeight: 1.5, Color: "#24282c"})
		var design domain.ProductVisualDesignPlanV1
		post(path+"/design-preview", req, &design)
		input := data.ExecuteProductVisualDesignV1{Plan: design, EditLeases: []domain.EditLeaseProof{}}
		raw = post(path+"/designs", input, nil)
		same("designs", req.Action.MessageID, raw)
		rr := harness.ProductVisualMethodRenderRequestV1{Action: action(), OutputSize: size, Design: domain.ProductVisualEntityV1{EntityID: design.DesignID, Revision: 1}}
		var rp harness.ProductVisualMethodRenderPreviewV1
		post(path+"/render-preview", rr, &rp)
		raw = post(path+"/renders", harness.CreateProductVisualMethodRenderV1{Request: rr, ExpectedPreviewDigest: rp.Digest}, nil)
		same("renders", rr.Action.MessageID, raw)
		workflowsIDs = append(workflowsIDs, "orafo-plan-"+rp.RenderID)
		view := wait(func(v harness.ProductVisualMethodViewV1) bool {
			for _, r := range v.Renders {
				if r.RenderID == rp.RenderID && r.Output != nil {
					return true
				}
			}
			return false
		})
		var pin domain.ProductVisualOutputPinV1
		for _, r := range view.Renders {
			if r.RenderID == rp.RenderID {
				pin = *r.Output
			}
		}
		qc := f.reviewRequest(t, admission, pin)
		qc.Action = action()
		qc.Review.ID = domain.ProductVisualDerivedID(qc.Action.MessageID, "review", "output")
		raw = post(path+"/reviews", qc, nil)
		same("reviews", qc.Action.MessageID, raw)
		wait(func(v harness.ProductVisualMethodViewV1) bool {
			for _, r := range v.Renders {
				if r.RenderID == rp.RenderID && r.State == "succeeded" && r.TaskState == "accepted" {
					return true
				}
			}
			return false
		})
	}
	pkg := domain.ProductVisualPackageRequestV1{Action: action(), Name: "真实工作流三尺寸商品包", Version: "1.0.0"}
	var pp domain.ProductVisualPackagePreviewV1
	post(path+"/package-preview", pkg, &pp)
	raw = post(path+"/packages", ProductVisualPackageHTTPV1{Request: domain.PublishProductVisualPackageV1{Request: pkg, ExpectedPreviewDigest: pp.Digest}}, nil)
	same("packages", pkg.Action.MessageID, raw)
	final := wait(func(v harness.ProductVisualMethodViewV1) bool { return v.State == harness.Succeeded })
	for _, id := range workflowsIDs {
		if e = tc.GetWorkflow(ctx, id, "").Get(ctx, nil); e != nil {
			t.Fatal("original production workflow not complete", id, e)
		}
	}
	completed = true
	starts := 0
	for _, id := range workflowsIDs {
		history := tc.GetWorkflowHistory(ctx, id, "", false, 0)
		for history.HasNext() {
			ev, e := history.Next()
			if e != nil {
				t.Fatal(e)
			}
			if ev.GetStartChildWorkflowExecutionInitiatedEventAttributes() != nil {
				starts++
			}
		}
	}
	var attempts, packages, renderCount int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM product_visual_method_packages),(SELECT count(*) FROM product_visual_method_renders)`).Scan(&attempts, &packages, &renderCount); e != nil || attempts != 1 || packages != 1 || renderCount != 3 || starts != 4 || f.calls.Load() != 1 || sinkCalls.Load() != 5 || lost.Load() != 1 {
		t.Fatal("actual production counts", attempts, packages, renderCount, starts, f.calls.Load(), sinkCalls.Load(), e)
	}
	for _, render := range final.Renders {
		if render.Output == nil || len(render.Reviews) != 1 {
			t.Fatal("missing retained real PNG/QC")
		}
	}
	productRenderWire(t, "temporal-method-final-view", final)
	productRenderWire(t, "temporal-method-result", domain.Row{"namespace": ns, "workflowIds": workflowsIDs, "parentAndLocalChildStarts": starts, "attempts": attempts, "backgroundPOSTs": f.calls.Load(), "sinkCalls": sinkCalls.Load(), "lostPNGReplyRecovered": true, "workerRestart": true, "packages": packages, "realProviderCalls": 0, "quality": "synthetic human declarations only"})
}
