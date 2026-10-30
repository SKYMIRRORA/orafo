package httpapi

import (
	"context"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"testing"
	"time"
)

func TestAccountAuthoringHTTPStrictDeclarationAndBrowserAuthority(t *testing.T) {
	for _, raw := range []string{`{"expectedRevision":0,"plugins":[{"script":"alert(1)"}]}`, `{} {}`, `{"revision":1}`} {
		r := httptest.NewRequest("PUT", "/", strings.NewReader(raw))
		w := httptest.NewRecorder()
		var in data.SaveAuthoringDocument
		if decodeAccountAuthoring(w, r, &in, 4096) == nil {
			t.Fatal("unknown/executable or trailing fields accepted", raw)
		}
	}
	for _, session := range []data.Session{{}, {Principal: data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), TokenScope: "write"}, Developer: true}, {Principal: data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID()}}} {
		request := httptest.NewRequest("POST", "/", nil).WithContext(context.WithValue(context.Background(), sessionKey, session))
		writer := httptest.NewRecorder()
		if _, ok := accountAuthoringPrincipal(writer, request, true); ok {
			t.Fatal("non-browser/developer issue authority accepted")
		}
	}
}

func TestAccountAuthoringPGHTTPPrivateCASAndCreditOriginalReceipts(t *testing.T) {
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "authoring-browser", "password": "authoring-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	actor := domain.String(domain.DecodeRow(session["user"]), "id")
	initial := asRow(t, request(api, "GET", "/api/v1/auth/authoring", nil, cookie, ""), 200)
	if initial["revision"].(float64) != 0 {
		t.Fatal(initial)
	}
	body := domain.Row{"expectedRevision": 0, "preferences": domain.Row{"theme": "light", "watermark": domain.Row{"enabled": true, "text": "本人水印", "position": "bottom-left", "opacity": 0.4}}, "skills": []domain.Row{{"id": domain.ID(), "name": "本人方法", "instruction": "原文\r\n保持"}}, "plugins": []domain.Row{{"id": domain.ID(), "name": "本机分块", "version": "1", "toolId": "utility-text-chunk", "instructions": "明确材料后分块"}}}
	asRow(t, request(api, "PUT", "/api/v1/auth/authoring", body, cookie, ""), 403)
	delete(body, "expectedRevision")
	asRow(t, request(api, "PUT", "/api/v1/auth/authoring", body, cookie, csrf), 400)
	body["expectedRevision"] = nil
	asRow(t, request(api, "PUT", "/api/v1/auth/authoring", body, cookie, csrf), 400)
	body["expectedRevision"] = 0
	saved := asRow(t, request(api, "PUT", "/api/v1/auth/authoring", body, cookie, csrf), 200)
	if saved["revision"].(float64) != 1 {
		t.Fatal(saved)
	}
	asRow(t, request(api, "PUT", "/api/v1/auth/authoring", body, cookie, csrf), 409)
	recovered := asRow(t, request(api, "GET", "/api/v1/auth/authoring", nil, cookie, ""), 200)
	if recovered["revision"].(float64) != 1 {
		t.Fatal(recovered)
	}
	issue := domain.Row{"requestId": domain.ID(), "credits": 432, "expiresAt": time.Now().UTC().Add(time.Hour), "maxUses": 1}
	asRow(t, request(api, "POST", "/api/v1/billing/redemption-codes", issue, cookie, csrf), 403)
	api.developerUserIDs = map[string]bool{actor: true}
	asRow(t, request(api, "POST", "/api/v1/billing/redemption-codes", issue, cookie, ""), 403)
	first := asRow(t, request(api, "POST", "/api/v1/billing/redemption-codes", issue, cookie, csrf), 200)
	code := domain.String(first, "code")
	if code == "" {
		t.Fatal("no raw initial code")
	}
	repeat := asRow(t, request(api, "POST", "/api/v1/billing/redemption-codes", issue, cookie, csrf), 200)
	if domain.String(repeat, "code") != "" {
		t.Fatal("raw code disclosed on replay")
	}
	metadata := asRow(t, request(api, "GET", "/api/v1/billing/redemption-codes/"+domain.String(issue, "requestId"), nil, cookie, ""), 200)
	if domain.String(metadata, "code") != "" {
		t.Fatal("raw code disclosed on GET")
	}
	// Redeeming requires owner, but no developer privilege; issue remains developer-only.
	api.developerUserIDs = map[string]bool{}
	redemption := domain.Row{"requestId": domain.ID(), "code": code}
	asRow(t, request(api, "POST", "/api/v1/billing/redemption-requests", redemption, cookie, ""), 403)
	receipt := asRow(t, request(api, "POST", "/api/v1/billing/redemption-requests", redemption, cookie, csrf), 200)
	if receipt["credits"].(float64) != 432 || domain.String(receipt, "status") != "redeemed" {
		t.Fatal(receipt)
	}
	asRow(t, request(api, "POST", "/api/v1/billing/redemption-requests", redemption, cookie, csrf), 200)
	asRow(t, request(api, "GET", "/api/v1/billing/redemption-requests/"+domain.String(redemption, "requestId"), nil, cookie, ""), 200)
	var count int
	if err := store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM billing_grants WHERE source='redemption'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("HTTP original replay duplicated grant", count, err)
	}
}
