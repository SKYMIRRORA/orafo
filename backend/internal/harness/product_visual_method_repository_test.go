package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type productMethodFixture struct {
	*productRenderFixture
	request ProductVisualInvocationRequestV1
	calls   atomic.Int32
	prompt  string
}

func newProductMethodFixture(t *testing.T) *productMethodFixture {
	t.Helper()
	f := &productMethodFixture{productRenderFixture: newProductRenderFixture(t)}
	var encoded bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			img.SetNRGBA(x, y, color.NRGBA{224, 220, 210, 255})
		}
	}
	if e := png.Encode(&encoded, img); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		prompt, _ := body["prompt"].(string)
		f.prompt = prompt
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(encoded.Bytes())}}})
	}))
	t.Cleanup(server.Close)
	f.a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL, Model: "local-image-fixture", APIKey: "synthetic-only", AllowHTTP: true}, Client: server.Client()}
	def := &domain.ProductVisualExecutionV1{SchemaVersion: 1, Kind: "product-visual", Adapter: domain.ProductVisualMethodProfileV1, Compiler: domain.ProductVisualCompilerV1, MaxDirections: 4, MaxRedoImages: 4, ImageSize: "1024x1024", OutputSizes: []string{"square", "portrait", "landscape"}, RendererProfileDigest: f.in.ProfileDigest}
	skill := Skill{ID: "test.product-visual", Version: "1.0.0", Title: "合成商品视觉验收", Description: "固定原件和明确背景", Instructions: "保持未知，人工核对，原图不送模型", Outputs: []string{"selected-background", "editable-designs", "reviewed-pngs", "source-project-zip"}, Capabilities: productVisualMethodCapabilities, Tools: []string{}, Status: "published", WhenNotToUse: []string{"没有可核对的商品原件"}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "product-visual", ProductVisual: def}}
	saved, e := f.a.Repo.SaveSkill(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	installed := methodEnabled(t, &promptFixture{a: f.a, s: f.store, p: f.p, project: f.project, scope: f.scope}, saved)
	input := f.in.Input
	input.Purpose = "author <>& 中文\n完整请求"
	input.Budget.MaxRedoImages = 1
	f.request = ProductVisualInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: methodRef(saved), MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: input}
	return f
}
func (f *productMethodFixture) admitMethod(t *testing.T) ProductVisualInvocationReceiptV1 {
	t.Helper()
	ctx := context.Background()
	v, e := f.a.ProductVisualLocal.PreviewProductVisualInvocation(ctx, f.scope, f.request, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	out, e := f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, CreateProductVisualInvocationV1{Request: f.request, ExpectedPreviewDigest: v.Digest}, f.a.Gateway)
	if e != nil || out.State != "accepted" {
		t.Fatal(out, e)
	}
	return out
}
func (f *productMethodFixture) background(t *testing.T, admitted ProductVisualInvocationReceiptV1) ProductVisualBackgroundRequestV1 {
	t.Helper()
	var revision int64
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT revision FROM product_visual_method_invocations WHERE invocation_id=$1`, f.request.InvocationID).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	return ProductVisualBackgroundRequestV1{Action: domain.ProductVisualActionV1{InvocationID: f.request.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: revision, SourceDigest: admitted.Preview.Source.Digest, PlanDigest: admitted.Preview.Plan.Digest}, SessionID: domain.ID(), DirectionID: f.request.Input.Directions[0].ID, Generation: 1}
}
func TestProductVisualMethodPGAdmissionExactConcurrentAndPermissionRecovery(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	v, e := f.a.ProductVisualLocal.PreviewProductVisualInvocation(ctx, f.scope, f.request, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	var before int
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM product_visual_method_admissions`).Scan(&before); e != nil || before != 0 {
		t.Fatal("preview wrote", before, e)
	}
	in := CreateProductVisualInvocationV1{Request: f.request, ExpectedPreviewDigest: v.Digest}
	got := make([]ProductVisualInvocationReceiptV1, 8)
	errs := make([]error, 8)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got[i], errs[i] = f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, in, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil || got[i].State != "accepted" || !reflect.DeepEqual(got[0], got[i]) {
			t.Fatal(i, errs[i], got[i])
		}
	}
	if !strings.Contains(got[0].CanonicalRequest, `\u003c\u003e\u0026`) {
		t.Fatal("Go canonical text not preserved")
	}
	var plans, starts, runs int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_plans),(SELECT count(*) FROM production_outbox WHERE kind='start'),(SELECT count(*) FROM runtime_runs)`).Scan(&plans, &starts, &runs); e != nil || plans != 1 || starts != 1 || runs != 1 || f.calls.Load() != 0 {
		t.Fatal("duplicate or external work", plans, starts, runs, e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	read, e := f.a.ProductVisualLocal.ProductVisualAdmission(ctx, f.scope, in.Request.InvocationID)
	if e != nil || !reflect.DeepEqual(read, got[0]) {
		t.Fatal("permission downgraded original GET", e)
	}
	if _, e = f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, in, f.a.Gateway); e == nil {
		t.Fatal("viewer writes")
	}
	productRenderWire(t, "method-admission-accepted", got[0])
	productRenderWire(t, "method-admission-request", in)
}
func TestProductVisualMethodPGTransientNoReceiptAndPermanentOriginalID(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	v, e := f.a.ProductVisualLocal.PreviewProductVisualInvocation(ctx, f.scope, f.request, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	in := CreateProductVisualInvocationV1{Request: f.request, ExpectedPreviewDigest: v.Digest}
	if _, e = f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, in, nil); e == nil {
		t.Fatal("missing capability accepted")
	}
	absent, e := f.a.ProductVisualLocal.ProductVisualAdmission(ctx, f.scope, f.request.InvocationID)
	if e != nil || absent.State != "not_found" {
		t.Fatal("transient became permanent", absent, e)
	}
	in.ExpectedPreviewDigest = strings.Repeat("a", 64)
	denied, e := f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil || denied.State != "rejected" {
		t.Fatal(denied, e)
	}
	again, e := f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, in, nil)
	if e != nil || !reflect.DeepEqual(denied, again) {
		t.Fatal("rejection history revalidated", e)
	}
	in.ExpectedPreviewDigest = v.Digest
	if _, e = f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, in, f.a.Gateway); e == nil {
		t.Fatal("rejected ID changed request")
	}
	productRenderWire(t, "method-admission-not-found", absent)
	productRenderWire(t, "method-admission-rejected", denied)
}
func TestProductVisualMethodPGBackgroundActualDispatchVisualOnlyAndSameRun(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	admitted := f.admitMethod(t)
	req := f.background(t, admitted)
	v, e := f.a.ProductVisualLocal.PreviewProductVisualBackground(ctx, f.scope, req, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	in := CreateProductVisualBackgroundV1{Request: req, ExpectedPreviewDigest: v.Digest}
	var wg sync.WaitGroup
	got := make([]ProductVisualBackgroundReceiptV1, 4)
	errs := make([]error, 4)
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got[i], errs[i] = f.a.ProductVisualLocal.CreateProductVisualBackground(ctx, f.scope, in, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil || got[i].State != "accepted" || !reflect.DeepEqual(got[0], got[i]) {
			t.Fatal(i, errs[i], got[i])
		}
	}
	original, e := f.a.ProductVisualLocal.ProductVisualBackgroundReceipt(ctx, f.scope, req.Action.InvocationID, req.Action.MessageID)
	if e != nil || !reflect.DeepEqual(original, got[0]) {
		t.Fatal("original recovery", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: req.Action.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].Provider {
		t.Fatal(tick, e)
	}
	running, e := f.a.Repo.Transition(ctx, v.Selection.RunID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	render, request, e := compileProductVisualBackground(*running.ProductVisualBackground)
	if e != nil {
		t.Fatal(e)
	}
	tampered := Attempt{RunID: running.ID, OperationID: request.OperationID, Step: 1, Request: request, Render: render, MethodConfigurationID: v.Selection.ConfigurationID}
	tampered.Request.Messages = append(tampered.Request.Messages, gateway.Message{Role: "system", Content: "SourcePlan hidden runtime rules"})
	if _, e = f.a.Repo.PrepareAttempt(ctx, running, tampered); e == nil {
		t.Fatal("caller appended operational prompt")
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: running.ID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if _, e = f.a.Repo.Transition(ctx, running.ID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: running.ID, Step: 1}); e != nil {
		t.Fatal(e)
	}
	if f.calls.Load() != 1 || f.prompt != v.Prompt {
		t.Fatal("duplicate or polluted real HTTP request", f.calls.Load(), f.prompt)
	}
	var state string
	var pin domain.ProductVisualCandidateV1
	var raw []byte
	var used, selected int
	if e = f.store.Pool.QueryRow(ctx, `SELECT b.state,b.candidate,i.image_operations_used,(SELECT count(*) FROM takes WHERE entity_id=$2 AND selected) FROM product_visual_method_backgrounds b JOIN product_visual_method_invocations i ON i.invocation_id=b.invocation_id WHERE b.run_id=$1`, running.ID, f.product).Scan(&state, &raw, &used, &selected); e != nil {
		t.Fatal(e)
	}
	if json.Unmarshal(raw, &pin) != nil || state != "succeeded" || pin.Width != 1024 || pin.Height != 1024 || used != 1 || selected != 0 {
		t.Fatal("candidate was adopted or miscounted", state, used, selected)
	}
	changed := req
	changed.Action.MessageID = domain.ID()
	changed.Action.ExpectedRevision = 3
	changed.Generation = 2
	changed.RedoNote = "更亮"
	if _, e = f.a.ProductVisualLocal.PreviewProductVisualBackground(ctx, f.scope, changed, f.a.Gateway); e == nil {
		t.Fatal("successful unreviewed background redone")
	}
	decision := domain.ProductVisualBackgroundActionV1{Action: changed.Action, Kind: "background.select", Candidate: pin, Reason: "查看实际原图后选定此背景"}
	decision.Action.MessageID = domain.ID()
	selectedReceipt, e := f.store.DecideProductVisualBackground(ctx, f.p, f.project.ID, decision, f.assets.VerifyProductVisualAsset)
	if e != nil || selectedReceipt.State != "accepted" || selectedReceipt.Revision != 4 {
		t.Fatal("select actual background", selectedReceipt, e)
	}
	read, e := f.store.ProductVisualBackgroundActionReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, decision.Action.InvocationID, decision.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, selectedReceipt) {
		t.Fatal("selection original GET", e)
	}
	decision.Kind = "background.reject"
	decision.Action.MessageID = domain.ID()
	decision.Action.ExpectedRevision = 4
	decision.Reason = "重新查看后不采用此背景，保留旧图"
	rejected, e := f.store.DecideProductVisualBackground(ctx, f.p, f.project.ID, decision, f.assets.VerifyProductVisualAsset)
	if e != nil || rejected.State != "accepted" || rejected.Revision != 5 {
		t.Fatal("record human rejection", rejected, e)
	}
	changed.Action.MessageID = domain.ID()
	changed.Action.ExpectedRevision = 5
	redo, e := f.a.ProductVisualLocal.PreviewProductVisualBackground(ctx, f.scope, changed, f.a.Gateway)
	if e != nil || redo.Selection.Generation != 2 || !strings.HasSuffix(redo.Prompt, changed.RedoNote) || f.calls.Load() != 1 {
		t.Fatal("redo preview dispatched or lost original", redo, e)
	}
	productRenderWire(t, "background-preview", v)
	productRenderWire(t, "background-admission-accepted", got[0])
	productRenderWire(t, "background-candidate", pin)
	productRenderWire(t, "background-selection-receipt", selectedReceipt)
	productRenderWire(t, "background-rejection-receipt", rejected)
	productRenderWire(t, "background-redo-preview", redo)
}

func TestProductVisualMethodPGSourceWithdrawalAndUnknownNeverRedo(t *testing.T) {
	for _, kind := range []string{"withdrawn", "unknown-cancelled"} {
		t.Run(kind, func(t *testing.T) {
			f := newProductMethodFixture(t)
			ctx := context.Background()
			admitted := f.admitMethod(t)
			req := f.background(t, admitted)
			v, e := f.a.ProductVisualLocal.PreviewProductVisualBackground(ctx, f.scope, req, f.a.Gateway)
			if e != nil {
				t.Fatal(e)
			}
			accepted, e := f.a.ProductVisualLocal.CreateProductVisualBackground(ctx, f.scope, CreateProductVisualBackgroundV1{Request: req, ExpectedPreviewDigest: v.Digest}, f.a.Gateway)
			if e != nil || accepted.State != "accepted" {
				t.Fatal(accepted, e)
			}
			run, e := f.a.Repo.Transition(ctx, v.Selection.RunID, Running, "")
			if e != nil {
				t.Fatal(e)
			}
			if kind == "withdrawn" {
				var revision int64
				if e = f.store.Pool.QueryRow(ctx, `SELECT revision FROM entity_detail_documents WHERE id=$1`, f.identity.DocumentID).Scan(&revision); e != nil {
					t.Fatal(e)
				}
				f.command(t, "entityDetails.withdraw", domain.Row{"id": f.identity.DocumentID, "versionId": f.identity.VersionID, "reason": "明确撤回商品资料"}, map[string]int64{f.identity.DocumentID: revision})
				result, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
				if e != nil || result.Outcome != "requires_input" || f.calls.Load() != 0 {
					t.Fatal("withdrawn source dispatched", result, e)
				}
			} else {
				render, request, e := compileProductVisualBackground(*run.ProductVisualBackground)
				if e != nil {
					t.Fatal(e)
				}
				owned, e := f.a.Repo.PrepareAttempt(ctx, run, Attempt{RunID: run.ID, OperationID: request.OperationID, Step: 1, Status: "dispatching", Request: request, Render: render, MethodConfigurationID: v.Selection.ConfigurationID})
				if e != nil || !owned {
					t.Fatal(owned, e)
				}
				// Simulate a crash after intent and a separate cancellation projection. The
				// actual durable Attempt, not the terminal-looking parent label, wins.
				if _, e = f.store.Pool.Exec(ctx, `UPDATE runtime_runs SET state='cancelled' WHERE id=$1`, run.ID); e != nil {
					t.Fatal(e)
				}
				next := req
				next.Action.MessageID = domain.ID()
				next.Action.ExpectedRevision = 2
				next.Generation = 2
				next.RedoNote = "换明亮背景"
				if _, e = f.a.ProductVisualLocal.PreviewProductVisualBackground(ctx, f.scope, next, f.a.Gateway); e == nil {
					t.Fatal("unknown charged operation redone")
				}
				if f.calls.Load() != 0 {
					t.Fatal("unknown automatically retried")
				}
			}
			old, e := f.a.ProductVisualLocal.ProductVisualBackgroundReceipt(ctx, f.scope, req.Action.InvocationID, req.Action.MessageID)
			if e != nil || !reflect.DeepEqual(old, accepted) {
				t.Fatal("original receipt changed with live source/state", e)
			}
		})
	}
}
