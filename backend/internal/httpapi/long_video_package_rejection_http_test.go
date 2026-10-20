package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

type longVideoPackageHTTPHook func(*testing.T, assetSearchHTTPFixture, *longVideoHTTPTemporal, harness.LongVideoMethodInvocationRequestV1, []data.LongVideoPackageSelectionV1, []domain.LongVideoOutputV1, []harness.LongVideoCoverReceiptV1)

func TestLongVideoHTTPPackageRejectionAfterActualGainEdit(t *testing.T) {
	longVideoHTTPFullChain(t, true, longVideoHTTPRejectChangedPackage)
}
func longVideoHTTPRejectChangedPackage(t *testing.T, f assetSearchHTTPFixture, live *longVideoHTTPTemporal, in harness.LongVideoMethodInvocationRequestV1, selections []data.LongVideoPackageSelectionV1, outputs []domain.LongVideoOutputV1, covers []harness.LongVideoCoverReceiptV1) {
	t.Helper()
	ctx := context.Background()
	run := "/api/v1/projects/" + f.project.ID + "/long-video-methods/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	decode := func(method, path string, input, out any) {
		t.Helper()
		w := request(f.api, method, path, input, f.cookie, f.csrf)
		asRow(t, w, 200)
		if out != nil {
			reflect.ValueOf(out).Elem().Set(reflect.Zero(reflect.ValueOf(out).Elem().Type()))
			if e := json.Unmarshal(w.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		longVideoMethodHTTPWire(t, method, path, input, json.RawMessage(w.Body.Bytes()))
	}
	var state data.LongVideoMethodRecordV1
	decode("GET", run+q, nil, &state)
	input := data.LongVideoPackageRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, OperationID: domain.ID(), ExpectedRevision: state.Revision, Name: "实际变更后保留拒绝记录", Variants: selections}
	var plan data.LongVideoPackagePlanV1
	decode("POST", run+"/package-preview", input, &plan)
	var coverReviewPlan harness.LongVideoCoverReviewPlanV1
	coverReviewInput := harness.LongVideoCoverReviewPreviewRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, CoverOperationID: covers[0].OperationID, OperationID: domain.ID()}
	decode("POST", run+"/cover-review-preview", coverReviewInput, &coverReviewPlan)
	snapshot, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, outputs[0].BranchID)
	if e != nil || len(snapshot.Clips) == 0 {
		t.Fatal(e)
	}
	clip := snapshot.Clips[0]
	payload := domain.Row{}
	for _, key := range []string{"id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate", "visual"} {
		if v, ok := clip[key]; ok {
			payload[key] = v
		}
	}
	payload["volume"] = 0.5
	edit := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: outputs[0].BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "clip.upsert", Scope: domain.Scope{EntityIDs: []string{domain.String(clip, "entityId")}, UsageIDs: []string{domain.String(clip, "id")}}, ExpectedRevisions: map[string]int64{domain.String(clip, "id"): int64(domain.Number(clip, "revision"))}, Payload: mustLongVideoHTTPJSON(payload)}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, edit), f.cookie, f.csrf), 200)
	var design domain.Row
	for _, row := range snapshot.Entities {
		if domain.String(row, "id") == coverReviewPlan.DesignID {
			design = row
		}
	}
	if design == nil {
		t.Fatal("original Canvas design absent")
	}
	props := domain.DecodeRow(design["properties"])
	changedText := false
	for _, raw := range props["elements"].([]any) {
		layer := raw.(map[string]any)
		if layer["type"] == "text" {
			layer["text"] = "原画板真实改稿，旧核对失效"
			changedText = true
		}
	}
	if !changedText {
		t.Fatal("original Canvas has no editable text")
	}
	designEdit := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: outputs[0].BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "entity.update", Scope: domain.Scope{EntityIDs: []string{coverReviewPlan.DesignID}}, ExpectedRevisions: map[string]int64{coverReviewPlan.DesignID: int64(domain.Number(design, "revision"))}, Payload: mustLongVideoHTTPJSON(domain.Row{"id": coverReviewPlan.DesignID, "properties": props})}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, designEdit), f.cookie, f.csrf), 200)
	coverBody := harness.LongVideoCoverReviewRequestV1{Plan: coverReviewPlan, ViewedActualImage: true, AcknowledgedCheckIDs: []string{"actual-source-frame", "current-crop", "complete-readable-title"}}
	var coverReject harness.LongVideoCoverReviewReceiptV1
	decode("POST", run+"/cover-reviews", coverBody, &coverReject)
	if coverReject.State != "rejected" || coverReject.Code != "LONG_VIDEO_COVER_CHANGED" {
		t.Fatal("old actual Canvas review was not durably rejected", coverReject)
	}
	var coverLookup harness.LongVideoCoverReviewLookupV1
	decode("GET", run+"/cover-reviews/"+coverReviewInput.OperationID+q, nil, &coverLookup)
	if coverLookup.State != "found" || coverLookup.Receipt == nil || !reflect.DeepEqual(*coverLookup.Receipt, coverReject) {
		t.Fatal("HTTP original cover rejection recovery differs")
	}
	before, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, outputs[0].BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if base := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); base != "" {
		dir := filepath.Join(base, t.Name())
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "cover-layout-actual-snapshot.json"), mustLongVideoHTTPJSON(before), 0600); e != nil {
			t.Fatal(e)
		}
		for _, item := range []struct{ id, sha, name string }{{covers[0].Candidate.AssetID, covers[0].Candidate.SHA256, "cover-layout-actual.png"}, {covers[0].Candidate.FrameAssetID, covers[0].Candidate.Frame.SHA256, "cover-layout-source-frame.png"}} {
			actual := request(f.api, "GET", "/api/v1/assets/"+item.id+"/file", nil, f.cookie, "")
			if actual.Code != 200 || data.Hash(actual.Body.String()) != item.sha {
				t.Fatal("actual image retrieval differs", actual.Code)
			}
			if e = os.WriteFile(filepath.Join(dir, item.name), actual.Body.Bytes(), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e = f.store.Pool.Exec(ctx, `CREATE FUNCTION synthetic_long_video_package_reject_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic package rejection insert failure'; END $$; CREATE TRIGGER synthetic_long_video_package_reject_fail BEFORE INSERT ON long_video_method_package_rejections FOR EACH ROW EXECUTE FUNCTION synthetic_long_video_package_reject_fail()`); e != nil {
		t.Fatal(e)
	}
	body := LongVideoPackagePublishHTTPV1{Plan: plan}
	failed := request(f.api, "POST", run+"/packages", body, f.cookie, f.csrf)
	if failed.Code != 500 {
		t.Fatal("missing rejection insert rollback", failed.Code, failed.Body.String())
	}
	var missing data.LongVideoPackageReceiptV1
	decode("GET", run+"/packages/"+input.OperationID+q, nil, &missing)
	if missing.State != "not_found" {
		t.Fatal("failed persistence fabricated rejection")
	}
	if _, e = f.store.Pool.Exec(ctx, `DROP TRIGGER synthetic_long_video_package_reject_fail ON long_video_method_package_rejections; DROP FUNCTION synthetic_long_video_package_reject_fail()`); e != nil {
		t.Fatal(e)
	}
	var responses [2]*httptest.ResponseRecorder
	var wg sync.WaitGroup
	for i := range responses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			responses[i] = request(f.api, "POST", run+"/packages", body, f.cookie, f.csrf)
		}(i)
	}
	wg.Wait()
	var receipts [2]data.LongVideoPackageReceiptV1
	for i, w := range responses {
		asRow(t, w, 200)
		if e = json.Unmarshal(w.Body.Bytes(), &receipts[i]); e != nil {
			t.Fatal(e)
		}
		longVideoMethodHTTPWire(t, "POST", run+"/packages", body, json.RawMessage(w.Body.Bytes()))
	}
	receipt := receipts[0]
	if receipt.State != "rejected" || receipt.Code != "long_video_package_changed" || !reflect.DeepEqual(receipt, receipts[1]) || receipt.AssetID != "" || receipt.TakeID != "" || receipt.Result != nil || receipt.Revision != 0 {
		t.Fatal("same original operation did not recover one rejection", receipt)
	}
	var restored data.LongVideoPackageReceiptV1
	decode("GET", run+"/packages/"+input.OperationID+q, nil, &restored)
	if !reflect.DeepEqual(receipt, restored) {
		t.Fatal("GET rejection changed request")
	}
	decode("POST", run+"/packages", body, &restored)
	if !reflect.DeepEqual(receipt, restored) {
		t.Fatal("repeat attempted a new save")
	}
	changed := plan
	changed.Request.ExpectedRevision++
	changed.Digest = data.LongVideoPackagePlanDigest(changed)
	conflict := request(f.api, "POST", run+"/packages", LongVideoPackagePublishHTTPV1{Plan: changed}, f.cookie, f.csrf)
	if conflict.Code != 409 {
		t.Fatal("changed full body reused rejected identity", conflict.Code, conflict.Body.String())
	}
	var role string
	if e = f.store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID).Scan(&role); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	decode("GET", run+"/packages/"+input.OperationID+q, nil, &restored)
	if !reflect.DeepEqual(receipt, restored) {
		t.Fatal("viewer cannot recover original rejection")
	}
	denied := request(f.api, "POST", run+"/packages", body, f.cookie, f.csrf)
	if denied.Code != 403 {
		t.Fatal("viewer resumed original write", denied.Code)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role=$3,revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID, role); e != nil {
		t.Fatal(e)
	}
	after, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, outputs[0].BranchID)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("rejection changed editable project", e)
	}
	var current data.LongVideoMethodRecordV1
	decode("GET", run+q, nil, &current)
	if current.Revision != state.Revision || current.Package != nil {
		t.Fatal("rejected plan changed parent method")
	}
	var writes int
	var parentState string
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM long_video_method_packages WHERE invocation_id=$1)+(SELECT count(*) FROM assets WHERE id=$2)+(SELECT count(*) FROM takes WHERE id=$3)+(SELECT count(*) FROM commands WHERE id=$4),r.state FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.id=$1`, in.InvocationID, domain.LongVideoMethodID(in.InvocationID, "package-asset"), domain.LongVideoMethodID(in.InvocationID, "package-take"), plan.Command.CommandID).Scan(&writes, &parentState); e != nil || writes != 0 || parentState == "succeeded" {
		t.Fatal("rejection falsely published or completed", e, writes, parentState)
	}
	var history harness.LongVideoHistoryRecordsV1
	decode("GET", run+"/records"+q, nil, &history)
	foundRejected := false
	for _, record := range history.Records {
		if record.Kind == "package" && record.ID == input.OperationID {
			foundRejected = record.State == "rejected" && record.RequestHash == receipt.RequestHash
		}
	}
	if !foundRejected || history.Item.HasPackage || history.Item.Stage != "adopted" {
		t.Fatal("rejected package absent or mislabeled complete in history", history)
	}
	if live == nil || live.packageCompleted {
		t.Fatal("rejected request became workflow completion")
	}
}
