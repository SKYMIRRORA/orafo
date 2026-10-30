package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestKnowledgeHTTPAuthImportVerifySearchAndCAS(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "knowledge-http-owner", "knowledge-http-test-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/knowledge/memes"
	asRow(t, request(api, "GET", base, nil, nil, ""), 401)
	empty := asRow(t, request(api, "GET", base, nil, cookie, ""), 200)
	if len(empty["items"].([]any)) != 0 || domain.DecodeRow(empty["automation"])["enabled"] != false {
		t.Fatal(empty)
	}
	var sourceReads atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sourceReads.Add(1); w.WriteHeader(500) }))
	defer source.Close()
	now := time.Now().UTC()
	in := data.KnowledgeMemeInput{ID: domain.ID(), Title: "测试原件：角色误会", Summary: "仅自动化验收", ObservedAt: now.Format(time.RFC3339Nano), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339Nano), Tags: []string{}, Characters: []string{}, Mechanism: "观众与角色的信息差", Uses: []string{"先给证据再给误解"}, Pitfalls: []string{"不可用巧合代替角色动机"}, Sources: []data.MemeSource{{Title: "验收原件，未请求求网络", URL: source.URL}}}
	asRow(t, request(api, "POST", base+"/import", in, cookie, ""), 403)
	created := asRow(t, request(api, "POST", base+"/import", in, cookie, ss.CSRFToken), 201)
	if created["status"] != "candidate" {
		t.Fatal(created)
	}
	verified := asRow(t, request(api, "PATCH", base+"/"+in.ID, domain.Row{"expectedRevision": 1, "status": "verified"}, cookie, ss.CSRFToken), 200)
	if verified["status"] != "verified" || verified["verifiedAt"] == "" {
		t.Fatal(verified)
	}
	asRow(t, request(api, "PATCH", base+"/"+in.ID, domain.Row{"expectedRevision": 1, "status": "archived"}, cookie, ss.CSRFToken), 409)
	replayed := asRow(t, request(api, "POST", base+"/import", in, cookie, ss.CSRFToken), 201)
	if replayed["status"] != "verified" {
		t.Fatal("import replay overwrote review", replayed)
	}
	got := asRow(t, request(api, "GET", base+"/"+in.ID, nil, cookie, ""), 200)
	if got["id"] != in.ID {
		t.Fatal(got)
	}
	found := asRow(t, request(api, "GET", base+"?q="+"%E8%A7%92%E8%89%B2"+"&status=verified", nil, cookie, ""), 200)
	if len(found["items"].([]any)) != 1 {
		t.Fatal(found)
	}
	asRow(t, request(api, "POST", base+"/automation", domain.Row{"enabled": true}, cookie, ss.CSRFToken), 200)
	asRow(t, request(api, "POST", base+"/automation", domain.Row{"enabled": false}, cookie, ss.CSRFToken), 200)
	if sourceReads.Load() != 0 {
		t.Fatal("manual import fetched user URL", sourceReads.Load())
	}
}

func TestKnowledgeOpenAPIHasAllRoutesAndClosedInputs(t *testing.T) {
	spec := OpenAPI()
	paths := domain.DecodeRow(spec["paths"])
	schemas := domain.DecodeRow(domain.DecodeRow(spec["components"])["schemas"])
	for _, path := range []string{"/knowledge/memes", "/knowledge/memes/{id}", "/knowledge/memes/import", "/knowledge/memes/refresh", "/knowledge/memes/automation", "/knowledge/upload"} {
		if paths[path] == nil {
			t.Fatal("missing knowledge route", path)
		}
	}
	deleteOp, _ := domain.DecodeRow(paths["/knowledge/memes/{id}"])["delete"].(map[string]any)
	if deleteOp == nil {
		t.Fatal("missing DELETE /knowledge/memes/{id}")
	}
	if deleteOp["summary"] == nil || deleteOp["responses"] == nil {
		t.Fatal("DELETE op incomplete")
	}
	resp404, _ := domain.DecodeRow(deleteOp["responses"])["404"].(map[string]any)
	if resp404 == nil {
		t.Fatal("DELETE must document HTTP 404 not_implemented")
	}
	uploadOp, _ := domain.DecodeRow(paths["/knowledge/upload"])["post"].(map[string]any)
	if uploadOp == nil {
		t.Fatal("missing POST /knowledge/upload")
	}
	uresp404, _ := domain.DecodeRow(uploadOp["responses"])["404"].(map[string]any)
	if uresp404 == nil {
		t.Fatal("upload must document HTTP 404 not_implemented")
	}
	for _, name := range []string{"KnowledgeMemeInput", "PatchKnowledgeMeme", "SetMemeAutomation", "MemeRefreshRequest"} {
		if domain.DecodeRow(schemas[name])["additionalProperties"] != false {
			t.Fatal("open input schema", name)
		}
	}
}

