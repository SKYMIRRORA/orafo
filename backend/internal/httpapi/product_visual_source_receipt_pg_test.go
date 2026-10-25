package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

type productSourceReceiptHTTPFixture struct {
	api          *Server
	store        *data.Store
	actor        data.Principal
	project      domain.Project
	cookie       *http.Cookie
	csrf         string
	product      string
	create       domain.Command
	document     string
	body         domain.DetailBody
	commandsPath string
}

func newProductSourceReceiptHTTPFixture(t *testing.T) *productSourceReceiptHTTPFixture {
	t.Helper()
	_, store, actor, project, api, cookie, csrf := productHTTPProductionFixture(t)
	f := &productSourceReceiptHTTPFixture{api: api, store: store, actor: actor, project: project, cookie: cookie, csrf: csrf, product: domain.ID(), document: domain.ID(), commandsPath: "/api/v1/projects/" + project.ID + "/commands"}
	f.body = domain.DetailBody{SchemaVersion: 1, Name: "HTTP原商品资料 <>&", SourceNature: "recorded", SourceNote: "作者逐项核对；未知仍是未知", Fields: map[string]domain.DetailValue{}}
	for _, field := range domain.DetailFields("product", "identity") {
		f.body.Fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	f.body.Fields["capacity"] = domain.DetailValue{Knowledge: "known", Value: "350 mL"}
	f.create = f.command("entity.create", domain.Row{"id": f.product, "type": "product", "title": "HTTP资料回执商品", "content": "原商品说明，不调用模型"}, nil)
	f.execute(t, f.create)
	return f
}

func (f *productSourceReceiptHTTPFixture) command(kind string, payload domain.Row, revisions map[string]int64) domain.Command {
	if revisions == nil {
		revisions = map[string]int64{}
	}
	return domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: kind, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{f.product}}, ExpectedRevisions: revisions, Payload: productHTTPJSON(payload)}
}

func (f *productSourceReceiptHTTPFixture) execute(t *testing.T, command domain.Command) domain.Result {
	t.Helper()
	prepared := httpLeaseCommand(t, f.api, f.cookie, f.csrf, command)
	w := request(f.api, http.MethodPost, f.commandsPath, prepared, f.cookie, f.csrf)
	asRow(t, w, http.StatusOK)
	var result domain.Result
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func (f *productSourceReceiptHTTPFixture) save(t *testing.T) (domain.Command, domain.Result) {
	t.Helper()
	command := f.command("entityDetails.save", domain.Row{"id": f.document, "entityId": f.product, "kind": "identity", "body": f.body}, nil)
	return command, f.execute(t, command)
}

func (f *productSourceReceiptHTTPFixture) detailPath(id string) string {
	return "/api/v1/projects/" + f.project.ID + "/products/" + f.product + "/detail-commands/" + id + "?branchId=" + f.project.BranchID
}

func (f *productSourceReceiptHTTPFixture) createPath(id string) string {
	return "/api/v1/projects/" + f.project.ID + "/products/" + f.product + "/create-commands/" + id + "?branchId=" + f.project.BranchID
}

func (f *productSourceReceiptHTTPFixture) receipt(t *testing.T, id string) (domain.CommandReceiptV1, []byte) {
	t.Helper()
	w := request(f.api, http.MethodGet, f.detailPath(id), nil, f.cookie, "")
	asRow(t, w, http.StatusOK)
	if w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("private original receipt may be cached")
	}
	var out domain.CommandReceiptV1
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out, append([]byte(nil), w.Body.Bytes()...)
}

func assertProductSourceReceiptOriginal(t *testing.T, got domain.CommandReceiptV1, command domain.Command, result domain.Result) {
	t.Helper()
	if got.State != "accepted" || got.Request == nil || got.Result == nil || got.Request.CommandID != command.CommandID || got.Result.EventID != result.EventID || !reflect.DeepEqual(*got.Result, result) || data.Hash(got.CanonicalRequest) != got.RequestHash {
		t.Fatal("original command, result and event were not recovered")
	}
	var original, canonical any
	if json.Unmarshal(productHTTPJSON(command), &original) != nil || json.Unmarshal([]byte(got.CanonicalRequest), &canonical) != nil || !reflect.DeepEqual(original, canonical) {
		t.Fatal("canonical recovery substituted another semantic command")
	}
}

func (f *productSourceReceiptHTTPFixture) mutationCounts(t *testing.T) [8]int64 {
	t.Helper()
	var counts [8]int64
	err := f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM entity_detail_versions),(SELECT count(*) FROM entity_detail_decisions),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM assets),(SELECT count(*) FROM takes)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6], &counts[7])
	if err != nil {
		t.Fatal(err)
	}
	return counts
}

