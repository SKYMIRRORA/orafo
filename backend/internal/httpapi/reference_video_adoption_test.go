package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func referenceAdoptionFixture(t *testing.T) (*referenceHTTPFixture, domain.ReferenceVideoAdoptionRequestV1) {
	t.Helper()
	f := referenceHTTPFixtureNew(t)
	f.execute(t, f.admit(t))
	doc := f.review(t).Document
	for _, i := range []int{0, 2} {
		var rec data.ReferenceVideoReviewReceiptV1
		r := referenceReviewWrite(doc, i)
		f.call(t, "POST", f.path()+"/review", r, &rec)
		if rec.Document == nil {
			t.Fatal(rec)
		}
		doc = *rec.Document
		r = domain.ReferenceVideoReviewWriteV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: f.project.BranchID, ExpectedRevision: doc.Revision, ExpectedDigest: doc.Digest, SegmentID: doc.Segments[i].ID, Kind: "draft", Draft: &domain.ReferenceVideoShotDraftV1{Title: fmt.Sprintf("自己的镜头 %d", i), Content: "<>& 中文\n作者自己的动作与场景", DurationSeconds: float64(3 + i)}}
		f.call(t, "POST", f.path()+"/review", r, &rec)
		if rec.Document == nil {
			t.Fatal(rec)
		}
		doc = *rec.Document
	}
	return f, domain.ReferenceVideoAdoptionRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, ExpectedReviewRevision: doc.Revision, ExpectedReviewDigest: doc.Digest, Kind: "adopt", Reason: "核对原段，只采用自己的文字与明确原帧", Shots: []domain.ReferenceVideoShotPlacementV1{{SegmentID: doc.Segments[0].ID, X: 80, Y: 120}, {SegmentID: doc.Segments[2].ID, X: 450, Y: 120}}}
}
func (f *referenceHTTPFixture) adoptionPreview(t *testing.T, r domain.ReferenceVideoAdoptionRequestV1) domain.ReferenceVideoAdoptionPlanV1 {
	t.Helper()
	var out domain.ReferenceVideoAdoptionPlanV1
	f.call(t, "POST", f.path()+"/adoption-preview", r, &out)
	if !domain.ValidSHA256(out.Digest) {
		t.Fatal("no exact plan")
	}
	return out
}
func (f *referenceHTTPFixture) adopt(t *testing.T, plan domain.ReferenceVideoAdoptionPlanV1) data.ReferenceVideoAdoptionReceiptV1 {
	t.Helper()
	var out data.ReferenceVideoAdoptionReceiptV1
	f.call(t, "POST", f.path()+"/adoptions", domain.ReferenceVideoAdoptionSubmitV1{Request: plan.Request, PlanDigest: plan.Digest, Confirmed: true}, &out)
	return out
}
func TestReferenceVideoAdoptionHTTPActualGroupReceiptAndUndo(t *testing.T) {
	f, r := referenceAdoptionFixture(t)
	ctx := context.Background()
	before := f.review(t).Document
	var countsBefore, countsPreview string
	countSQL := `SELECT jsonb_build_array((SELECT count(*) FROM creative_entities),(SELECT count(*) FROM assets),(SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM outbox))::text`
	if e := f.store.Pool.QueryRow(ctx, countSQL).Scan(&countsBefore); e != nil {
		t.Fatal(e)
	}
	plan := f.adoptionPreview(t, r)
	again := f.adoptionPreview(t, r)
	if !reflect.DeepEqual(plan, again) || len(plan.Items) != 2 || len(plan.Changes) != 12 || !reflect.DeepEqual(plan.PrivateFields, []string{"asset.storage_key"}) {
		t.Fatal("deterministic full plan", plan)
	}
	if e := f.store.Pool.QueryRow(ctx, countSQL).Scan(&countsPreview); e != nil || countsPreview != countsBefore {
		t.Fatal("preview had side effect", countsBefore, countsPreview, e)
	}
	if strings.Contains(string(productHTTPJSON(plan)), "storage_key\":") || strings.Contains(string(productHTTPJSON(plan)), "reference-preview-only") {
		t.Fatal("private path leaked")
	}
	submit := domain.ReferenceVideoAdoptionSubmitV1{Request: r, PlanDigest: plan.Digest, Confirmed: true}
	var rec data.ReferenceVideoAdoptionReceiptV1
	body := f.call(t, "POST", f.path()+"/adoptions", submit, &rec)
	if rec.State != "accepted" || rec.Result == nil || rec.RequestHash != data.Hash(rec.CanonicalRequest) || rec.CommandHash != data.Hash(rec.CanonicalCommand) || !strings.Contains(rec.CanonicalRequest, `采用`) {
		t.Fatalf("receipt %s", body)
	}
	if !reflect.DeepEqual(rec.Result.Changes, plan.Changes) {
		t.Fatal("real full changes differed")
	}
	var recovered data.ReferenceVideoAdoptionReceiptV1
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &recovered)
	if !reflect.DeepEqual(rec, recovered) {
		t.Fatal("original receipt changed")
	}
	if !reflect.DeepEqual(before, f.review(t).Document) {
		t.Fatal("original review/U2 changed")
	}
	for _, i := range plan.Items {
		var selected bool
		var status string
		var size int
		var hash string
		if e := f.store.Pool.QueryRow(ctx, `SELECT t.selected,t.status,a.size,a.sha256 FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1`, i.TakeID).Scan(&selected, &status, &size, &hash); e != nil || selected || status != "candidate" || hash != i.Segment.Evidence.PNGSHA256 || int64(size) != i.Segment.Evidence.PNGBytes {
			t.Fatal("reference falsely became selected/generated", e)
		}
		resolved, e := f.s.Assets.Resolve(ctx, f.p, i.AssetID)
		if e != nil {
			t.Fatal(e)
		}
		png, e := os.ReadFile(resolved)
		if e != nil || data.Hash(string(png)) != i.Segment.Evidence.PNGSHA256 || int64(len(png)) != i.Segment.Evidence.PNGBytes {
			t.Fatal("adopted PNG differs from source frame", e)
		}
	}
	var clips int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM clips`).Scan(&clips)
	if clips != 0 {
		t.Fatal("adoption altered timeline")
	}
	undo := domain.ReferenceVideoAdoptionRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: r.BranchID, ExpectedReviewRevision: r.ExpectedReviewRevision, ExpectedReviewDigest: r.ExpectedReviewDigest, Kind: "undo", OriginalCommandID: r.CommandID, Reason: "明确撤回这组新镜头"}
	undoPlan := f.adoptionPreview(t, undo)
	if len(undoPlan.Changes) != 12 {
		t.Fatal("undo omitted resource")
	}
	undoRec := f.adopt(t, undoPlan)
	if undoRec.State != "accepted" {
		t.Fatal("undo", undoRec)
	}
	for _, i := range plan.Items {
		var exists bool
		f.store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1) OR EXISTS(SELECT 1 FROM assets WHERE id=$2) OR EXISTS(SELECT 1 FROM takes WHERE id=$3)`, i.EntityID, i.AssetID, i.TakeID).Scan(&exists)
		if exists {
			t.Fatal("partial undo")
		}
	}
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &recovered)
	if !reflect.DeepEqual(rec, recovered) {
		t.Fatal("undo rewrote original receipt")
	}
	replay := f.adopt(t, plan)
	if !reflect.DeepEqual(rec, replay) {
		t.Fatal("original retry duplicated after undo")
	}
	referenceWire(t, "adoption-request", submit)
	referenceWire(t, "adoption-plan", plan)
	referenceWire(t, "adoption-receipt", rec)
	referenceWire(t, "adoption-get", recovered)
	referenceWire(t, "undo-plan", undoPlan)
	referenceWire(t, "undo-receipt", undoRec)
}
func TestReferenceVideoAdoptionConcurrentAndStaleDurable(t *testing.T) {
	f, r := referenceAdoptionFixture(t)
	plan := f.adoptionPreview(t, r)
	v := domain.ReferenceVideoAdoptionSubmitV1{Request: r, PlanDigest: plan.Digest, Confirmed: true}
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, e := f.a.ReferenceVideoLocal.ApplyAdoption(context.Background(), f.p, f.scope, f.in.OperationID, v)
			if e == nil && (out.State != "accepted" || out.Result == nil || out.Result.CommandID != r.CommandID) {
				e = fmt.Errorf("wrong receipt")
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var count int
	f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM commands WHERE id=$1`, r.CommandID).Scan(&count)
	if count != 1 {
		t.Fatal("duplicate command")
	}
	r.CommandID = domain.ID()
	stalePlan := f.adoptionPreview(t, r)
	doc := f.review(t).Document
	req := referenceReviewWrite(doc, 1)
	var rr data.ReferenceVideoReviewReceiptV1
	f.call(t, "POST", f.path()+"/review", req, &rr)
	denied := f.adopt(t, stalePlan)
	if denied.State != "rejected" || denied.Code != "reference_video_conflict" {
		t.Fatal("stale not durable", denied)
	}
	var recovered data.ReferenceVideoAdoptionReceiptV1
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &recovered)
	if !reflect.DeepEqual(denied, recovered) {
		t.Fatal("rejection changed")
	}
	referenceWire(t, "adoption-rejected", denied)
}
func TestReferenceVideoAdoptionUndoABAAndGenericBypass(t *testing.T) {
	f, r := referenceAdoptionFixture(t)
	plan := f.adoptionPreview(t, r)
	rec := f.adopt(t, plan)
	if rec.State != "accepted" {
		t.Fatal(rec)
	}
	item := plan.Items[0]
	undo := domain.ReferenceVideoAdoptionRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: r.BranchID, ExpectedReviewRevision: r.ExpectedReviewRevision, ExpectedReviewDigest: r.ExpectedReviewDigest, Kind: "undo", OriginalCommandID: r.CommandID, Reason: "撤回原采用"}
	pre := f.adoptionPreview(t, undo)
	// Real commands B -> C -> B retain later revisions; old undo must not erase them.
	for i, title := range []string{"后来修改", item.Segment.Draft.Title} {
		c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), Type: "entity.update", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, CorrelationID: domain.ID(), Scope: domain.Scope{EntityIDs: []string{item.EntityID}}, ExpectedRevisions: map[string]int64{item.EntityID: int64(i + 1)}, Payload: productHTTPJSON(domain.Row{"id": item.EntityID, "title": title})}
		if _, e := f.store.Execute(context.Background(), f.p, c); e != nil {
			t.Fatal(e)
		}
	}
	denied := f.adopt(t, pre)
	if denied.State != "rejected" || denied.Code != "reference_video_conflict" {
		t.Fatal("ABA undo overwrote", denied)
	}
	var c domain.Command
	if e := json.Unmarshal([]byte(rec.CanonicalCommand), &c); e != nil {
		t.Fatal(e)
	}
	c.CommandID = domain.ID()
	c.CorrelationID = c.CommandID
	if _, e := f.store.Execute(context.Background(), f.p, c); e == nil {
		t.Fatal("public forged capability accepted")
	}
	c.Type = "command.undo"
	c.CommandID = domain.ID()
	c.Payload = productHTTPJSON(domain.Row{"commandId": r.CommandID})
	if _, e := f.store.Execute(context.Background(), f.p, c); e == nil {
		t.Fatal("generic undo bypassed strict history")
	}
	referenceWire(t, "adoption-undo-aba-rejected", denied)
}

func TestReferenceVideoAdoptionLeaseTransientPermissionAndUseCompanion(t *testing.T) {
	f, r := referenceAdoptionFixture(t)
	ctx := context.Background()
	plan := f.adoptionPreview(t, r)
	var missing data.ReferenceVideoAdoptionReceiptV1
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &missing)
	if missing.State != "not_found" || missing.Request != nil {
		t.Fatal(missing)
	}
	bad := domain.ReferenceVideoAdoptionSubmitV1{Request: r, PlanDigest: plan.Digest, Confirmed: true, EditLeases: []domain.EditLeaseProof{{ResourceKind: "mask", ResourceID: plan.Items[0].EntityID}}}
	rr := request(f.s, "POST", f.path()+"/adoptions", bad, f.cookie, f.csrf)
	if rr.Code != 400 {
		t.Fatal("bad lease", rr.Code, rr.Body.String())
	}
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &missing)
	if missing.State != "not_found" {
		t.Fatal("renewable proof failure became permanent")
	}
	rec := f.adopt(t, plan)
	if rec.State != "accepted" {
		t.Fatal(rec)
	}
	// Same original full receipt remains readable after editor -> viewer.
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	var recovered data.ReferenceVideoAdoptionReceiptV1
	f.call(t, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, &recovered)
	if !reflect.DeepEqual(rec, recovered) {
		t.Fatal("read after edit permission removed")
	}
	if rr = request(f.s, "POST", f.path()+"/adoptions", bad, f.cookie, f.csrf); rr.Code != 403 {
		t.Fatal("viewer write", rr.Code)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	undo := domain.ReferenceVideoAdoptionRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: r.BranchID, ExpectedReviewRevision: r.ExpectedReviewRevision, ExpectedReviewDigest: r.ExpectedReviewDigest, Kind: "undo", OriginalCommandID: r.CommandID, Reason: "撤回原采用"}
	pre := f.adoptionPreview(t, undo)
	var recordID string
	f.store.Pool.QueryRow(ctx, `SELECT id::text FROM asset_use_records WHERE asset_id=$1`, plan.Items[0].AssetID).Scan(&recordID)
	values := domain.UnknownAssetUseValues()
	values.SourceName = "作者后续明确登记原件来源"
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), Type: "assetUse.save", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, CorrelationID: domain.ID(), Scope: domain.Scope{EntityIDs: []string{}, AssetIDs: []string{plan.Items[0].AssetID}}, ExpectedRevisions: map[string]int64{recordID: 1}, Payload: productHTTPJSON(domain.Row{"assetId": plan.Items[0].AssetID, "values": values, "reason": "后续登记", "confirmImported": false})}
	if _, e := f.store.Execute(ctx, f.p, c); e != nil {
		t.Fatal(e)
	}
	denied := f.adopt(t, pre)
	if denied.State != "rejected" {
		t.Fatal("later use record overwritten", denied)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	rr = request(f.s, "GET", f.path()+"/adoptions/"+r.CommandID+f.query(), nil, f.cookie, f.csrf)
	if rr.Code != 401 && rr.Code != 403 {
		t.Fatal("revoked source receipt leaked", rr.Code, rr.Body.String())
	}
	referenceWire(t, "adoption-not-found", missing)
	referenceWire(t, "use-companion-undo-rejected", denied)
}
