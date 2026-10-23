package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestSupportFeedbackDecodeAndContact(t *testing.T) {
	valid := `{"requestId":"11111111-1111-4111-8111-111111111111","category":"bug","title":"故障","body":"具体情况"}`
	for _, raw := range []string{valid + `{}`, strings.Replace(valid, `"body":"具体情况"`, `"body":null`, 1), strings.Replace(valid, `"body":"具体情况"`, `"body":"具体情况","unexpected":true`, 1), strings.Repeat("x", 33<<10), `[]`} {
		var out data.SupportFeedbackInput
		if err := supportFeedbackDecode(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(raw)), &out); err == nil {
			t.Fatal("invalid body accepted", raw[:min(len(raw), 80)])
		}
	}
	if got := supportContactEmail("person@example.com"); got != "person@example.com" {
		t.Fatal(got)
	}
	for _, value := range []string{"Display <person@example.com>", "x\r\ny@example.com", "not an email", ""} {
		if got := supportContactEmail(value); got != "" {
			t.Fatal("invalid contact", got)
		}
	}
	spec := OpenAPI()
	paths := domain.DecodeRow(spec["paths"])
	for _, path := range []string{"/support/feedback", "/support/feedback/manage", "/support/feedback/requests/{requestId}", "/support/contact"} {
		if paths[path] == nil {
			t.Fatal("missing route", path)
		}
	}
}

func TestSupportFeedbackHTTP(t *testing.T) {
	api, store := testAPI(t)
	ss, err := store.Setup(t.Context(), "support-owner", "support-owner-password")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	input := domain.Row{"requestId": domain.ID(), "category": "billing", "title": "核对积分", "body": "想核对任务的结算记录"}
	asRow(t, request(api, "GET", "/api/v1/support/feedback", nil, nil, ""), 401)
	asRow(t, request(api, "POST", "/api/v1/support/feedback", input, cookie, ""), 403)
	created := asRow(t, request(api, "POST", "/api/v1/support/feedback", input, cookie, ss.CSRFToken), 201)
	replay := asRow(t, request(api, "POST", "/api/v1/support/feedback", input, cookie, ss.CSRFToken), 200)
	if domain.String(domain.DecodeRow(created["item"]), "id") != domain.String(domain.DecodeRow(replay["item"]), "id") {
		t.Fatal("replay created a different receipt")
	}
	asRow(t, request(api, "GET", "/api/v1/support/feedback/requests/"+domain.String(input, "requestId"), nil, cookie, ""), 200)
	asRow(t, request(api, "GET", "/api/v1/support/feedback/manage", nil, cookie, ""), 200)
	input["body"] = "changed"
	asRow(t, request(api, "POST", "/api/v1/support/feedback", input, cookie, ss.CSRFToken), 409)
}
