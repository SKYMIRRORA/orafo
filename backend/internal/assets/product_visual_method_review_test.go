package assets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"image"
	"image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// This fixture exercises the data transaction with real project originals and
// actual PNG files. Parent/renderer rows are explicitly local test fixtures; it
// does not claim a Production, provider or renderer execution took place.
type productMethodReviewFixture struct {
	*productVisualFixture
	in     domain.ProductVisualReviewRequestV1
	source domain.FrozenProductVisualSourceV1
	plan   domain.ProductVisualPlanV1
	design string
}

func productMethodJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func newProductMethodReviewFixture(t *testing.T) *productMethodReviewFixture {
	t.Helper()
	base := newProductVisualFixture(t)
	ctx := context.Background()
	id := base.detail(t, "identity", true)
	variant := domain.ID()
	fields := map[string]domain.DetailValue{}
	for _, f := range domain.DetailFields("product", "productVariant") {
		fields[f.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	fields["packagingText"] = domain.DetailValue{Knowledge: "none"}
	base.command(t, "entityDetails.save", domain.Row{"id": variant, "entityId": base.entity, "kind": "productVariant", "body": domain.DetailBody{SchemaVersion: 1, Name: "测试已核对包装", Fields: fields, SourceNature: "recorded", SourceNote: "本测试原图确无包装字", SourceTakeID: base.take.ID}}, nil)
	var version, hash string
	if e := base.s.Pool.QueryRow(ctx, `SELECT v.id::text,v.content_hash FROM entity_detail_documents d JOIN entity_detail_versions v ON v.id=d.draft_version_id WHERE d.id=$1`, variant).Scan(&version, &hash); e != nil {
		t.Fatal(e)
	}
	base.command(t, "entityDetails.confirm", domain.Row{"id": variant, "versionId": version}, map[string]int64{variant: base.revision(t, "entity_detail_documents", variant)})
	sel := base.selection(t, id)
	sel.Variant = &domain.ProductVisualDetailV1{DocumentID: variant, VersionID: version, ContentHash: hash}
	source, e := base.s.PreviewProductVisualSource(ctx, base.p, base.pr.ID, sel, base.a.VerifyProductVisualAsset)
	if e != nil {
		t.Fatal(e)
	}
	input := domain.ProductVisualInputV1{SchemaVersion: 1, Source: sel, Purpose: "明确本地事务测试", Directions: []domain.ProductVisualDirectionV1{{ID: domain.ID(), Title: "留白", Background: "浅色空白背景", BackgroundLighting: "均匀光"}}, Outputs: []string{"square"}, Placement: domain.ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "contain", Protection: []string{"shape", "packaging-text"}}, Copy: []domain.ProductVisualCopyV1{}, Budget: domain.ProductVisualBudgetV1{MaxRedoImages: 1, MaxDurationSeconds: 900}}
	plan, e := domain.CompileProductVisualPlanV1(source, input)
	if e != nil {
		t.Fatal(e)
	}
	f := &productMethodReviewFixture{productVisualFixture: base, source: source, plan: plan, design: domain.ID()}
	base.command(t, "entity.create", domain.Row{"id": f.design, "type": "design", "title": "测试画板", "properties": domain.Row{"width": 1080, "height": 1080, "background": "#ffffff", "elements": []any{}}}, nil)
	invocation, render, task, parentRun, run := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	makeImage := func(width int, target, operation string) domain.ProductVisualCandidateV1 {
		var b bytes.Buffer
		if e := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, width, width))); e != nil {
			t.Fatal(e)
		}
		a, take, e := base.a.RegisterOperationInBranchWithProvenance(ctx, base.p, base.pr.ID, base.pr.BranchID, target, operation, "real-local-fixture.png", "image/png", bytes.NewReader(b.Bytes()), domain.Row{"purpose": "data-transaction-test-not-provider"})
		if e != nil {
			t.Fatal(e)
		}
		return domain.ProductVisualCandidateV1{ItemID: domain.ID(), Generation: 1, OperationID: domain.ID(), RunID: run, TakeID: take.ID, AssetID: a.ID, SHA256: a.SHA256, Bytes: a.Size, Width: width, Height: width}
	}
	background := makeImage(1024, base.entity, run+"-step-0001-output-0")
	final := makeImage(1080, f.design, run+"-product-visual-render-v1")
	pin := domain.ProductVisualOutputPinV1{InvocationID: invocation, Size: "square", SourceDigest: source.Digest, PlanDigest: plan.Digest, Background: background, Design: domain.ProductVisualEntityV1{EntityID: f.design, Revision: 1}, RenderID: render, RenderInputDigest: strings.Repeat("a", 64), RenderProfileDigest: strings.Repeat("b", 64), PNG: final}
	message := domain.ID()
	review := domain.ProductVisualReviewV1{SchemaVersion: 1, ID: domain.ProductVisualDerivedID(message, "review", "output"), ReviewerID: base.p.UserID, Output: pin, Decision: "accepted", ComparedOriginal: true, Checks: []domain.ProductVisualHumanCheckV1{}}
	for _, r := range domain.ProductVisualRequiredChecksV1(source, plan) {
		c := domain.ProductVisualHumanCheckV1{Key: r.Key, State: "pass", Visibility: "visible", Reason: "本地测试逐项核对原件 <>&\n无自动核对声明"}
		switch r.Basis {
		case "confirmed-author-fact":
			c.State = "not_applicable"
			c.Visibility = "not_visual"
			c.Reason = "容量依赖作者资料，图像无法证明"
		case "confirmed-packaging-fact":
			c.State = "not_applicable"
			c.Visibility = "not_visible"
			c.Reason = "已明确无包装文字且原图中无字"
		case "no-copy", "no-brand":
			c.State = "not_applicable"
			c.Visibility = "not_visual"
			c.Reason = "本次没有选择此项"
		}
		review.Checks = append(review.Checks, c)
	}
	f.in = domain.ProductVisualReviewRequestV1{Action: domain.ProductVisualActionV1{InvocationID: invocation, MessageID: message, BranchID: base.pr.BranchID, ExpectedRevision: 1, SourceDigest: source.Digest, PlanDigest: plan.Digest}, Review: review}
	exec := func(sql string, args ...any) {
		if _, e := base.s.Pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	for _, r := range []string{parentRun, run} {
		state := "succeeded"
		if r == parentRun {
			state = "running"
		} // Parent awaits explicit QC/package; only the local renderer has completed.
		exec(`INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,$6,'{}')`, r, base.p.WorkspaceID, base.pr.ID, base.p.UserID, domain.ID(), state)
	}
	for _, p := range []struct{ id, run string }{{invocation, parentRun}, {render, run}} {
		exec(`INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.id, p.run, base.p.WorkspaceID, base.pr.ID, base.pr.BranchID, base.p.UserID, productMethodJSON(domain.Row{"domainProfile": domain.Row{"schemaVersion": 1, "kind": domain.ProductVisualMethodProfileV1, "invocationId": p.id}}))
	}
	install, lock := domain.ID(), domain.ID()
	exec(`INSERT INTO runtime_skill_installs(id,workspace_id,project_id,source_namespace,skill_id,selected_version,status,dependency_lock_id,created_by,updated_by) VALUES($1,$2,$3,'builtin','test.product-method-only','0.0.0','enabled',$4,$5,$5)`, install, base.p.WorkspaceID, base.pr.ID, lock, base.p.UserID)
	exec(`INSERT INTO product_visual_method_invocations(invocation_id,workspace_id,project_id,branch_id,actor_id,input,frozen_source,frozen_plan,dependency_lock,renderer_profile_digest,selected_background) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, invocation, base.p.WorkspaceID, base.pr.ID, base.pr.BranchID, base.p.UserID, productMethodJSON(input), productMethodJSON(source), productMethodJSON(plan), productMethodJSON(domain.Row{"id": lock, "installId": install}), pin.RenderProfileDigest, productMethodJSON(background))
	exec(`INSERT INTO production_tasks(id,plan_id,local_id,run_id,spec,frozen) VALUES($1,$2,'test-local-render',$3,'{}','{}')`, task, render, run)
	exec(`INSERT INTO product_visual_render_bindings(plan_id,task_id,run_id,generation,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,binding,binding_hash) VALUES($1,$2,$3,1,$4,$5,$6,$7,'test fixture only',$8,'{}',$8)`, render, task, run, base.p.WorkspaceID, base.pr.ID, base.pr.BranchID, base.p.UserID, strings.Repeat("f", 64))
	exec(`INSERT INTO product_visual_method_renders(render_id,invocation_id,output_size,request,output) VALUES($1,$2,'square','{}',$3)`, render, invocation, productMethodJSON(pin))
	return f
}

func (f *productMethodReviewFixture) verify(ctx context.Context, tx pgx.Tx, p data.Principal, r data.ProductVisualMethodRecordV1, pin domain.ProductVisualOutputPinV1) error {
	var raw []byte
	var revision int64
	if e := tx.QueryRow(ctx, `SELECT output FROM product_visual_method_renders WHERE render_id=$1 AND invocation_id=$2`, pin.RenderID, r.InvocationID).Scan(&raw); e != nil {
		return e
	}
	var actual domain.ProductVisualOutputPinV1
	if json.Unmarshal(raw, &actual) != nil || actual != pin {
		return domain.E("product_visual_output_changed", "测试实际输出pin变化")
	}
	if e := tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, pin.Design.EntityID).Scan(&revision); e != nil {
		return e
	}
	if revision != pin.Design.Revision {
		return domain.E("product_visual_output_changed", "保存设计已经改变")
	}
	if e := data.VerifyProductVisualCandidateTx(ctx, tx, p, r.Source.Scope, pin.Background, r.Source.Selection.Product.EntityID, pin.Background.RunID+"-step-0001-output-0", f.a.VerifyProductVisualAsset); e != nil {
		return e
	}
	return data.VerifyProductVisualCandidateTx(ctx, tx, p, r.Source.Scope, pin.PNG, pin.Design.EntityID, pin.PNG.RunID+"-product-visual-render-v1", f.a.VerifyProductVisualAsset)
}
func TestProductVisualMethodPGReviewConcurrentReplayAndReadPermission(t *testing.T) {
	f := newProductMethodReviewFixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make(chan data.ProductVisualReviewReceiptV1, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := f.s.ReviewProductVisualOutput(ctx, f.p, f.pr.ID, f.in, f.a.VerifyProductVisualAsset, f.verify)
			results <- r
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var first data.ProductVisualReviewReceiptV1
	for r := range results {
		if r.State != "accepted" || r.Revision != 2 {
			t.Fatal(r)
		}
		if first.Request == nil {
			first = r
		} else if !reflect.DeepEqual(first, r) {
			t.Fatal("same action replay drift")
		}
	}
	var count int
	if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM product_visual_method_reviews`).Scan(&count); e != nil || count != 1 {
		t.Fatal("duplicate review", count, e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	got, e := f.s.ProductVisualReviewReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, f.in.Action.InvocationID, f.in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, first) {
		t.Fatal("read original after write permission loss", e)
	}
	if _, e = f.s.ReviewProductVisualOutput(ctx, f.p, f.pr.ID, f.in, f.a.VerifyProductVisualAsset, f.verify); productVisualErr(e) != "forbidden" {
		t.Fatal("viewer wrote review", e)
	}
	if !strings.Contains(first.CanonicalRequest, `\u003c\u003e\u0026\n`) {
		t.Fatal("not original Go canonical bytes")
	}
}
func TestProductVisualMethodPGTransientDoesNotRejectAndStaleIsDurable(t *testing.T) {
	f := newProductMethodReviewFixture(t)
	ctx := context.Background()
	transient := func(context.Context, pgx.Tx, data.Principal, data.ProductVisualMethodRecordV1, domain.ProductVisualOutputPinV1) error {
		return errors.New("local IO temporarily unavailable")
	}
	if _, e := f.s.ReviewProductVisualOutput(ctx, f.p, f.pr.ID, f.in, f.a.VerifyProductVisualAsset, transient); e == nil {
		t.Fatal("IO failure accepted")
	}
	nf, e := f.s.ProductVisualReviewReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, f.in.Action.InvocationID, f.in.Action.MessageID)
	if e != nil || nf.State != "not_found" {
		t.Fatal("transient turned permanent", e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.design); e != nil {
		t.Fatal(e)
	}
	rejected, e := f.s.ReviewProductVisualOutput(ctx, f.p, f.pr.ID, f.in, f.a.VerifyProductVisualAsset, f.verify)
	if e != nil || rejected.State != "rejected" || rejected.Code != "product_visual_output_changed" {
		t.Fatal("stale output", rejected, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision-1 WHERE id=$1`, f.design); e != nil {
		t.Fatal(e)
	}
	again, e := f.s.ReviewProductVisualOutput(ctx, f.p, f.pr.ID, f.in, f.a.VerifyProductVisualAsset, f.verify)
	if e != nil || !reflect.DeepEqual(rejected, again) {
		t.Fatal("original rejection changed", e)
	}
	changed := f.in
	changed.Review.Checks = append([]domain.ProductVisualHumanCheckV1{}, f.in.Review.Checks...)
	changed.Review.Checks[0].Reason = "changed original intent"
	if _, e = f.s.ReviewProductVisualOutput(ctx, f.p, f.pr.ID, changed, f.a.VerifyProductVisualAsset, f.verify); productVisualErr(e) != "idempotency_conflict" {
		t.Fatal("same ID different semantics", e)
	}
}

func TestProductVisualMethodPGTerminalParentCannotRecordNewQualityClaim(t *testing.T) {
	f := newProductMethodReviewFixture(t)
	ctx := context.Background()
	if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET state='succeeded' WHERE id=(SELECT run_id FROM production_plans WHERE id=$1)`, f.in.Action.InvocationID); e != nil {
		t.Fatal(e)
	}
	r, e := f.s.ReviewProductVisualOutput(ctx, f.p, f.pr.ID, f.in, f.a.VerifyProductVisualAsset, f.verify)
	if e != nil || r.State != "rejected" || r.Code != "product_visual_method_conflict" {
		t.Fatal("terminal parent received new QC", r, e)
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM product_visual_method_reviews`).Scan(&count); e != nil || count != 0 {
		t.Fatal("terminal quality recorded", e, count)
	}
}
