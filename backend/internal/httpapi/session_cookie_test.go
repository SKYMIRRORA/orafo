package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestSessionCookieLastsThirtyDays(t *testing.T) {
	for _, scheme := range []string{"http", "https"} {
		t.Run(scheme, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, scheme+"://studio.example/", nil)
			rec := httptest.NewRecorder()
			(&Server{}).setCookie(rec, req, "session-token")
			cookies := rec.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatal(len(cookies))
			}
			cookie := cookies[0]
			if cookie.Name != "orafo_session" || cookie.Value != "session-token" || cookie.Path != "/" || !cookie.HttpOnly || cookie.Secure != (scheme == "https") || cookie.SameSite != http.SameSiteLaxMode {
				t.Fatalf("%+v", cookie)
			}
			if data.SessionLifetime != 30*24*time.Hour || cookie.MaxAge != 30*24*60*60 {
				t.Fatal(data.SessionLifetime, cookie.MaxAge)
			}
		})
	}
}

func TestSessionCookieSecureTransportPolicy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scheme string
		force  bool
		secure bool
	}{
		{"local HTTP compatibility", "http", false, false},
		{"direct TLS cannot downgrade", "https", false, true},
		{"TLS terminated by proxy", "http", true, true},
		{"forced direct TLS", "https", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &Server{SecureSessionCookies: tc.force}
			req := httptest.NewRequest(http.MethodPost, tc.scheme+"://studio.example/api/v1/auth/login", nil)
			// A caller cannot override the operator's transport policy in either direction.
			for _, forwarded := range []string{"http", "https"} {
				req.Header.Set("X-Forwarded-Proto", forwarded)
				req.Header.Set("Forwarded", "proto="+forwarded)
				login := httptest.NewRecorder()
				api.setCookie(login, req, "session-token")
				logout := httptest.NewRecorder()
				// No session cookie means this exercises the real logout handler without a DB.
				api.logout(logout, req)
				issued, cleared := login.Result().Cookies(), logout.Result().Cookies()
				if len(issued) != 1 || len(cleared) != 1 {
					t.Fatalf("login cookies=%d logout cookies=%d", len(issued), len(cleared))
				}
				a, b := issued[0], cleared[0]
				if a.Secure != tc.secure || b.Secure != tc.secure || b.Value != "" || b.MaxAge != -1 || a.Path != b.Path || a.Name != b.Name || a.Domain != b.Domain || a.HttpOnly != b.HttpOnly || a.SameSite != b.SameSite {
					t.Fatalf("cookie policy differs: issued=%+v cleared=%+v", a, b)
				}
			}
		})
	}
}

func TestHTTPOptionalRegistrationAndSessionRenewal(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	owner, err := store.Setup(ctx, "existing-owner", "existing-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	// A partial invite never falls back to creating an independent account.
	asRow(t, request(api, http.MethodPost, "/api/v1/invitations/accept", domain.Row{"token": "123456", "name": "partial-invite", "password": "register-password-1234"}, nil, ""), http.StatusNotFound)
	var count int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE name='partial-invite'`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	created := request(api, http.MethodPost, "/api/v1/auth/register", domain.Row{"name": "independent-creator", "password": "register-password-1234"}, nil, "")
	registered := asRow(t, created, http.StatusCreated)
	workspace, ok := registered["workspace"].(map[string]any)
	if !ok || workspace["id"] == owner.Workspace["id"] || registered["role"] != "owner" {
		t.Fatal("invitation-free registration did not get its own workspace")
	}
	cookies := created.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge != 30*24*60*60 {
		t.Fatal("registration cookie lifetime is incorrect")
	}
	cookie := cookies[0]
	if _, err = store.Pool.Exec(ctx, `UPDATE auth_sessions SET expires_at=now() + interval '2 days' WHERE token_hash=$1`, data.Hash(cookie.Value)); err != nil {
		t.Fatal(err)
	}
	// Reconstruct the server without any in-memory authentication state.
	rebuilt := New(&data.Store{Pool: store.Pool}, api.Assets)
	renewed := request(rebuilt, http.MethodGet, "/api/v1/auth/session", nil, cookie, "")
	asRow(t, renewed, http.StatusOK)
	if refreshed := renewed.Result().Cookies(); len(refreshed) != 1 || refreshed[0].MaxAge != 30*24*60*60 || refreshed[0].Value != cookie.Value {
		t.Fatal("the same valid cookie was not renewed")
	}
	var expires time.Time
	if err = store.Pool.QueryRow(ctx, `SELECT expires_at FROM auth_sessions WHERE token_hash=$1`, data.Hash(cookie.Value)).Scan(&expires); err != nil || expires.Before(time.Now().Add(29*24*time.Hour)) {
		t.Fatal(expires, err)
	}
	asRow(t, request(rebuilt, http.MethodPost, "/api/v1/auth/logout", nil, cookie, domain.String(registered, "csrfToken")), http.StatusOK)
	asRow(t, request(rebuilt, http.MethodGet, "/api/v1/auth/session", nil, cookie, ""), http.StatusUnauthorized)
}
