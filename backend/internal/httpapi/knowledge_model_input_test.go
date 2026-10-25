package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestKnowledgeModelInputHTTPOriginalReceiptAndClosedInput(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "knowledge-permission-owner", "knowledge-permission-test-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/knowledge/memes/"
	now := time.Now().UTC()
	id := domain.ID()
	in := data.KnowledgeMemeInput{ID: id, Title: "许可夹具", Summary: "源正文不进入命令回执", ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339Nano), Mechanism: "角色因信息差误判", Uses: []string{"先让观众见证证据"}, Pitfalls: []string{"不把榜单当因果"}, Sources: []data.MemeSource{{Title: "作者原创测试", URL: "https://example.invalid/no-fetch"}}}
	in.Tags = []string{}
	in.Characters = []string{}
	asRow(t, request(api, "POST", base+"import", in, cookie, ss.CSRFToken), 201)
	asRow(t, request(api, "PATCH", base+id, domain.Row{"expectedRevision": 1, "status": "verified"}, cookie, ss.CSRFToken), 200)
	path := base + id + "/model-input/commands"
	command := domain.ID()
	body := domain.Row{"commandId": command, "action": "grant", "expectedRevision": 2, "expectedPermissionRevision": 0, "basis": "作者明确许可，不能出现在命令回执", "validUntil": now.Add(30 * time.Minute).Format(time.RFC3339Nano)}
	asRow(t, request(api, "POST", path, body, nil, ""), 401)
	asRow(t, request(api, "POST", path, body, cookie, ""), 403)
	rr := request(api, "POST", path, body, cookie, ss.CSRFToken)
	receipt := asRow(t, rr, 200)
	if receipt["sourceRevision"] != float64(3) || receipt["permissionRevision"] != float64(1) || receipt["status"] != "allowed" || strings.Contains(rr.Body.String(), "作者明确许可") || !strings.Contains(rr.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(rr.Body.String(), rr.Header())
	}
	got := request(api, "GET", path+"/"+command, nil, cookie, "")
	asRow(t, got, 200)
	if got.Body.String() != rr.Body.String() || !strings.Contains(got.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("original GET differs or cacheable", got.Body.String())
	}
	asRow(t, request(api, "GET", path+"/"+domain.ID(), nil, cookie, ""), 404)
	body["basis"] = "same ID changed intent"
	asRow(t, request(api, "POST", path, body, cookie, ss.CSRFToken), 409)
	body["commandId"] = domain.ID()
	body["unknownField"] = true
	asRow(t, request(api, "POST", path, body, cookie, ss.CSRFToken), 400)
}
