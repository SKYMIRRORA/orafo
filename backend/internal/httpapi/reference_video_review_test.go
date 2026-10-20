package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"strings"
	"sync"
	"testing"
)

func referenceAuthorObservation() domain.ReferenceVideoObservationV1 {
	return domain.ReferenceVideoObservationV1{Picture: domain.ReferenceVideoObservationFieldV1{State: "observed", Text: "颜色 <>& 与中文\n来自实际回放"}, PeopleAction: domain.ReferenceVideoObservationFieldV1{State: "uncertain", Text: ""}, Composition: domain.ReferenceVideoObservationFieldV1{State: "inferred", Text: "可能是固定机位"}, SoundRhythm: domain.ReferenceVideoObservationFieldV1{State: "uncertain", Text: "原片无音轨"}, Confirmed: true, Reason: "逐段回看；推断不当事实"}
}
func (f *referenceHTTPFixture) review(t *testing.T) harness.ReferenceVideoReviewViewV1 {
	t.Helper()
	var v harness.ReferenceVideoReviewViewV1
	f.call(t, "GET", f.path()+"/review"+f.query(), nil, &v)
	return v
}
func referenceReviewWrite(d domain.ReferenceVideoReviewDocumentV1, index int) domain.ReferenceVideoReviewWriteV1 {
	obs := referenceAuthorObservation()
	return domain.ReferenceVideoReviewWriteV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: d.Source.BranchID, ExpectedRevision: d.Revision, ExpectedDigest: d.Digest, SegmentID: d.Segments[index].ID, Kind: "observation", Observation: &obs}
}
func TestReferenceVideoReviewHTTPOriginalReceiptCASAndBoundary(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	f.in.Purpose = &domain.ReferenceVideoPurposeV1{Goal: "核对节奏 <>&\n再写自己的城市", Dimensions: []string{"narrative", "sound-rhythm"}}
	ad := f.admit(t)
	f.execute(t, ad)
	initial := f.review(t)
	if initial.Document.Revision != 1 || len(initial.Document.Segments) < 3 {
		t.Fatal("initial review", initial)
	}
	untouched, _ := json.Marshal(initial.Document.Segments[3])
	req := referenceReviewWrite(initial.Document, 2)
	var receipt data.ReferenceVideoReviewReceiptV1
	f.call(t, "POST", f.path()+"/review", req, &receipt)
	if receipt.State != "accepted" || receipt.Document == nil || receipt.Document.Revision != 2 || receipt.RequestHash != data.Hash(receipt.CanonicalRequest) || !strings.Contains(receipt.CanonicalRequest, `\u003c\u003e\u0026`) {
		t.Fatal("complete canonical author receipt", receipt)
	}
	var recovered data.ReferenceVideoReviewReceiptV1
	f.call(t, "GET", f.path()+"/review-operations/"+req.OperationID+f.query(), nil, &recovered)
	if string(productHTTPJSON(receipt)) != string(productHTTPJSON(recovered)) {
		t.Fatal("lost response changed original")
	}
	referenceWire(t, "review-write", req)
	referenceWire(t, "review-receipt", receipt)
	referenceWire(t, "review-get", recovered)
	// Other segments and the original algorithm result were not rewritten.
	after, _ := json.Marshal(receipt.Document.Segments[3])
	if string(untouched) != string(after) {
		t.Fatal("unselected segment changed")
	}
	var current harness.ReferenceVideoViewV1
	f.call(t, "GET", f.path()+f.query(), nil, &current)
	if current.Result == nil || current.Result.Digest != initial.Document.AnalysisDigest {
		t.Fatal("original analysis overwritten")
	}
	draft := domain.ReferenceVideoReviewWriteV1{SchemaVersion: 1, OperationID: domain.ID(), BranchID: f.project.BranchID, ExpectedRevision: 2, ExpectedDigest: receipt.Document.Digest, SegmentID: receipt.Document.Segments[2].ID, Kind: "draft", Draft: &domain.ReferenceVideoShotDraftV1{Title: "自己的镜头", Content: "自己的场景与动作", DurationSeconds: 2}}
	f.call(t, "POST", f.path()+"/review", draft, &receipt)
	if receipt.State != "accepted" {
		t.Fatal(receipt)
	}
	before := *receipt.Document
	bounds := []int64{before.Range.StartPTS}
	for _, seg := range before.Segments {
		bounds = append(bounds, seg.EndPTS)
	}
	bounds[1] = (bounds[0] + bounds[1]) / 2
	manual := f.in
	manual.OperationID = domain.ID()
	manual.Boundary = &harness.ReferenceVideoBoundaryInputV1{AnalysisID: f.in.OperationID, ExpectedReviewRevision: before.Revision, ExpectedReviewDigest: before.Digest, Selection: domain.ReferenceVideoBoundariesV1{SchemaVersion: 1, AnalysisDigest: before.AnalysisDigest, Boundaries: bounds, Confirmed: true, Reason: "人工调整第一处切点，其他段保留"}}
	var child harness.ReferenceVideoAdmissionV1
	f.call(t, "POST", f.base+"/analyses", manual, &child)
	if child.State != "accepted" {
		t.Fatal(child)
	}
	var childRecovered harness.ReferenceVideoAdmissionV1
	childPath := f.base + "/analyses/" + manual.OperationID
	f.call(t, "GET", childPath+"/admission"+f.query(), nil, &childRecovered)
	if string(productHTTPJSON(child)) != string(productHTTPJSON(childRecovered)) {
		t.Fatal("boundary original receipt drift")
	}
	var childControlIDs []string
	for _, kind := range []string{"pause", "resume"} {
		var current harness.ReferenceVideoViewV1
		f.call(t, "GET", childPath+f.query(), nil, &current)
		var control harness.ReferenceVideoControlReceiptV1
		input := harness.ReferenceVideoControlV1{MessageID: domain.ID(), BranchID: f.project.BranchID, ExpectedPlanRevision: current.Production.Revision, ExpectedTaskRevision: current.Production.Tasks[0].Revision, Kind: kind}
		f.call(t, "POST", childPath+"/controls", input, &control)
		if control.State != "accepted" {
			t.Fatal(control)
		}
		childControlIDs = append(childControlIDs, input.MessageID)
	}
	var history harness.ReferenceVideoOperationsV1
	f.call(t, "GET", f.path()+"/operations"+f.query(), nil, &history)
	for _, id := range childControlIDs {
		found := false
		for _, op := range history.Entries {
			if op.OperationID == id {
				found = op.Kind == "control" && op.ReceiptAnalysisID == manual.OperationID
			}
		}
		if !found {
			t.Fatal("root history lost child control receipt route", id, history)
		}
		var original harness.ReferenceVideoControlReceiptV1
		f.call(t, "GET", childPath+"/controls/"+id+f.query(), nil, &original)
		if original.OperationID != manual.OperationID || original.MessageID != id {
			t.Fatal(original)
		}
	}
	referenceWire(t, "boundary-operation-history", history)
	f.execute(t, child)
	var view harness.ReferenceVideoViewV1
	f.call(t, "GET", childPath+f.query(), nil, &view)
	if view.Run.State != harness.Succeeded || view.Selection == nil || view.AppliedReview == nil {
		t.Fatalf("boundary did not persist %+v", view)
	}
	final := f.review(t)
	if final.Document.Revision != 4 || final.Document.Segments[2].ID != before.Segments[2].ID || final.Document.Segments[2].Observation == nil || final.Document.Segments[2].Draft == nil || final.Document.Segments[0].ID == before.Segments[0].ID || final.Document.Segments[0].Observation != nil {
		t.Fatal("boundary identity/confirmation rule", final)
	}
	for i, seg := range view.Selection.Segments {
		rr := request(f.s, "GET", fmt.Sprintf("%s/frames/%d%s", childPath, i, f.query()), nil, f.cookie, f.csrf)
		if rr.Code != 200 || data.Hash(rr.Body.String()) != seg.Evidence.PNGSHA256 {
			t.Fatal("actual manual PNG")
		}
	}
	// Same original admission after a newer review returns the original receipt.
	var replay harness.ReferenceVideoAdmissionV1
	f.call(t, "POST", f.base+"/analyses", manual, &replay)
	if replay.RequestHash != child.RequestHash {
		t.Fatal("replay revalidated historical intent")
	}
	req.OperationID = domain.ID()
	f.call(t, "POST", f.path()+"/review", req, &receipt)
	if receipt.State != "rejected" || receipt.Code != "reference_video_conflict" {
		t.Fatal("stale author draft overwritten")
	}
	referenceWire(t, "boundary-request", manual)
	referenceWire(t, "boundary-admission", child)
	referenceWire(t, "boundary-completed", view)
	referenceWire(t, "review-final", final)
	referenceWire(t, "review-rejected", receipt)
	var attempts, commands int
	f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_attempts`).Scan(&attempts)
	f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM commands WHERE type NOT IN('asset.import','project.create')`).Scan(&commands)
	if attempts != 0 {
		t.Fatal("manual local operation called provider")
	}
}
func TestReferenceVideoReviewHTTPConcurrentAndAuthority(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	ad := f.admit(t)
	f.execute(t, ad)
	v := f.review(t)
	r := referenceReviewWrite(v.Document, 0)
	var wg sync.WaitGroup
	results := make(chan data.ReferenceVideoReviewReceiptV1, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		req := r
		req.OperationID = domain.ID()
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, e := f.store.SaveReferenceVideoReview(context.Background(), f.p, f.project.ID, f.in.OperationID, req)
			results <- out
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
	accepted, rejected := 0, 0
	var good data.ReferenceVideoReviewReceiptV1
	for out := range results {
		if out.State == "accepted" {
			accepted++
			good = out
		} else if out.State == "rejected" {
			rejected++
		}
	}
	if accepted != 1 || rejected != 1 {
		t.Fatal("CAS", accepted, rejected)
	}
	ctx := context.Background()
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	var got data.ReferenceVideoReviewReceiptV1
	f.call(t, "GET", f.path()+"/review-operations/"+good.OperationID+f.query(), nil, &got)
	if got.RequestHash != good.RequestHash {
		t.Fatal("current viewer cannot recover accepted original")
	}
	rr := request(f.s, "POST", f.path()+"/review", r, f.cookie, f.csrf)
	if rr.Code != 403 {
		t.Fatal("viewer wrote", rr.Code)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	rr = request(f.s, "GET", f.path()+"/review-operations/"+good.OperationID+f.query(), nil, f.cookie, f.csrf)
	if rr.Code != 401 && rr.Code != 403 {
		t.Fatal("revoked identity disclosed author data", rr.Code)
	}
}
func TestReferenceVideoReviewBoundaryStaleDoesNotPublish(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	ad := f.admit(t)
	f.execute(t, ad)
	v := f.review(t)
	manual := f.in
	manual.OperationID = domain.ID()
	manual.Boundary = &harness.ReferenceVideoBoundaryInputV1{AnalysisID: f.in.OperationID, ExpectedReviewRevision: 1, ExpectedReviewDigest: v.Document.Digest, Selection: domain.ReferenceVideoBoundariesV1{SchemaVersion: 1, AnalysisDigest: v.Document.AnalysisDigest, Boundaries: []int64{v.Document.Range.StartPTS, v.Document.Range.EndPTS}, Confirmed: true, Reason: "合并候选"}}
	var child harness.ReferenceVideoAdmissionV1
	f.call(t, "POST", f.base+"/analyses", manual, &child)
	var receipt data.ReferenceVideoReviewReceiptV1
	f.call(t, "POST", f.path()+"/review", referenceReviewWrite(v.Document, 0), &receipt)
	f.execute(t, child)
	var view harness.ReferenceVideoViewV1
	f.call(t, "GET", f.base+"/analyses/"+manual.OperationID+f.query(), nil, &view)
	if view.Run.State != harness.Failed || !strings.Contains(view.Run.Reason, "REFERENCE_VIDEO_REVIEW_CHANGED") || view.Selection != nil {
		t.Fatalf("stale boundary published %+v", view)
	}
	if f.review(t).Document.Digest != receipt.Document.Digest {
		t.Fatal("newer author review overwritten")
	}
	referenceWire(t, "stale-boundary", view)
}
