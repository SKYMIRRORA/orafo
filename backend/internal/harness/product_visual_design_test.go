package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func (f *productMethodFixture) selectedBackground(t *testing.T) (ProductVisualInvocationReceiptV1, domain.ProductVisualCandidateV1) {
	t.Helper()
	ctx := context.Background()
	admitted := f.admitMethod(t)
	r := f.background(t, admitted)
	preview, e := f.a.ProductVisualLocal.PreviewProductVisualBackground(ctx, f.scope, r, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	accepted, e := f.a.ProductVisualLocal.CreateProductVisualBackground(ctx, f.scope, CreateProductVisualBackgroundV1{Request: r, ExpectedPreviewDigest: preview.Digest}, f.a.Gateway)
	if e != nil || accepted.State != "accepted" {
		t.Fatal(e, accepted.State)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: f.request.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.Selection.RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	step, e := f.a.ExecuteStep(ctx, StepInput{RunID: preview.Selection.RunID, Step: 1})
	if e != nil || step.Outcome != "completed" {
		t.Fatal(e, step)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.Selection.RunID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	var raw []byte
	var pin domain.ProductVisualCandidateV1
	if e = f.store.Pool.QueryRow(ctx, `SELECT candidate FROM product_visual_method_backgrounds WHERE run_id=$1`, preview.Selection.RunID).Scan(&raw); e != nil || json.Unmarshal(raw, &pin) != nil {
		t.Fatal(e)
	}
	r = f.background(t, admitted)
	selected, e := f.store.DecideProductVisualBackground(ctx, f.p, f.project.ID, domain.ProductVisualBackgroundActionV1{Action: r.Action, Kind: "background.select", Candidate: pin, Reason: "查看实际图像后选定背景"}, f.assets.VerifyProductVisualAsset)
	if e != nil || selected.State != "accepted" {
		t.Fatal(e, selected)
	}
	return admitted, pin
}
func (f *productMethodFixture) designRequest(t *testing.T, admitted ProductVisualInvocationReceiptV1, pin domain.ProductVisualCandidateV1, size string) domain.ProductVisualDesignRequestV1 {
	t.Helper()
	w, h := 1080, 1080
	if size == "portrait" {
		h = 1350
	}
	if size == "landscape" {
		w = 1920
		h = 1080
	}
	bg := float64(w)
	if h > w {
		bg = float64(h)
	}
	return domain.ProductVisualDesignRequestV1{Action: f.background(t, admitted).Action, Kind: "design.create", OutputSize: size, Reason: "明确排列原件和选定背景 <>& 中文\n不更改商品照片", Properties: &domain.ProductVisualDesignPropertiesV1{Width: w, Height: h, Background: "#ffffff", Elements: []domain.ProductVisualDesignLayerV1{
		{ID: domain.ProductVisualDerivedID(f.request.InvocationID, "background-layer", size), Type: "image", AssetID: pin.AssetID, X: 0, Y: 0, Width: bg, Height: bg, Opacity: 1},
		{ID: domain.ProductVisualDerivedID(f.request.InvocationID, "product-layer", size), Type: "image", AssetID: f.in.Input.Source.Original.AssetID, X: 20, Y: 20, Width: 18, Height: 12, Opacity: 1},
	}}}
}
func (f *productMethodFixture) previewDesign(t *testing.T, r domain.ProductVisualDesignRequestV1) domain.ProductVisualDesignPlanV1 {
	t.Helper()
	v, e := f.a.ProductVisualLocal.PreviewProductVisualDesign(context.Background(), f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func (f *productMethodFixture) applyDesign(t *testing.T, v domain.ProductVisualDesignPlanV1) data.ProductVisualDesignReceiptV1 {
	t.Helper()
	r, e := f.a.ProductVisualLocal.ExecuteProductVisualDesign(context.Background(), f.scope, data.ExecuteProductVisualDesignV1{Plan: v, EditLeases: []domain.EditLeaseProof{}})
	if e != nil || r.State != "applied" {
		t.Fatal(e, r.State, r.Code)
	}
	return r
}

func TestProductVisualMethodPGDesignReceivedRecoveryConcurrentUndoAndU2(t *testing.T) {
	f := newProductMethodFixture(t)
	f.request.Input.Outputs = []string{"square", "portrait", "landscape"}
	ctx := context.Background()
	admitted, pin := f.selectedBackground(t)
	r := f.designRequest(t, admitted, pin, "square")
	plan := f.previewDesign(t, r)
	if len(plan.Changes) != 2 {
		t.Fatal("missing exact entity and companion group", plan.Changes)
	}
	var count int
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities WHERE id=$1`, plan.DesignID).Scan(&count); e != nil || count != 0 {
		t.Fatal("preview wrote", count, e)
	}
	received, e := f.store.ReserveProductVisualDesign(ctx, f.p, f.project.ID, plan, f.assets.VerifyProductVisualAsset, f.a.ProductVisualLocal.verifyMethodDesign)
	if e != nil || received.State != "received" {
		t.Fatal(e, received.State)
	}
	read, e := f.store.ProductVisualDesignReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, f.request.InvocationID, r.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, received) {
		t.Fatal("received original GET", e)
	}
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, plan.Command.CommandID).Scan(&count); e != nil || count != 0 {
		t.Fatal("GET executed original", count, e)
	}
	if _, e = f.store.Execute(ctx, f.p, plan.Command); e == nil {
		t.Fatal("generic entry borrowed reserved command")
	}
	bad := data.ExecuteProductVisualDesignV1{Plan: plan, EditLeases: []domain.EditLeaseProof{{ResourceKind: "mask", ResourceID: domain.ID(), ClientID: domain.ID(), Generation: 0, Token: "bad"}}}
	if _, e = f.a.ProductVisualLocal.ExecuteProductVisualDesign(ctx, f.scope, bad); e == nil {
		t.Fatal("invalid renewable credential accepted")
	}
	read, e = f.store.ProductVisualDesignReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, f.request.InvocationID, r.Action.MessageID)
	if e != nil || read.State != "received" {
		t.Fatal("lease became permanent rejection", e, read.State)
	}
	got := make([]data.ProductVisualDesignReceiptV1, 4)
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got[i], errs[i] = f.a.ProductVisualLocal.ExecuteProductVisualDesign(ctx, f.scope, data.ExecuteProductVisualDesignV1{Plan: plan, EditLeases: []domain.EditLeaseProof{}})
		}(i)
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil || got[i].State != "applied" || !reflect.DeepEqual(got[0], got[i]) {
			t.Fatal("concurrent exact receipt", i, errs[i], got[i].State)
		}
	}
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, plan.Command.CommandID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	original := got[0]
	r.Action = f.background(t, admitted).Action
	r.Kind = "design.update"
	r.ExpectedDesignRevision = 1
	r.Properties.Elements[1].X = 40
	updatePlan := f.previewDesign(t, r)
	// An unrelated design is changed after preview; it must neither invalidate
	// this bounded scope nor be overwritten by this save or its undo.
	unrelated := f.command(t, "entity.update", domain.Row{"id": f.design, "title": "U2 independent authored title"}, map[string]int64{f.design: 1})
	var u2Before []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1`, f.design).Scan(&u2Before); e != nil {
		t.Fatal(e)
	}
	updated := f.applyDesign(t, updatePlan)
	undo := domain.ProductVisualDesignRequestV1{Action: f.background(t, admitted).Action, Kind: "design.undo", OutputSize: "square", ExpectedDesignRevision: 2, OriginalCommandID: updatePlan.Command.CommandID, Reason: "撤回这次移动，保留原图与其他设计"}
	undoPlan := f.previewDesign(t, undo)
	undone := f.applyDesign(t, undoPlan)
	var u2After []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1`, f.design).Scan(&u2After); e != nil || !reflect.DeepEqual(u2Before, u2After) {
		t.Fatal("undo touched U2", e, unrelated.CommandID)
	}
	var properties []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, plan.DesignID).Scan(&properties); e != nil {
		t.Fatal(e)
	}
	var props domain.ProductVisualDesignPropertiesV1
	if json.Unmarshal(properties, &props) != nil || props.Elements[1].X != 20 {
		t.Fatal("original properties not restored")
	}
	// A different output can be created and explicitly withdrawn before any
	// render depends on it; exact entity+board changes remain in the receipt.
	portrait := f.previewDesign(t, f.designRequest(t, admitted, pin, "portrait"))
	f.applyDesign(t, portrait)
	drop := domain.ProductVisualDesignRequestV1{Action: f.background(t, admitted).Action, Kind: "design.undo", OutputSize: "portrait", ExpectedDesignRevision: 1, OriginalCommandID: portrait.Command.CommandID, Reason: "撤回未渲染的首次竖版构图"}
	dropPlan := f.previewDesign(t, drop)
	f.applyDesign(t, dropPlan)
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities WHERE id=$1`, portrait.DesignID).Scan(&count); e != nil || count != 0 {
		t.Fatal("undo-create did not remove exact design", count, e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	read, e = f.store.ProductVisualDesignReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, f.request.InvocationID, plan.Request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, original) {
		t.Fatal("read-only original receipt after permission downgrade", e)
	}
	productRenderWire(t, "design-plan", plan)
	productRenderWire(t, "design-received", received)
	productRenderWire(t, "design-applied", original)
	productRenderWire(t, "design-updated", updated)
	productRenderWire(t, "design-undo", undone)
}

func TestProductVisualMethodPGDesignCASABAAndNoArbitraryAssets(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	admitted, pin := f.selectedBackground(t)
	r := f.designRequest(t, admitted, pin, "square")
	foreign := r
	copyProps := *r.Properties
	copyProps.Elements = append([]domain.ProductVisualDesignLayerV1{}, r.Properties.Elements...)
	foreign.Properties = &copyProps
	foreign.Properties.Elements[0].AssetID = f.in.Input.Source.Original.AssetID
	if _, e := f.a.ProductVisualLocal.PreviewProductVisualDesign(ctx, f.scope, foreign); e == nil {
		t.Fatal("original product used as generated background")
	}
	created := f.previewDesign(t, r)
	f.applyDesign(t, created)
	r.Action = f.background(t, admitted).Action
	r.Kind = "design.update"
	r.ExpectedDesignRevision = 1
	r.Properties.Elements[1].X = 40
	first := f.previewDesign(t, r)
	f.applyDesign(t, first)
	// A→B→A keeps identical values but changes the actual row revision twice.
	for _, x := range []float64{60, 40} {
		var rev int64
		if e := f.store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, created.DesignID).Scan(&rev); e != nil {
			t.Fatal(e)
		}
		r.Action = f.background(t, admitted).Action
		r.ExpectedDesignRevision = rev
		r.Properties.Elements[1].X = x
		f.applyDesign(t, f.previewDesign(t, r))
	}
	undo := domain.ProductVisualDesignRequestV1{Action: f.background(t, admitted).Action, Kind: "design.undo", OutputSize: "square", ExpectedDesignRevision: 4, OriginalCommandID: first.Command.CommandID, Reason: "旧撤回不能覆盖后续相同值选择"}
	if _, e := f.a.ProductVisualLocal.PreviewProductVisualDesign(ctx, f.scope, undo); e == nil {
		t.Fatal("undo ignored later ABA revision")
	}
	r.Action = f.background(t, admitted).Action
	r.ExpectedDesignRevision = 1
	r.Properties.Elements[1].X = 80
	if _, e := f.a.ProductVisualLocal.PreviewProductVisualDesign(ctx, f.scope, r); e == nil {
		t.Fatal("preview ignored explicit design revision")
	}
	r.ExpectedDesignRevision = 4
	planned := f.previewDesign(t, r)
	// Simulate a valid unrelated method action between preview and the explicit
	// submission. The original requested plan cannot change its CAS silently.
	decision := domain.ProductVisualBackgroundActionV1{Action: f.background(t, admitted).Action, Kind: "background.reject", Candidate: pin, Reason: "design exists so this action must reject"}
	rejected, e := f.store.DecideProductVisualBackground(ctx, f.p, f.project.ID, decision, f.assets.VerifyProductVisualAsset)
	if e != nil || rejected.State != "rejected" {
		t.Fatal(e, rejected.State)
	}
	f.applyDesign(t, planned)
	if f.calls.Load() != 1 {
		t.Fatal("design called model", f.calls.Load())
	}
}
