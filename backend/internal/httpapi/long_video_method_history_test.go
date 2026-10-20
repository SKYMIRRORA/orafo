package httpapi

import (
	"context"
	"encoding/json"
	"net/url"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"testing"
)

// GET-only rehydration crosses the actual authorized HTTP routes after the
// complete original package test. No local journal is needed to find records.
func longVideoHTTPHistory(t *testing.T, f assetSearchHTTPFixture, in harness.LongVideoMethodInvocationRequestV1, decode func(string, string, any, any)) {
	t.Helper()
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/long-video-methods/invocations"
	q := "?branchId=" + in.BranchID
	var first harness.LongVideoHistoryPageV1
	decode("GET", base+q, nil, &first)
	if len(first.Items) != 1 || first.Items[0].InvocationID != in.InvocationID || !first.Items[0].HasPackage || first.Items[0].CanContinue || first.Items[0].HasUnresolved || first.Items[0].ParentState != harness.Succeeded {
		t.Fatal("actual complete history differs", first)
	}
	var before harness.LongVideoHistoryRecordsV1
	decode("GET", base+"/"+in.InvocationID+"/records"+q, nil, &before)
	if len(before.Records) != 17 || before.RecordsDigest == "" {
		t.Fatal("original operation index incomplete", before)
	}
	var count int64
	if e := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands)+(SELECT count(*) FROM media_exports)+(SELECT count(*) FROM production_outbox)+(SELECT count(*) FROM runtime_attempts)`).Scan(&count); e != nil {
		t.Fatal(e)
	}
	gateway, renderer := f.api.DomainMethods.Gateway, f.api.LongVideoMethods.Renderer
	f.api.DomainMethods.Gateway = nil
	f.api.LongVideoMethods.Renderer = nil
	for _, item := range before.Records {
		tail := map[string]string{"admission": "admission", "action": "receipts/" + item.ID, "adopt": "receipts/" + item.ID, "cover": "covers/" + item.ID, "cover-review": "cover-reviews/" + item.ID, "package": "packages/" + item.ID}[item.Kind]
		if tail == "" {
			t.Fatal("unrestorable operation kind", item.Kind)
		}
		var got domain.Row
		decode("GET", base+"/"+in.InvocationID+"/"+tail+q, nil, &got)
		if item.Kind == "cover-review" {
			body, ok := got["receipt"].(map[string]any)
			if !ok {
				t.Fatal("cover lookup has no original receipt", got)
			}
			got = domain.Row(body)
		}
		if domain.String(got, "requestHash") != item.RequestHash || domain.String(got, "state") != item.State {
			t.Fatal("full original receipt differs from current server index", item)
		}
	}
	var after harness.LongVideoHistoryRecordsV1
	decode("GET", base+"/"+in.InvocationID+"/records"+q, nil, &after)
	f.api.DomainMethods.Gateway = gateway
	f.api.LongVideoMethods.Renderer = renderer
	if !reflect.DeepEqual(before, after) {
		t.Fatal("GET-only history moved source authority")
	}
	var check int64
	if e := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands)+(SELECT count(*) FROM media_exports)+(SELECT count(*) FROM production_outbox)+(SELECT count(*) FROM runtime_attempts)`).Scan(&check); e != nil || check != count {
		t.Fatal("history dispatched work", e, count, check)
	}
	// A second legitimate admission proves stable keyset pagination and that an
	// active parent differs from its successful/failed suggestion child.
	next := in
	next.InvocationID = domain.ID()
	var preview harness.LongVideoMethodPreviewV1
	decode("POST", "/api/v1/projects/"+f.project.ID+"/long-video-methods/preview", next, &preview)
	var admitted harness.LongVideoMethodAdmissionV1
	decode("POST", base, harness.CreateLongVideoMethodInvocationV1{Request: next, ExpectedPreviewDigest: preview.Digest}, &admitted)
	var page harness.LongVideoHistoryPageV1
	decode("GET", base+q+"&limit=1", nil, &page)
	if len(page.Items) != 1 || page.Items[0].InvocationID != next.InvocationID || !page.Items[0].CanContinue || page.NextCursor == "" {
		t.Fatal("new original production history absent", page)
	}
	var older harness.LongVideoHistoryPageV1
	decode("GET", base+q+"&limit=1&cursor="+url.QueryEscape(page.NextCursor), nil, &older)
	if len(older.Items) != 1 || older.Items[0].InvocationID != in.InvocationID || older.NextCursor != "" {
		t.Fatal("history cursor duplicated or lost original", older)
	}
	for _, query := range []string{q + "&limit=51", q + "&cursor=invalid", q + "&unknown=1", "?branchId=" + domain.ID() + "&cursor=" + url.QueryEscape(page.NextCursor)} {
		w := request(f.api, "GET", base+query, nil, f.cookie, "")
		if w.Code == 200 || w.Code >= 500 {
			t.Fatal("invalid history query not rejected explicitly", query, w.Code, w.Body.String())
		}
	}
	invitation := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invitation["token"], "name": "只读访谈历史用户", "password": "synthetic-longVideo-history-1234"}, nil, "")
	asRow(t, joined, 201)
	cookie := joined.Result().Cookies()[0]
	w := request(f.api, "GET", base+q, nil, cookie, "")
	asRow(t, w, 200)
	longVideoMethodHTTPWire(t, "GET", base+q, nil, w.Body.Bytes())
	var readOnly harness.LongVideoHistoryPageV1
	if e := json.Unmarshal(w.Body.Bytes(), &readOnly); e != nil {
		t.Fatal(e)
	}
	for _, item := range readOnly.Items {
		if item.IsOriginalActor || item.CanContinue {
			t.Fatal("viewer inherited original author", item)
		}
	}
	var summary harness.LongVideoHistorySummaryV1
	w = request(f.api, "GET", base+"/"+in.InvocationID+"/summary"+q, nil, cookie, "")
	asRow(t, w, 200)
	if e := json.Unmarshal(w.Body.Bytes(), &summary); e != nil || summary.Item.IsOriginalActor || summary.Item.CanContinue || summary.Item.InvocationID != in.InvocationID {
		t.Fatal("read-only summary authority", summary, e)
	}
	longVideoMethodHTTPWire(t, "GET", base+"/"+in.InvocationID+"/summary"+q, nil, w.Body.Bytes())
	if w := request(f.api, "GET", base+"/"+in.InvocationID+"/records"+q, nil, cookie, ""); w.Code != 404 {
		t.Fatal("another author obtained canonical operation index", w.Code, w.Body.String())
	}
	if w := request(f.api, "GET", base+q+"&cursor="+url.QueryEscape(page.NextCursor), nil, cookie, ""); w.Code == 200 {
		t.Fatal("cross-actor cursor was reused")
	}
	// A changed original preview creates a real explicit rejection, which also
	// remains discoverable without a local journal or a successful invocation.
	rejectedInput := in
	rejectedInput.InvocationID = domain.ID()
	var rejected harness.LongVideoMethodAdmissionV1
	decode("POST", base, harness.CreateLongVideoMethodInvocationV1{Request: rejectedInput, ExpectedPreviewDigest: strings.Repeat("a", 64)}, &rejected)
	if rejected.State != "rejected" {
		t.Fatal("stale preview not durably rejected", rejected)
	}
	var rejectedPage harness.LongVideoHistoryPageV1
	decode("GET", base+q+"&limit=1", nil, &rejectedPage)
	if len(rejectedPage.Items) != 1 || rejectedPage.Items[0].InvocationID != rejectedInput.InvocationID || rejectedPage.Items[0].Stage != "rejected" || rejectedPage.Items[0].CanContinue {
		t.Fatal("rejected original absent", rejectedPage)
	}
	var rejectedRecords harness.LongVideoHistoryRecordsV1
	decode("GET", base+"/"+rejectedInput.InvocationID+"/records"+q, nil, &rejectedRecords)
	if len(rejectedRecords.Records) != 1 || rejectedRecords.Records[0].State != "rejected" || rejectedRecords.Records[0].RequestHash != rejected.RequestHash {
		t.Fatal("rejected index differs", rejectedRecords)
	}
	var original harness.LongVideoMethodAdmissionV1
	decode("GET", base+"/"+rejectedInput.InvocationID+"/admission"+q, nil, &original)
	if !reflect.DeepEqual(original, rejected) {
		t.Fatal("history changed rejected identity")
	}
	var all harness.LongVideoHistoryPageV1
	decode("GET", base+q, nil, &all)
	if len(all.Items) != 3 {
		t.Fatal("complete, active, rejected originals not all listed", all)
	}

	// The original project archive command preserves history while removing any
	// suggestion that its original author can resume writing to that project.
	snapshot, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, in.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	archive := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: in.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "project.archive", Scope: domain.Scope{}, ExpectedRevisions: map[string]int64{f.project.ID: snapshot.Project.Revision}, Payload: mustLongVideoHTTPJSON(domain.Row{"archived": true})}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", archive, f.cookie, f.csrf), 200)
	var archived harness.LongVideoHistoryPageV1
	decode("GET", base+q, nil, &archived)
	for _, item := range archived.Items {
		if item.CanContinue {
			t.Fatal("archived project exposes continue", item)
		}
		if item.InvocationID == next.InvocationID && item.Availability != "read-only" {
			t.Fatal("active original not made readonly", item)
		}
	}
	var archivedSummary harness.LongVideoHistorySummaryV1
	decode("GET", base+"/"+next.InvocationID+"/summary"+q, nil, &archivedSummary)
	var archivedRecords harness.LongVideoHistoryRecordsV1
	decode("GET", base+"/"+next.InvocationID+"/records"+q, nil, &archivedRecords)
	if archivedSummary.Item.CanContinue || archivedSummary.Item.Availability != "read-only" || archivedRecords.Item.CanContinue || archivedRecords.Item.Availability != "read-only" {
		t.Fatal("archived summary/index differs", archivedSummary, archivedRecords)
	}
	if len(archivedRecords.Records) != 1 || archivedRecords.Records[0].State != "accepted" {
		t.Fatal("archive lost original admission")
	}

}
