package httpapi

import (
	"net/http"
	"orafo/internal/domain"
	"testing"
)

func TestCouncilOpenAPI(t *testing.T) {
	spec := OpenAPI()
	paths := domain.DecodeRow(spec["paths"])
	schemas := domain.DecodeRow(domain.DecodeRow(spec["components"])["schemas"])
	for _, path := range []string{"/council", "/council/config", "/council/signals", "/council/reports", "/council/reports/{id}", "/council/reports/{id}/actions/{actionId}", "/council/reports/{id}/repair"} {
		if paths[path] == nil {
			t.Fatal(path)
		}
	}
	for _, name := range []string{"CouncilConfigInput", "CouncilSignalInput", "CouncilReportInput", "CouncilActionInput", "CouncilRepairInput"} {
		if domain.DecodeRow(schemas[name])["additionalProperties"] != false {
			t.Fatal(name)
		}
	}
	post := domain.DecodeRow(domain.DecodeRow(paths["/council/reports/{id}/repair"])["post"])
	if post["requestBody"] == nil || domain.DecodeRow(post["responses"])["200"] == nil {
		t.Fatal("repair must publish its actual request and original report response")
	}
	props := domain.DecodeRow(domain.DecodeRow(schemas["CouncilReport"])["properties"])
	for _, field := range []string{"validationErrors", "repairAuthorization", "repairEligibility", "repairReviews"} {
		if props[field] == nil {
			t.Fatal("repair report contract missing", field)
		}
	}
	overviewProps := domain.DecodeRow(domain.DecodeRow(schemas["CouncilOverview"])["properties"])
	if overviewProps["permissions"] == nil {
		t.Fatal("CouncilOverview must publish permissions")
	}
	if domain.DecodeRow(schemas["CouncilPermissions"])["additionalProperties"] != false {
		t.Fatal("CouncilPermissions must reject unknown fields")
	}
}
func TestCouncilHTTPAuthCSRFAndConfiguration(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "council-http-owner", "council-http-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	asRow(t, request(api, "GET", "/api/v1/council", nil, nil, ""), 401)
	asRow(t, request(api, "GET", "/api/v1/council", nil, cookie, ""), 403)
	api.developerUserIDs = map[string]bool{ss.Principal.UserID: true}
	overview := asRow(t, request(api, "GET", "/api/v1/council", nil, cookie, ""), 200)
	if domain.DecodeRow(overview["config"])["enabled"] != false {
		t.Fatal(overview)
	}
	perms := domain.DecodeRow(overview["permissions"])
	if perms["role"] != "owner" || perms["canObserve"] != true || perms["canRun"] != true || perms["canAct"] != true || perms["canConfigure"] != true {
		t.Fatal("developer owner session must expose full council permissions", perms)
	}
	body := domain.Row{"id": domain.ID(), "mode": "rules"}
	asRow(t, request(api, "POST", "/api/v1/council/reports", body, cookie, ""), 403)
	created := asRow(t, request(api, "POST", "/api/v1/council/reports", body, cookie, ss.CSRFToken), 200)
	if created["id"] != body["id"] || created["engine"] != "rules" || created["state"] != "succeeded" {
		t.Fatal(created)
	}
	asRow(t, request(api, "GET", "/api/v1/council/reports/"+domain.String(body, "id"), nil, cookie, ""), 200)
	asRow(t, request(api, "POST", "/api/v1/council/reports", domain.Row{"id": domain.ID(), "mode": "ai"}, cookie, ss.CSRFToken), 503)
	config := domain.Row{"enabled": true, "aiEnabled": false, "dailyHour": 9, "timezone": "Asia/Singapore", "maxModelCalls": 16, "maxOutputTokens": 1500, "expectedRevision": 1}
	asRow(t, request(api, "PATCH", "/api/v1/council/config", config, cookie, ss.CSRFToken), 503)
}
