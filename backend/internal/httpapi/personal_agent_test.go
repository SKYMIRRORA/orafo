package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestPersonalAgentHTTPAuthenticationValidationAndCAS(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "personal-agent-http-owner", "personal-agent-test-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/personal-agent"
	asRow(t, request(api, "GET", base+"/memories", nil, nil, ""), 401)
	asRow(t, request(api, "PUT", base, data.DefaultPersonalAgent(), cookie, ss.CSRFToken), 403)
	out := request(api, "GET", base+"/profile", nil, cookie, "")
	profile := asRow(t, out, 200)
	if out.Header().Get("Cache-Control") != "no-store" || profile["name"] != "小拍" {
		t.Fatal(profile)
	}
	patch := domain.Row{"messageId": domain.ID(), "expectedRevision": 0, "name": "简洁的小拍", "instructions": "先给建议"}
	asRow(t, request(api, "PATCH", base+"/profile", patch, cookie, ""), 403)
	saved := asRow(t, request(api, "PATCH", base+"/profile", patch, cookie, ss.CSRFToken), 200)
	if domain.Number(saved, "revision") != 1 {
		t.Fatal(saved)
	}
	asRow(t, request(api, "PATCH", base+"/profile", patch, cookie, ss.CSRFToken), 200)
	patch["messageId"] = domain.ID()
	asRow(t, request(api, "PATCH", base+"/profile", patch, cookie, ss.CSRFToken), 409)
	create := domain.Row{"id": domain.ID(), "messageId": domain.ID(), "text": "只记用户明确保存的偏好"}
	m := asRow(t, request(api, "POST", base+"/memories", create, cookie, ss.CSRFToken), 201)
	endpoint := base + "/memories/" + domain.String(m, "id")
	asRow(t, request(api, "PATCH", endpoint, domain.Row{"messageId": domain.ID(), "expectedRevision": 0, "text": "reject"}, cookie, ss.CSRFToken), 400)
	asRow(t, request(api, "DELETE", endpoint, domain.Row{"messageId": domain.ID(), "expectedRevision": 1}, cookie, ss.CSRFToken), 200)
	replay := asRow(t, request(api, "POST", base+"/memories", create, cookie, ss.CSRFToken), 201)
	if replay["text"] != "" || replay["status"] != "deleted" {
		t.Fatal("replay revived forgotten text", replay)
	}
	list := asRow(t, request(api, "GET", base+"/memories", nil, cookie, ""), 200)
	if len(list["memories"].([]any)) != 0 {
		t.Fatal(list)
	}
	for _, tc := range []struct{ name, path, method, raw string }{
		{"unknown field", base + "/memories", "POST", `{"id":"` + domain.ID() + `","messageId":"` + domain.ID() + `","text":"ok","userId":"fake"}`},
		{"invalid utf8", base + "/memories", "POST", "{\"text\":\"\xff\"}"},
		{"surrogate", base + "/memories", "POST", `{"id":"` + domain.ID() + `","messageId":"` + domain.ID() + `","text":"\ud800"}`},
		{"duplicate", base + "/profile", "PATCH", `{"messageId":"` + domain.ID() + `","expectedRevision":1,"name":"a","name":"b","instructions":""}`},
		{"missing revision", base + "/profile", "PATCH", `{"messageId":"` + domain.ID() + `","name":"a","instructions":""}`},
		{"null name", base + "/profile", "PATCH", `{"messageId":"` + domain.ID() + `","expectedRevision":1,"name":null,"instructions":""}`},
		{"multiple objects", base + "/memories", "POST", `{} {}`},
		{"oversize", base + "/profile", "PATCH", strings.Repeat(" ", 17000) + `{}`},
		{"invalid active", base + "/memories?active=yes", "GET", ``},
		{"empty project", base + "/memories?projectId=", "GET", ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.raw))
			r.AddCookie(cookie)
			r.Header.Set("X-CSRF-Token", ss.CSRFToken)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			asRow(t, w, 400)
		})
	}
	// Valid surrogate pairs are accepted without silently replacing any rune.
	id, message := domain.ID(), domain.ID()
	raw := `{"id":"` + id + `","messageId":"` + message + `","text":"\ud83d\ude00"}`
	r := httptest.NewRequest("POST", base+"/memories", strings.NewReader(raw))
	r.AddCookie(cookie)
	r.Header.Set("X-CSRF-Token", ss.CSRFToken)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	emoji := asRow(t, w, 201)
	if emoji["text"] != "😀" {
		t.Fatal(emoji)
	}
	if e := store.GrantTier(context.Background(), ss.Principal.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	readToken, e := store.IssueToken(context.Background(), ss.Principal, "synthetic personal read", "read")
	if e != nil {
		t.Fatal(e)
	}
	body, _ := json.Marshal(create)
	r = httptest.NewRequest("POST", base+"/memories", bytes.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+domain.String(readToken, "token"))
	w = httptest.NewRecorder()
	api.ServeHTTP(w, r)
	asRow(t, w, 403)
}

func TestPersonalAgentOpenAPIDocumentsUserScopeAndLimits(t *testing.T) {
	contract := OpenAPI()
	paths := domain.DecodeRow(contract["paths"])
	legacy := domain.DecodeRow(paths["/personal-agent"])
	if domain.DecodeRow(legacy["put"])["deprecated"] != true {
		t.Fatal("legacy write not deprecated")
	}
	for _, path := range []string{"/personal-agent/profile", "/personal-agent/memories", "/personal-agent/memories/{id}"} {
		if paths[path] == nil {
			t.Fatal("semantic contract missing", path)
		}
	}
	schemas := domain.DecodeRow(domain.DecodeRow(contract["components"])["schemas"])
	for _, name := range []string{"PersonalProfile", "PersonalMemory", "CreatePersonalMemory", "PatchPersonalMemory", "PatchPersonalProfile", "DeletePersonalMemory"} {
		if domain.DecodeRow(schemas[name])["additionalProperties"] != false {
			t.Fatal("strict schema missing", name)
		}
	}
}
