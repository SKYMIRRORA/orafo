package httpapi

import (
	"context"
	"encoding/json"
	"net/url"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"testing"
)

// GET-only rehydration crosses the actual authorized HTTP routes after the
// complete original package test. No local journal is needed to find records.
func interviewHTTPHistory(t *testing.T, f assetSearchHTTPFixture, in harness.InterviewMethodInvocationRequestV1, decode func(string, string, any, any)) {
	t.Helper()
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/interview-methods/invocations"
	q := "?branchId=" + in.BranchID
	var first harness.InterviewHistoryPageV1
	decode("GET", base+q, nil, &first)
	if len(first.Items) != 1 || first.Items[0].InvocationID != in.InvocationID || !first.Items[0].HasPackage || first.Items[0].CanContinue || first.Items[0].HasUnresolved || first.Items[0].ParentState != harness.Succeeded {
		t.Fatal("actual complete history differs", first)
	}
	var before harness.InterviewHistoryRecordsV1
	decode("GET", base+"/"+in.InvocationID+"/records"+q, nil, &before)
	if len(before.Records) < 11 || before.RecordsDigest == "" {
		t.Fatal("original operation index incomplete", before)
	}
	var count int64
	if e := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands)+(SELECT count(*) FROM media_exports)+(SELECT count(*) FROM production_outbox)+(SELECT count(*) FROM runtime_attempts)`).Scan(&count); e != nil {
		t.Fatal(e)
	}
	gateway, local := f.api.DomainMethods.Gateway, f.api.InterviewLocal
	f.api.DomainMethods.Gateway = nil
	f.api.InterviewLocal = nil
	for _, item := range before.Records {
		tail := map[string]string{"admission": "admission", "action": "receipts/" + item.ID, "adopt": "receipts/" + item.ID, "audio": "audio/" + item.ID, "audio-review": "audio-reviews/" + item.ID, "cover": "covers/" + item.ID, "cover-review": "cover-reviews/" + item.ID, "package": "packages/" + item.ID}[item.Kind]
		if tail == "" {
			t.Fatal("unrestorable operation kind", item.Kind)
		}
		var got domain.Row
		decode("GET", base+"/"+in.InvocationID+"/"+tail+q, nil, &got)
		if domain.String(got, "requestHash") != item.RequestHash || domain.String(got, "state") != item.State {
			t.Fatal("full original receipt differs from current server index", item)
		}
	}
	var after harness.InterviewHistoryRecordsV1
	decode("GET", base+"/"+in.InvocationID+"/records"+q, nil, &after)
	f.api.DomainMethods.Gateway = gateway
	f.api.InterviewLocal = local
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
	var preview harness.InterviewMethodPreviewV1
	decode("POST", "/api/v1/projects/"+f.project.ID+"/interview-methods/preview", next, &preview)
	var admitted harness.InterviewMethodAdmissionV1
	decode("POST", base, harness.CreateInterviewMethodInvocationV1{Request: next, ExpectedPreviewDigest: preview.Digest}, &admitted)
	var page harness.InterviewHistoryPageV1
	decode("GET", base+q+"&limit=1", nil, &page)
	if len(page.Items) != 1 || page.Items[0].InvocationID != next.InvocationID || !page.Items[0].CanContinue || page.NextCursor == "" {
		t.Fatal("new original production history absent", page)
	}
	var older harness.InterviewHistoryPageV1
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
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invitation["token"], "name": "只读访谈历史用户", "password": "synthetic-interview-history-1234"}, nil, "")
	asRow(t, joined, 201)
	cookie := joined.Result().Cookies()[0]
	w := request(f.api, "GET", base+q, nil, cookie, "")
	asRow(t, w, 200)
	var readOnly harness.InterviewHistoryPageV1
	if e := json.Unmarshal(w.Body.Bytes(), &readOnly); e != nil {
		t.Fatal(e)
	}
	for _, item := range readOnly.Items {
		if item.IsOriginalActor || item.CanContinue {
			t.Fatal("viewer inherited original author", item)
		}
	}
	if w := request(f.api, "GET", base+"/"+in.InvocationID+"/records"+q, nil, cookie, ""); w.Code != 404 {
		t.Fatal("another author obtained canonical operation index", w.Code, w.Body.String())
	}
	if w := request(f.api, "GET", base+q+"&cursor="+url.QueryEscape(page.NextCursor), nil, cookie, ""); w.Code == 200 {
		t.Fatal("cross-actor cursor was reused")
	}
}
