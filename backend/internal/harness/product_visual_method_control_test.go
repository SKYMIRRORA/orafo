package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func (f *productMethodFixture) queuedBackground(t *testing.T, a ProductVisualInvocationReceiptV1) ProductVisualBackgroundReceiptV1 {
	t.Helper()
	s := f.a.ProductVisualLocal
	ctx := context.Background()
	req := f.background(t, a)
	v, e := s.PreviewProductVisualBackground(ctx, f.scope, req, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.CreateProductVisualBackground(ctx, f.scope, CreateProductVisualBackgroundV1{Request: req, ExpectedPreviewDigest: v.Digest}, f.a.Gateway)
	if e != nil || r.State != "accepted" {
		t.Fatal(e, r)
	}
	return r
}
func (f *productMethodFixture) control(t *testing.T, a ProductVisualInvocationReceiptV1, kind string) ProductVisualControlV1 {
	t.Helper()
	return ProductVisualControlV1{Action: f.background(t, a).Action, Kind: kind, Reason: "作者明确 <>& 中文\n" + kind}
}
func TestProductVisualMethodPGControlConcurrentRecoveryAndLateCancelledRun(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	s := f.a.ProductVisualLocal
	a := f.admitMethod(t)
	bg := f.queuedBackground(t, a)
	pause := f.control(t, a, "pause")
	got := make([]ProductVisualControlReceiptV1, 4)
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got[i], errs[i] = s.ControlProductVisualMethod(ctx, f.scope, pause, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil || got[i].State != "accepted" || !reflect.DeepEqual(got[0], got[i]) {
			t.Fatal(i, errs[i], got[i])
		}
	}
	if x, e := s.ProductVisualControlReceipt(ctx, f.scope, a.InvocationID, pause.Action.MessageID); e != nil || !reflect.DeepEqual(x, got[0]) {
		t.Fatal("original GET", e)
	}
	stale := pause
	stale.Action.MessageID = domain.ID()
	stale.Kind = "resume"
	denied, e := s.ControlProductVisualMethod(ctx, f.scope, stale, f.a.Gateway)
	if e != nil || denied.State != "rejected" || denied.Code != "PRODUCT_VISUAL_METHOD_CONFLICT" {
		t.Fatal("stale control", e, denied)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: a.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal(tick, e)
	}
	run, e := f.a.Repo.Get(ctx, bg.Preview.Selection.RunID)
	if e != nil || run.State != Paused {
		t.Fatal("pause original", run.State, e)
	}
	resume := f.control(t, a, "resume")
	resumed, e := s.ControlProductVisualMethod(ctx, f.scope, resume, f.a.Gateway)
	if e != nil || resumed.State != "accepted" {
		t.Fatal(e, resumed)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: a.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != run.ID {
		t.Fatal("resume changed original Run", tick, e)
	}
	cancel := f.control(t, a, "cancel")
	closed, e := s.ControlProductVisualMethod(ctx, f.scope, cancel, f.a.Gateway)
	if e != nil || closed.State != "accepted" {
		t.Fatal(e, closed)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: a.InvocationID})
	if e != nil || !tick.Done {
		t.Fatal("queued cancellation did not settle", tick, e)
	}
	_, _ = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	var attempts, inputs int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_inputs WHERE run_id=$1)`, run.ID).Scan(&attempts, &inputs); e != nil || attempts != 0 || inputs != 3 || f.calls.Load() != 0 {
		t.Fatal("late cancelled Run dispatched", attempts, inputs, f.calls.Load(), e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	read, e := s.ProductVisualControlReceipt(ctx, f.scope, a.InvocationID, cancel.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, closed) {
		t.Fatal("viewer original receipt", e)
	}
	if _, e = s.ControlProductVisualMethod(ctx, f.scope, cancel, f.a.Gateway); e == nil {
		t.Fatal("viewer write")
	}
	productRenderWire(t, "control-pause-accepted", got[0])
	productRenderWire(t, "control-stale-rejected", denied)
	productRenderWire(t, "control-resume-accepted", resumed)
	productRenderWire(t, "control-cancel-accepted", closed)
}
func TestProductVisualMethodPGControlUnknownAndLocalChildren(t *testing.T) {
	t.Run("terminal-looking-background-unknown", func(t *testing.T) {
		f := newProductMethodFixture(t)
		ctx := context.Background()
		s := f.a.ProductVisualLocal
		a := f.admitMethod(t)
		bg := f.queuedBackground(t, a)
		run, e := f.a.Repo.Transition(ctx, bg.Preview.Selection.RunID, Running, "")
		if e != nil {
			t.Fatal(e)
		}
		render, request, e := compileProductVisualBackground(*run.ProductVisualBackground)
		if e != nil {
			t.Fatal(e)
		}
		if ok, e := f.a.Repo.PrepareAttempt(ctx, run, Attempt{RunID: run.ID, OperationID: request.OperationID, Step: 1, Status: "dispatching", Request: request, Render: render, MethodConfigurationID: bg.Preview.Selection.ConfigurationID}); e != nil || !ok {
			t.Fatal(ok, e)
		}
		if _, e = f.store.Pool.Exec(ctx, `UPDATE runtime_runs SET state='cancelled' WHERE id=$1`, run.ID); e != nil {
			t.Fatal(e)
		}
		paused, e := s.ControlProductVisualMethod(ctx, f.scope, f.control(t, a, "pause"), f.a.Gateway)
		if e != nil || paused.State != "accepted" {
			t.Fatal(e, paused)
		}
		denied, e := s.ControlProductVisualMethod(ctx, f.scope, f.control(t, a, "resume"), f.a.Gateway)
		if e != nil || denied.State != "rejected" || denied.Code != "PRODUCT_VISUAL_RUN_UNKNOWN" {
			t.Fatal("unknown resumed", e, denied)
		}
		stopped, e := s.ControlProductVisualMethod(ctx, f.scope, f.control(t, a, "cancel"), f.a.Gateway)
		if e != nil || stopped.State != "accepted" {
			t.Fatal(e, stopped)
		}
		tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: a.InvocationID})
		if e != nil || tick.Done || f.calls.Load() != 0 {
			t.Fatal("unknown hidden by cancellation", tick, e)
		}
		current, e := f.a.Repo.Production(ctx, a.InvocationID)
		if e != nil || current.State != CancelRequested {
			t.Fatal(current.State, e)
		}
		productRenderWire(t, "control-unknown-resume-rejected", denied)
	})
	t.Run("local-render-controls-original-child", func(t *testing.T) {
		f := newProductMethodFixture(t)
		ctx := context.Background()
		s := f.a.ProductVisualLocal
		a, bg := f.selectedBackground(t)
		d := f.previewDesign(t, f.designRequest(t, a, bg, "square"))
		f.applyDesign(t, d)
		r := f.acceptRender(t, f.renderRequest(t, a, d))
		pause := f.control(t, a, "pause")
		paused, e := s.ControlProductVisualMethod(ctx, f.scope, pause, f.a.Gateway)
		if e != nil || paused.State != "accepted" || len(paused.RenderIDs) != 1 || paused.RenderIDs[0] != r.Preview.RenderID {
			t.Fatal("child pause", paused, e)
		}
		tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: r.Preview.RenderID})
		if e != nil || len(tick.Dispatch) != 0 {
			t.Fatal("paused local render dispatched", tick, e)
		}
		resume := f.control(t, a, "resume")
		v, e := s.ControlProductVisualMethod(ctx, f.scope, resume, f.a.Gateway)
		if e != nil || v.State != "accepted" {
			t.Fatal("local resume", v, e)
		}
		cancel := f.control(t, a, "cancel")
		v, e = s.ControlProductVisualMethod(ctx, f.scope, cancel, f.a.Gateway)
		if e != nil || v.State != "accepted" {
			t.Fatal("local cancel", v, e)
		}
		tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: a.InvocationID})
		if e != nil || tick.Done {
			t.Fatal("parent hid unsettled local child", tick, e)
		}
		if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: r.Preview.RenderID}); e != nil {
			t.Fatal(e)
		}
		tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: a.InvocationID})
		if e != nil || !tick.Done {
			t.Fatal("local completion not joined", tick, e)
		}
		var attempts int
		if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts); e != nil || attempts != 1 || f.calls.Load() != 1 {
			t.Fatal("local control added provider operation", attempts, e)
		}
	})
}
