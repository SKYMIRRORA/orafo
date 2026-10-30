package httpapi

import (
	"context"
	"net/http/httptest"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestAccountSecurityStrictBodyDoesNotAcceptDuplicateOrForeignFields(t *testing.T) {
	for _, raw := range []string{`{"requestId":"a","requestId":"b"}`, `{"requestId":null}`, `{"actorId":"other"}`, `{} {}`, `{"currentPassword":"x","script":"x"}`} {
		request := httptest.NewRequest("POST", "/", strings.NewReader(raw))
		var out struct {
			RequestID       string `json:"requestId"`
			CurrentPassword string `json:"currentPassword"`
		}
		if decodeAccountSecurity(httptest.NewRecorder(), request, &out) == nil {
			t.Fatal("ambiguous/foreign secret command accepted")
		}
	}
}
func TestAccountSecurityPGHTTPPasswordCSRFOriginalReceiptAndOtherSessions(t *testing.T) {
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "security-browser", "password": "security-test-password"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(ss, "csrfToken")
	// Own account security must remain available to an ordinary editor. The
	// authenticated middleware sees the fresh database role on every request.
	if _, err := store.Pool.Exec(context.Background(), `UPDATE memberships SET role='editor'`); err != nil {
		t.Fatal(err)
	}
	extra := request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "security-browser", "password": "security-test-password"}, nil, "")
	asRow(t, extra, 200)
	extraCookie := extra.Result().Cookies()[0]
	sessions := asRow(t, request(api, "GET", "/api/v1/auth/security/sessions", nil, cookie, ""), 200)
	if len(sessions["sessions"].([]any)) != 2 {
		t.Fatal(sessions)
	}
	in := domain.Row{"requestId": domain.ID(), "currentPassword": "security-test-password", "newPassword": "new-security-password"}
	asRow(t, request(api, "POST", "/api/v1/auth/security/password", in, cookie, ""), 403)
	receipt := asRow(t, request(api, "POST", "/api/v1/auth/security/password", in, cookie, csrf), 200)
	if domain.String(receipt, "kind") != "password" || receipt["revokedSessions"].(float64) != 1 {
		t.Fatal(receipt)
	}
	asRow(t, request(api, "GET", "/api/v1/auth/security/sessions", nil, extraCookie, ""), 401)
	original := asRow(t, request(api, "GET", "/api/v1/auth/security/commands/"+domain.String(in, "requestId"), nil, cookie, ""), 200)
	if domain.String(original, "requestId") != domain.String(in, "requestId") {
		t.Fatal(original)
	}
	asRow(t, request(api, "POST", "/api/v1/auth/security/password", in, cookie, csrf), 200)
	asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "security-browser", "password": "security-test-password"}, nil, ""), 401)
	asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "security-browser", "password": "new-security-password"}, nil, ""), 200)
	revoke := domain.Row{"requestId": domain.ID()}
	asRow(t, request(api, "POST", "/api/v1/auth/security/revoke-sessions", revoke, cookie, ""), 403)
	revoked := asRow(t, request(api, "POST", "/api/v1/auth/security/revoke-sessions", revoke, cookie, csrf), 200)
	if revoked["revokedSessions"].(float64) != 1 {
		t.Fatal(revoked)
	}
	asRow(t, request(api, "POST", "/api/v1/auth/security/revoke-sessions", revoke, cookie, csrf), 200)
	current := asRow(t, request(api, "GET", "/api/v1/auth/security/sessions", nil, cookie, ""), 200)
	if len(current["sessions"].([]any)) != 1 {
		t.Fatal(current)
	}
}