func TestKnowledgeUploadAndHardDeleteNotImplementedHTTP(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "knowledge-upload-owner", "knowledge-upload-test-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}

	// Unauthenticated still hits auth before handler; with session+CSRF we get honest not_implemented 404.
	w := request(api, "POST", "/api/v1/knowledge/upload", map[string]any{"filename": "x.pdf"}, cookie, ss.CSRFToken)
	if w.Code != http.StatusNotFound {
		t.Fatalf("upload HTTP=%d body=%s", w.Code, w.Body.String())
	}
	row := asRow(t, w, 404)
	if row["code"] != "not_implemented" {
		t.Fatalf("upload code=%v", row["code"])
	}

	id := domain.ID()
	w = request(api, "DELETE", "/api/v1/knowledge/memes/"+id, nil, cookie, ss.CSRFToken)
	if w.Code != http.StatusNotFound {
		t.Fatalf("delete HTTP=%d body=%s", w.Code, w.Body.String())
	}
	row = asRow(t, w, 404)
	if row["code"] != "not_implemented" {
		t.Fatalf("delete code=%v", row["code"])
	}
}


func TestKnowledgeHTTPArchivedExcludedFromDefaultAndVerifiedList(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "knowledge-archive-list-owner", "knowledge-archive-list-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/knowledge/memes"
	now := time.Now().UTC()
	in := data.KnowledgeMemeInput{
		ID: domain.ID(), Title: "归档列表一致性夹具", Summary: "仅验收归档后不进入 live list",
		ObservedAt: now.Format(time.RFC3339Nano), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339Nano),
		Tags: []string{}, Characters: []string{}, Mechanism: "观众与角色的信息差",
		Uses: []string{"先给证据再给误解"}, Pitfalls: []string{"不可用巧合代替角色动机"},
		Sources: []data.MemeSource{{Title: "验收原件", URL: "https://example.com/archive-list"}},
	}
	created := asRow(t, request(api, "POST", base+"/import", in, cookie, ss.CSRFToken), 201)
	verified := asRow(t, request(api, "PATCH", base+"/"+in.ID, domain.Row{"expectedRevision": 1, "status": "verified"}, cookie, ss.CSRFToken), 200)
	if verified["status"] != "verified" {
		t.Fatal(verified)
	}
	rev := int(verified["revision"].(float64))
	archived := asRow(t, request(api, "PATCH", base+"/"+in.ID, domain.Row{"expectedRevision": rev, "status": "archived"}, cookie, ss.CSRFToken), 200)
	if archived["status"] != "archived" {
		t.Fatal(archived)
	}
	_ = created

	containsID := func(items []any, id string) bool {
		for _, raw := range items {
			row := domain.DecodeRow(raw)
			if row["id"] == id {
				return true
			}
			if row["status"] == "archived" && id == "" {
				return true
			}
		}
		return false
	}
	defaultList := asRow(t, request(api, "GET", base, nil, cookie, ""), 200)
	if containsID(defaultList["items"].([]any), in.ID) {
		t.Fatal("default list leaked archived meme")
	}
	for _, raw := range defaultList["items"].([]any) {
		if domain.DecodeRow(raw)["status"] == "archived" {
			t.Fatal("default list leaked archived status")
		}
	}
	verifiedList := asRow(t, request(api, "GET", base+"?status=verified", nil, cookie, ""), 200)
	if containsID(verifiedList["items"].([]any), in.ID) {
		t.Fatal("status=verified list leaked archived meme")
	}
	archivedList := asRow(t, request(api, "GET", base+"?status=archived", nil, cookie, ""), 200)
	if !containsID(archivedList["items"].([]any), in.ID) {
		t.Fatal("explicit status=archived must return soft-archived row")
	}
}
