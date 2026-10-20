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
	for _, path := range []string{"/knowledge/memes", "/knowledge/memes/{id}", "/knowledge/memes/import", "/knowledge/memes/refresh", "/knowledge/memes/automation"} {
		if paths[path] == nil {
			t.Fatal("missing knowledge route", path)
		}
	}
	for _, name := range []string{"KnowledgeMemeInput", "PatchKnowledgeMeme", "SetMemeAutomation", "MemeRefreshRequest"} {
		if domain.DecodeRow(schemas[name])["additionalProperties"] != false {
			t.Fatal("open input schema", name)
		}
	}
}