func TestProductVisualSourceReceiptPGOriginalHTTPAndNarrowEntries(t *testing.T) {
	f := newProductSourceReceiptHTTPFixture(t)
	save, saved := f.save(t)
	receipt, originalSave := f.receipt(t, save.CommandID)
	assertProductSourceReceiptOriginal(t, receipt, save, saved)
	var version string
	var revision int64
	if err := f.store.Pool.QueryRow(context.Background(), `SELECT draft_version_id::text,revision FROM entity_detail_documents WHERE id=$1`, f.document).Scan(&version, &revision); err != nil {
		t.Fatal(err)
	}
	confirm := f.command("entityDetails.confirm", domain.Row{"id": f.document, "versionId": version, "reason": "  根据原资料明确确认  "}, map[string]int64{f.document: revision})
	confirmed := f.execute(t, confirm)
	got, originalConfirm := f.receipt(t, confirm.CommandID)
	assertProductSourceReceiptOriginal(t, got, confirm, confirmed)
	before := f.mutationCounts(t)
	for _, id := range []string{save.CommandID, confirm.CommandID} {
		asRow(t, request(f.api, http.MethodGet, f.createPath(id), nil, f.cookie, ""), http.StatusConflict)
	}
	asRow(t, request(f.api, http.MethodGet, f.detailPath(f.create.CommandID), nil, f.cookie, ""), http.StatusConflict)
	if before != f.mutationCounts(t) {
		t.Fatal("narrow recovery executed a command or generated output")
	}
	if err := f.store.Pool.QueryRow(context.Background(), `SELECT revision FROM entity_detail_documents WHERE id=$1`, f.document).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	f.body.Fields["capacity"] = domain.DetailValue{Knowledge: "known", Value: "400 mL"}
	edit := f.command("entityDetails.save", domain.Row{"id": f.document, "entityId": f.product, "kind": "identity", "body": f.body}, map[string]int64{f.document: revision})
	f.execute(t, edit)
	before = f.mutationCounts(t)
	_, afterSave := f.receipt(t, save.CommandID)
	_, afterConfirm := f.receipt(t, confirm.CommandID)
	if !bytes.Equal(originalSave, afterSave) || !bytes.Equal(originalConfirm, afterConfirm) || before != f.mutationCounts(t) {
		t.Fatal("later authoring replaced the immutable original receipt or GET wrote data")
	}
}

func TestProductVisualSourceReceiptPGActorTokenAndRevocation(t *testing.T) {
	f := newProductSourceReceiptHTTPFixture(t)
	save, _ := f.save(t)
	_, original := f.receipt(t, save.CommandID)
	ctx := context.Background()
	if err := f.store.GrantTier(ctx, f.actor.WorkspaceID, "yuhua"); err != nil {
		t.Fatal(err)
	}
	token, err := f.store.IssueToken(ctx, f.actor, "synthetic product source reader", "read")
	if err != nil {
		t.Fatal(err)
	}
	callToken := func(method, path string, body any) *httptest.ResponseRecorder {
		var raw []byte
		if body != nil {
			raw = productHTTPJSON(body)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+domain.String(token, "token"))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, req)
		return w
	}
	before := f.mutationCounts(t)
	read := callToken(http.MethodGet, f.detailPath(save.CommandID), nil)
	asRow(t, read, http.StatusOK)
	if !bytes.Equal(original, read.Body.Bytes()) {
		t.Fatal("same actor read token did not retain the exact receipt")
	}
	asRow(t, callToken(http.MethodPost, f.commandsPath, save), http.StatusForbidden)
	if before != f.mutationCounts(t) {
		t.Fatal("read token recovery or refused POST changed authoring state")
	}
	invite := asRow(t, request(f.api, http.MethodPost, "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 24}, f.cookie, f.csrf), http.StatusCreated)
	joined := request(f.api, http.MethodPost, "/api/v1/invitations/accept", domain.Row{"token": domain.String(invite, "token"), "name": "another source reader", "password": "synthetic-product-reader-only"}, nil, "")
	asRow(t, joined, http.StatusCreated)
	other := joined.Result().Cookies()[0]
	asRow(t, request(f.api, http.MethodGet, "/api/v1/projects/"+f.project.ID, nil, other, ""), http.StatusOK)
	asRow(t, request(f.api, http.MethodGet, f.detailPath(save.CommandID), nil, other, ""), http.StatusConflict)
	if _, err = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); err != nil {
		t.Fatal(err)
	}
	for _, w := range []*httptest.ResponseRecorder{request(f.api, http.MethodGet, f.detailPath(save.CommandID), nil, f.cookie, ""), callToken(http.MethodGet, f.detailPath(save.CommandID), nil)} {
		if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
			t.Fatal("revoked identity retained receipt access", w.Code)
		}
		if bytes.Contains(w.Body.Bytes(), []byte(save.CommandID)) || bytes.Contains(w.Body.Bytes(), []byte(f.body.SourceNote)) {
			t.Fatal("revoked response exposed original receipt content")
		}
	}
}

func TestProductVisualSourceReceiptPGUnknownAndStrictReadQueries(t *testing.T) {
	f := newProductSourceReceiptHTTPFixture(t)
	save, _ := f.save(t)
	before := f.mutationCounts(t)
	missing, _ := f.receipt(t, domain.ID())
	if missing.State != "not_found" || missing.Request != nil || missing.Result != nil {
		t.Fatal("unknown original ID inferred success or execution")
	}
	base := "/api/v1/projects/" + f.project.ID + "/products/" + f.product + "/detail-commands/" + save.CommandID
	for _, test := range []struct {
		name, suffix string
		body         any
	}{
		{"unknown-query", "?branchId=" + f.project.BranchID + "&unexpected=true", nil},
		{"duplicate-branch", "?branchId=" + f.project.BranchID + "&branchId=" + f.project.BranchID, nil},
		{"missing-branch", "", nil},
		{"invalid-branch", "?branchId=not-a-branch", nil},
		{"nonempty-get-body", "?branchId=" + f.project.BranchID, domain.Row{"unexpected": true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			asRow(t, request(f.api, http.MethodGet, base+test.suffix, test.body, f.cookie, ""), http.StatusBadRequest)
		})
	}
	if before != f.mutationCounts(t) {
		t.Fatal("unknown or invalid read changed commands, source, runs, attempts or assets")
	}
}
