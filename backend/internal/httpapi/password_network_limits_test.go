package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestPasswordNetworkPreservesTransportBeforeRealIPAndRepeatedForwardedHeaders(t *testing.T) {
	api := &Server{contactTrustedProxies: []string{"127.0.0.1/32"}}
	r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	r.RemoteAddr = "127.0.0.1:12345"
	// A client-supplied first field cannot override the proxy's appended field.
	r.Header.Add("X-Forwarded-For", "203.0.113.99")
	r.Header.Add("X-Forwarded-For", "198.51.100.7")
	r.Header.Set("X-Real-IP", "203.0.113.100")
	r.Header.Set("Forwarded", "for=203.0.113.101")
	called := false
	api.preserveContactPeer(middleware.RealIP(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		called = true
		if got := contactPeer(r); got != "198.51.100.7" {
			t.Fatal("forwarding headers replaced verified transport source", got)
		}
	}))).ServeHTTP(httptest.NewRecorder(), r)
	if !called {
		t.Fatal("source capture prevented the handler from running")
	}
}

func passwordNetworkRequest(api *Server, path, peer, forwarded, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/v1"+path, strings.NewReader(body))
	r.RemoteAddr = peer
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-For", forwarded)
	r.Header.Set("Forwarded", "for="+forwarded)
	r.Header.Set("X-Real-IP", forwarded)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	return w
}

func TestPasswordNetworkPGHTTPUntrustedHeadersCannotRotateAndAllEntrypointsShareLimit(t *testing.T) {
	t.Setenv("ORAFO_AUTH_TRUSTED_PROXY_CIDRS", "")
	api, store := testAPI(t)
	ctx := context.Background()
	for i := range 40 {
		body := fmt.Sprintf(`{"name":"nonexistent-network-%d","password":"incorrect-password"}`, i)
		w := passwordNetworkRequest(api, "/auth/login", "198.51.100.10:12345", fmt.Sprintf("203.0.113.%d", i+1), body)
		if w.Code != 401 {
			t.Fatal("source window rejected too early", i, w.Code)
		}
	}
	for _, path := range []string{"/auth/login", "/auth/register", "/auth/setup", "/invitations/accept"} {
		body := `{"name":"never-hashed","password":"incorrect-password"}`
		if path == "/auth/login" {
			body = `{"name":"never-hashed","password":"incorrect-password","workspaceId":"` + domain.ID() + `"}`
		}
		w := passwordNetworkRequest(api, path, "198.51.100.10:54321", "203.0.113.250", body)
		if w.Code != 429 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || len(w.Result().Cookies()) != 0 {
			t.Fatal("password entrypoint bypassed source limit", path, w.Code)
		}
	}
	var nameAttempts, users, sessions, global int
	if err := store.Pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM auth_login_failures WHERE name_key='never-hashed'),
		(SELECT count(*) FROM users),(SELECT count(*) FROM auth_sessions),
		(SELECT hits FROM auth_contact_limits WHERE key='password:global')`).Scan(&nameAttempts, &users, &sessions, &global); err != nil || nameAttempts != 0 || users != 0 || sessions != 0 || global != 40 {
		t.Fatal("source rejection reached password work or changed auth state", nameAttempts, users, sessions, global, err)
	}
	w := passwordNetworkRequest(api, "/auth/login", "198.51.100.11:12345", "198.51.100.10", `{"name":"independent","password":"incorrect-password"}`)
	if w.Code != 401 {
		t.Fatal("untrusted source header redirected independent peer", w.Code)
	}
}

func TestPasswordNetworkPGHTTPTrustedProxyIPv6AndGlobalFallback(t *testing.T) {
	t.Setenv("ORAFO_AUTH_TRUSTED_PROXY_CIDRS", "127.0.0.1/32,10.0.0.0/8")
	api, store := testAPI(t)
	ctx := context.Background()
	call := func(peer, forwarded, name string, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"name":%q,"password":"incorrect-password"}`, name)
		if w := passwordNetworkRequest(api, "/auth/login", peer, forwarded, body); w.Code != want {
			t.Fatal("trusted-source or budget mismatch", w.Code, want)
		}
	}
	call("127.0.0.1:1234", "203.0.113.1, 198.51.100.5, 10.1.1.1", "proxy-first", 401)
	if _, err := store.Pool.Exec(ctx, `UPDATE auth_contact_limits SET hits=40 WHERE key LIKE 'password:peer:%'`); err != nil {
		t.Fatal(err)
	}
	call("127.0.0.1:1234", "203.0.113.2, 198.51.100.5, 10.1.1.1", "proxy-forged-left", 429)
	call("127.0.0.1:1234", "198.51.100.6, 10.1.1.1", "proxy-other", 401)
	call("[2001:db8:1234:5678::1]:1234", "", "ipv6-first", 401)
	if _, err := store.Pool.Exec(ctx, `UPDATE auth_contact_limits SET hits=40 WHERE key LIKE 'password:peer:%'`); err != nil {
		t.Fatal(err)
	}
	call("[2001:db8:1234:5678::ffff]:1234", "", "ipv6-rotate", 429)
	call("[2001:db8:1234:5679::1]:1234", "", "ipv6-other", 401)
	if _, err := store.Pool.Exec(ctx, `UPDATE auth_contact_limits SET hits=400 WHERE key='password:global'`); err != nil {
		t.Fatal(err)
	}
	call("198.51.100.100:1234", "", "global-rotate", 429)
}

func TestPasswordNetworkPGHTTPKeepsUsernameWindowAndSuccessDoesNotResetNetwork(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "network-owner", "password": "network-test-password"}, nil, "")
	asRow(t, setup, 201)
	login := func(password string, want int) {
		t.Helper()
		asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "network-owner", "password": password}, nil, ""), want)
	}
	login("network-test-password", 200)
	for range 8 {
		login("incorrect-password", 401)
	}
	login("network-test-password", 429)
	var hits int
	if err := store.Pool.QueryRow(ctx, `SELECT hits FROM auth_contact_limits WHERE key='password:global'`).Scan(&hits); err != nil || hits != 11 {
		t.Fatal("successful authentication reset the shared network budget", hits, err)
	}
	// A broken limiter must stop before credential checks/session creation.
	before := 0
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_sessions`).Scan(&before); err != nil || before != 2 {
		t.Fatal(before, err)
	}
	closedPool := store.Pool
	// Use a separate closed pool; testAPI's private-schema cleanup stays intact.
	separate, err := data.Open(ctx, closedPool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	separate.Pool.Close()
	api.Store = separate
	w := request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "network-owner", "password": "network-test-password"}, nil, "")
	if w.Code != http.StatusInternalServerError || len(w.Result().Cookies()) != 0 {
		t.Fatal("limiter outage admitted password work", w.Code)
	}
}
