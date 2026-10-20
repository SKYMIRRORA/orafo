package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	_ "image/png"
	"orafo/internal/domain"
	"os"
	"reflect"
	"testing"
)

func (f *productMethodFixture) confirmNoPackagingText(t *testing.T) {
	t.Helper()
	id := domain.ID()
	fields := map[string]domain.DetailValue{}
	for _, field := range domain.DetailFields("product", "productVariant") {
		fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	fields["packagingText"] = domain.DetailValue{Knowledge: "none"}
	f.command(t, "entityDetails.save", domain.Row{"id": id, "entityId": f.product, "kind": "productVariant", "body": domain.DetailBody{SchemaVersion: 1, Name: "合成原件检查", Fields: fields, SourceNature: "recorded", SourceNote: "本地合成像素没有包装文字，仅用于测试", SourceTakeID: f.request.Input.Source.Original.TakeID}}, nil)
	var version, hash string
	var rev int64
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT d.revision,v.id::text,v.content_hash FROM entity_detail_documents d JOIN entity_detail_versions v ON v.id=d.draft_version_id WHERE d.id=$1`, id).Scan(&rev, &version, &hash); e != nil {
		t.Fatal(e)
	}
	f.command(t, "entityDetails.confirm", domain.Row{"id": id, "versionId": version}, map[string]int64{id: rev})
	f.request.Input.Source.Variant = &domain.ProductVisualDetailV1{DocumentID: id, VersionID: version, ContentHash: hash}
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT revision FROM creative_entities WHERE id=$1`, f.product).Scan(&f.request.Input.Source.Product.Revision); e != nil {
		t.Fatal(e)
	}
}
func (f *productMethodFixture) renderRequest(t *testing.T, admitted ProductVisualInvocationReceiptV1, design domain.ProductVisualDesignPlanV1) ProductVisualMethodRenderRequestV1 {
	t.Helper()
	return ProductVisualMethodRenderRequestV1{Action: f.background(t, admitted).Action, OutputSize: design.Request.OutputSize, Design: domain.ProductVisualEntityV1{EntityID: design.DesignID, Revision: 1}}
}
func (f *productMethodFixture) acceptRender(t *testing.T, r ProductVisualMethodRenderRequestV1) ProductVisualMethodRenderReceiptV1 {
	t.Helper()
	s := f.a.ProductVisualLocal
	ctx := context.Background()
	v, e := s.PreviewProductVisualMethodRender(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	accepted, e := s.CreateProductVisualMethodRender(ctx, f.scope, CreateProductVisualMethodRenderV1{Request: r, ExpectedPreviewDigest: v.Digest})
	if e != nil || accepted.State != "accepted" {
		t.Fatal(e, accepted.State, accepted.Code)
	}
	return accepted
}
func (f *productMethodFixture) reviewRequest(t *testing.T, admitted ProductVisualInvocationReceiptV1, pin domain.ProductVisualOutputPinV1) domain.ProductVisualReviewRequestV1 {
	t.Helper()
	action := f.background(t, admitted).Action
	review := domain.ProductVisualReviewV1{SchemaVersion: 1, ID: domain.ProductVisualDerivedID(action.MessageID, "review", "output"), ReviewerID: f.p.UserID, Output: pin, Decision: "accepted", ComparedOriginal: true, Checks: []domain.ProductVisualHumanCheckV1{}}
	for _, required := range domain.ProductVisualRequiredChecksV1(admitted.Preview.Source, admitted.Preview.Plan) {
		c := domain.ProductVisualHumanCheckV1{Key: required.Key, State: "pass", Visibility: "visible", Reason: "合成测试明确填写的核对，不是自动质量通过"}
		switch required.Basis {
		case "confirmed-author-fact":
			c.State = "not_applicable"
			c.Visibility = "not_visual"
			c.Reason = "资料容量不是图像能够证明的事实"
		case "confirmed-packaging-fact":
			c.State = "not_applicable"
			c.Visibility = "not_visible"
			c.Reason = "已明确原合成图无包装文字"
		case "no-copy", "no-brand":
			c.State = "not_applicable"
			c.Visibility = "not_visual"
			c.Reason = "本计划未选择此项"
		}
		review.Checks = append(review.Checks, c)
	}
	return domain.ProductVisualReviewRequestV1{Action: action, Review: review}
}

func TestProductVisualMethodPGThreeSizesActualPNGReviewAndHistoricalBytes(t *testing.T) {
	f := newProductMethodFixture(t)
	f.request.Input.Outputs = []string{"square", "portrait", "landscape"}
	f.confirmNoPackagingText(t)
	ctx := context.Background()
	admitted, bg := f.selectedBackground(t)
	originalImage, _, e := image.Decode(bytes.NewReader(f.png))
	if e != nil {
		t.Fatal(e)
	}
	receipts := []ProductVisualMethodRenderReceiptV1{}
	plans := []domain.ProductVisualDesignPlanV1{}
	for _, size := range f.request.Input.Outputs {
		design := f.previewDesign(t, f.designRequest(t, admitted, bg, size))
		f.applyDesign(t, design)
		plans = append(plans, design)
		r := f.renderRequest(t, admitted, design)
		accepted := f.acceptRender(t, r)
		receipts = append(receipts, accepted)
		again, e := f.a.ProductVisualLocal.CreateProductVisualMethodRender(ctx, f.scope, *accepted.Request)
		if e != nil || !reflect.DeepEqual(again, accepted) {
			t.Fatal("same original render", e)
		}
		// A new action must not silently render the same saved revision twice.
		r.Action = f.background(t, admitted).Action
		if _, e = f.a.ProductVisualLocal.PreviewProductVisualMethodRender(ctx, f.scope, r); e == nil {
			t.Fatal("duplicate saved revision")
		}
	}
	outputs := []domain.ProductVisualOutputPinV1{}
	for i, receipt := range receipts {
		plan, e := f.a.Repo.Production(ctx, receipt.Preview.RenderID)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.execute(t, plan); e != nil {
			t.Fatal(e)
		}
		output, e := f.a.ProductVisualLocal.ProductVisualMethodOutput(ctx, f.scope, f.request.InvocationID, plan.ID)
		if e != nil {
			t.Fatal(e)
		}
		outputs = append(outputs, output)
		if output.PNG.Width != receipt.Preview.Width || output.PNG.Height != receipt.Preview.Height {
			t.Fatal("actual dimensions")
		}
		file, e := f.assets.Resolve(ctx, f.p, output.PNG.AssetID)
		if e != nil {
			t.Fatal(e)
		}
		raw, e := os.ReadFile(file)
		if e != nil || imageHash(raw) != output.PNG.SHA256 || int64(len(raw)) != output.PNG.Bytes {
			t.Fatal("actual download bytes", e)
		}
		got, _, e := image.Decode(bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		for y := 0; y < 12; y++ {
			for x := 0; x < 18; x++ {
				a, b, c, d := got.At(x+20, y+20).RGBA()
				w, z, v, u := originalImage.At(x, y).RGBA()
				if a != w || b != z || c != v || d != u {
					t.Fatalf("protected pixel changed at %d/%d in %s", x, y, output.Size)
				}
			}
		}
		spool, e := os.ReadFile(f.a.productVisualSpool(plan.Tasks[0].RunID))
		if e != nil {
			t.Fatal(e)
		}
		var stored struct {
			PNG []byte `json:"pngBase64"`
		}
		if json.Unmarshal(spool, &stored) != nil || !bytes.Equal(stored.PNG, raw) {
			t.Fatal("preview spool and registered download differ")
		}
		// Generic acceptance cannot stand in for the six groups of human QC.
		current, err := f.a.Repo.Production(ctx, plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		task := current.Tasks[0]
		if _, err = f.a.Repo.AcceptProductionInput(ctx, ProductionInput{MessageID: domain.ID(), PlanID: plan.ID, ActorID: f.p.UserID, Kind: "accept", TaskIDs: []string{task.ID}, ExpectedPlanRevision: current.Revision, ExpectedTaskRevisions: map[string]int64{task.ID: task.Revision}}); err == nil {
			t.Fatal("generic acceptance bypassed QC")
		}
		review := f.reviewRequest(t, admitted, output)
		recorded, e := f.a.ProductVisualLocal.RecordProductVisualReview(ctx, f.p, f.project.ID, review)
		if e != nil || recorded.State != "accepted" {
			t.Fatal("actual output review", e, recorded.State, recorded.Code)
		}
		originalReview, err := f.a.ProductVisualLocal.RecordProductVisualReview(ctx, f.p, f.project.ID, review)
		if err != nil || !reflect.DeepEqual(recorded, originalReview) {
			t.Fatal("QC replay", err)
		}
		current, err = f.a.Repo.Production(ctx, plan.ID)
		if err != nil || current.Tasks[0].State != "accepted" || current.Artifacts[0].Disposition != "accepted" {
			t.Fatal("human QC failed to settle original task", err)
		}
		var count int
		if err = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_inputs WHERE plan_id=$1 AND receipt='applied' AND kind='accept'`, plan.ID).Scan(&count); err != nil || count != 1 {
			t.Fatal("QC original input count", count, err)
		}
		if _, err = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); err != nil {
			t.Fatal(err)
		}
		current, err = f.a.Repo.Production(ctx, plan.ID)
		if err != nil || current.State != Succeeded {
			t.Fatal("reviewed child did not finish", current.State, err)
		}
		productRenderWire(t, "render-"+output.Size+"-accepted", receipt)
		productRenderWire(t, "render-"+output.Size+"-actual", output)
		productRenderWire(t, "render-"+output.Size+"-review", recorded)
		if i == 0 {
			tampered := review
			tampered.Action = f.background(t, admitted).Action
			tampered.Review.ID = domain.ProductVisualDerivedID(tampered.Action.MessageID, "review", "output")
			tampered.Review.Output.PNG.SHA256 = admitted.Preview.Source.Original.SHA256
			denied, e := f.a.ProductVisualLocal.RecordProductVisualReview(ctx, f.p, f.project.ID, tampered)
			if e != nil || denied.State != "rejected" {
				t.Fatal("caller forged PNG accepted", e, denied.State)
			}
		}
	}
	// Editing one output preserves its old actual bytes, while preventing old
	// author checks from being applied as if they described the new design.
	update := plans[0].Request
	update.Action = f.background(t, admitted).Action
	update.Kind = "design.update"
	update.ExpectedDesignRevision = 1
	update.Properties.Elements[1].X = 50
	f.applyDesign(t, f.previewDesign(t, update))
	old, e := f.a.ProductVisualLocal.ProductVisualMethodOutput(ctx, f.scope, f.request.InvocationID, outputs[0].RenderID)
	if e != nil || !reflect.DeepEqual(old, outputs[0]) {
		t.Fatal("historical PNG lost on edit", e)
	}
	review := f.reviewRequest(t, admitted, old)
	if _, e = f.a.ProductVisualLocal.RecordProductVisualReview(ctx, f.p, f.project.ID, review); e == nil {
		t.Fatal("old output accepted after design changed")
	}
	var selected, attempts int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM takes WHERE selected AND entity_id IN(SELECT design_id FROM product_visual_method_designs WHERE invocation_id=$1)),(SELECT count(*) FROM runtime_attempts a JOIN product_visual_render_bindings b ON b.run_id=a.run_id)`, f.request.InvocationID).Scan(&selected, &attempts); e != nil || selected != 0 || attempts != 0 || f.calls.Load() != 1 {
		t.Fatal("render became adoption or model call", selected, attempts, f.calls.Load(), e)
	}
}

func TestProductVisualMethodPGRenderParentPauseAndSourceWithdrawal(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	admitted, bg := f.selectedBackground(t)
	design := f.previewDesign(t, f.designRequest(t, admitted, bg, "square"))
	f.applyDesign(t, design)
	receipt := f.acceptRender(t, f.renderRequest(t, admitted, design))
	plan, e := f.a.Repo.Production(ctx, receipt.Preview.RenderID)
	if e != nil {
		t.Fatal(e)
	}
	// Test-only control state injection isolates the worker fence; the public
	// method-control HTTP receipt is exercised separately once that API exists.
	if _, e = f.store.Pool.Exec(ctx, `UPDATE production_plans SET control='pause' WHERE id=$1`, f.request.InvocationID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.execute(t, plan); e != nil {
		t.Fatal(e)
	}
	var outputs int
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM product_visual_method_renders WHERE output IS NOT NULL`).Scan(&outputs); e != nil || outputs != 0 {
		t.Fatal("paused method rendered", outputs, e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE production_plans SET control='' WHERE id=$1`, f.request.InvocationID); e != nil {
		t.Fatal(e)
	}
	var rev int64
	if e = f.store.Pool.QueryRow(ctx, `SELECT revision FROM entity_detail_documents WHERE id=$1`, f.identity.DocumentID).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	f.command(t, "entityDetails.withdraw", domain.Row{"id": f.identity.DocumentID, "versionId": f.identity.VersionID, "reason": "原资料撤回"}, map[string]int64{f.identity.DocumentID: rev})
	if _, e = f.execute(t, plan); e != nil {
		t.Fatal(e)
	}
	current, e := f.a.Repo.Production(ctx, plan.ID)
	if e != nil {
		t.Fatal(e)
	}
	if current.Tasks[0].State != "blocked" || len(current.Artifacts) != 1 || current.Artifacts[0].ContractPassed || f.calls.Load() != 1 {
		t.Fatal("withdrawn source proceeded", current.Tasks[0].State)
	}
	original, e := f.a.ProductVisualLocal.ProductVisualMethodRenderReceipt(ctx, f.scope, f.request.InvocationID, receipt.MessageID)
	if e != nil || !reflect.DeepEqual(original, receipt) {
		t.Fatal("original admission replaced after source changed", e)
	}
}
