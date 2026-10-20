package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"testing"
)

func TestProductVisualMethodHTTPReadHistoryControlAndSourceInvalidation(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/product-visual-methods"
	var preview harness.ProductVisualInvocationPreviewV1
	r := request(f.s, "POST", base+"/source-preview", f.request.Input.Source, f.cookie, f.csrf)
	asRow(t, r, 200)
	r = request(f.s, "POST", base+"/preview", f.request, f.cookie, f.csrf)
	asRow(t, r, 200)
	if e := json.Unmarshal(r.Body.Bytes(), &preview); e != nil {
		t.Fatal(e)
	}
	in := harness.CreateProductVisualInvocationV1{Request: f.request, ExpectedPreviewDigest: preview.Digest}
	r = request(f.s, "POST", base+"/invocations", in, f.cookie, f.csrf)
	asRow(t, r, 200)
	first := append([]byte(nil), r.Body.Bytes()...)
	var admitted harness.ProductVisualInvocationReceiptV1
	if e := json.Unmarshal(first, &admitted); e != nil || admitted.State != "accepted" {
		t.Fatal(e, r.Body.String())
	}
	path := base + "/invocations/" + f.request.InvocationID
	query := "?branchId=" + f.scope.BranchID
	r = request(f.s, "GET", path+"/admission"+query, nil, f.cookie, "")
	asRow(t, r, 200)
	if !bytes.Equal(first, r.Body.Bytes()) {
		t.Fatal("original admission GET differs")
	}
	view := func() harness.ProductVisualMethodViewV1 {
		t.Helper()
		r := request(f.s, "GET", path+query, nil, f.cookie, "")
		asRow(t, r, 200)
		var v harness.ProductVisualMethodViewV1
		if e := json.Unmarshal(r.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	v := view()
	if !v.CanAct || v.Current.State != "current" || v.Record.InvocationID != in.Request.InvocationID {
		t.Fatal("initial view", v)
	}
	control := harness.ProductVisualControlV1{Action: f.background(t, admitted).Action, Kind: "pause", Reason: "人工暂停 <>& 中文\n保留原件"}
	r = request(f.s, "POST", path+"/controls", control, f.cookie, f.csrf)
	asRow(t, r, 200)
	accepted := append([]byte(nil), r.Body.Bytes()...)
	receiptPath := path + "/controls/" + control.Action.MessageID + query
	r = request(f.s, "GET", receiptPath, nil, f.cookie, "")
	asRow(t, r, 200)
	if !bytes.Equal(accepted, r.Body.Bytes()) {
		t.Fatal("pause GET lost canonical")
	}
	v = view()
	if v.CanAct || v.Control != "pause" || len(v.Operations) != 1 {
		t.Fatal("pause projection", v)
	}
	changed := control
	changed.Reason = "mutated same message"
	if r = request(f.s, "POST", path+"/controls", changed, f.cookie, f.csrf); r.Code < 400 {
		t.Fatal("mutated canonical accepted")
	}
	history := request(f.s, "GET", base+"/invocations"+query+"&limit=1", nil, f.cookie, "")
	asRow(t, history, 200)
	var list harness.ProductVisualHistoryV1
	if e := json.Unmarshal(history.Body.Bytes(), &list); e != nil || len(list.Items) != 1 || list.Items[0].InvocationID != f.request.InvocationID || list.NextCursor != "" {
		t.Fatal("exact own history", e, history.Body.String())
	}
	var rev int64
	if e := f.store.Pool.QueryRow(ctx, `SELECT revision FROM entity_detail_documents WHERE id=$1`, f.identity.DocumentID).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	f.command(t, "entityDetails.withdraw", domain.Row{"id": f.identity.DocumentID, "versionId": f.identity.VersionID, "reason": "明确撤回"}, map[string]int64{f.identity.DocumentID: rev})
	v = view()
	if v.Current.State != "stale" || v.CanAct {
		t.Fatal("source withdrawal hidden", v)
	}
	r = request(f.s, "GET", receiptPath, nil, f.cookie, "")
	asRow(t, r, 200)
	if !bytes.Equal(accepted, r.Body.Bytes()) {
		t.Fatal("withdrawal mutated original accepted")
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	r = request(f.s, "GET", receiptPath, nil, f.cookie, "")
	asRow(t, r, 200)
	if !bytes.Equal(accepted, r.Body.Bytes()) {
		t.Fatal("role downgrade lost receipt")
	}
	if r = request(f.s, "POST", path+"/controls", control, f.cookie, f.csrf); r.Code != 403 {
		t.Fatal("viewer control", r.Code)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	r = request(f.s, "GET", path+query, nil, f.cookie, "")
	if r.Code < 400 || bytes.Contains(r.Body.Bytes(), []byte(f.identity.ContentHash)) {
		t.Fatal("revoked source leaked", r.Code, r.Body.String())
	}
	if f.calls.Load() != 0 {
		t.Fatal("GET/control made provider call")
	}
	productRenderWire(t, "http-method-source-stale-view", v)
	productRenderWire(t, "http-method-history", list)
}

func TestProductVisualMethodHTTPHistoryPaginationAndUnavailableReceipt(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/product-visual-methods"
	want := map[string]bool{}
	for i := 0; i < 3; i++ {
		f.request.InvocationID = domain.ID()
		f.admitMethod(t)
		want[f.request.InvocationID] = true
	}
	cursor := ""
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		r := request(f.s, "GET", base+"/invocations?branchId="+f.scope.BranchID+"&limit=1&cursor="+cursor, nil, f.cookie, "")
		asRow(t, r, 200)
		var v harness.ProductVisualHistoryV1
		if e := json.Unmarshal(r.Body.Bytes(), &v); e != nil || len(v.Items) != 1 || !want[v.Items[0].InvocationID] || seen[v.Items[0].InvocationID] {
			t.Fatal("scoped pagination", e, r.Body.String())
		}
		seen[v.Items[0].InvocationID] = true
		cursor = v.NextCursor
		if (i < 2 && cursor == "") || (i == 2 && cursor != "") {
			t.Fatal("cursor did not end exactly", i, cursor)
		}
	}
	bad := request(f.s, "GET", base+"/invocations?branchId="+f.scope.BranchID+"&cursor="+domain.ID(), nil, f.cookie, "")
	if bad.Code != 404 {
		t.Fatal("foreign cursor", bad.Code)
	}
	get := base + "/invocations/" + f.request.InvocationID + "/packages/" + domain.ID() + "?branchId=" + f.scope.BranchID
	r := request(f.s, "GET", get, nil, f.cookie, "")
	asRow(t, r, 200)
	if !bytes.Contains(r.Body.Bytes(), []byte(`"state":"not_found"`)) {
		t.Fatal(r.Body.String())
	}
	if _, e := f.store.Pool.Exec(ctx, `ALTER TABLE product_visual_method_package_operations RENAME TO test_unavailable_package_operations`); e != nil {
		t.Fatal(e)
	}
	r = request(f.s, "GET", get, nil, f.cookie, "")
	if _, e := f.store.Pool.Exec(ctx, `ALTER TABLE test_unavailable_package_operations RENAME TO product_visual_method_package_operations`); e != nil {
		t.Fatal(e)
	}
	if r.Code != 503 || bytes.Contains(r.Body.Bytes(), []byte(`"state":"not_found"`)) {
		t.Fatal("SQL failure falsely resolved", r.Code, r.Body.String())
	}
	if f.calls.Load() != 0 {
		t.Fatal("read path dispatched")
	}
}
