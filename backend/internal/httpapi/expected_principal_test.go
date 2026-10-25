package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestExpectedPrincipalStrictOptionalHeaders(t *testing.T) {
	p := data.Principal{WorkspaceID: "aaaaaaaa-0000-4000-8000-000000000001", UserID: "bbbbbbbb-0000-4000-8000-000000000002"}
	for _, test := range []struct {
		name             string
		workspace, actor []string
		allowed          bool
	}{
		{"both omitted", nil, nil, true},
		{"exact principal", []string{p.WorkspaceID}, []string{p.UserID}, true},
		{"missing actor", []string{p.WorkspaceID}, nil, false},
		{"missing workspace", nil, []string{p.UserID}, false},
		{"empty", []string{""}, []string{p.UserID}, false},
		{"uppercase", []string{strings.ToUpper(p.WorkspaceID)}, []string{p.UserID}, false},
		{"uuid nil", []string{"00000000-0000-0000-0000-000000000000"}, []string{p.UserID}, false},
		{"braces", []string{"{" + p.WorkspaceID + "}"}, []string{p.UserID}, false},
		{"other actor", []string{p.WorkspaceID}, []string{domain.ID()}, false},
		{"other workspace", []string{domain.ID()}, []string{p.UserID}, false},
		{"repeated workspace", []string{p.WorkspaceID, p.WorkspaceID}, []string{p.UserID}, false},
		{"repeated actor", []string{p.WorkspaceID}, []string{p.UserID, p.UserID}, false},
		{"comma joined", []string{p.WorkspaceID + "," + p.WorkspaceID}, []string{p.UserID}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			for _, value := range test.workspace {
				r.Header.Add(expectedWorkspaceHeader, value)
			}
			for _, value := range test.actor {
				r.Header.Add(expectedActorHeader, value)
			}
			if got := expectedPrincipalMatches(r, p); got != test.allowed {
				t.Fatalf("match=%v want=%v", got, test.allowed)
			}
		})
	}
}

func TestExpectedPrincipalPGCookieSwitchRefusesPrivateBodiesAndWrites(t *testing.T) {
	api, _ := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "expected-owner-a", "password": "expected-password-a"}, nil, "")
	a := asRow(t, setup, 201)
	cookieA := setup.Result().Cookies()[0]
	register := request(api, "POST", "/api/v1/auth/register", domain.Row{"name": "expected-owner-b", "password": "expected-password-b"}, nil, "")
	b := asRow(t, register, 201)
	cookieB := register.Result().Cookies()[0]
	identity := func(session domain.Row) http.Header {
		return http.Header{http.CanonicalHeaderKey(expectedWorkspaceHeader): []string{domain.String(domain.DecodeRow(session["workspace"]), "id")}, http.CanonicalHeaderKey(expectedActorHeader): []string{domain.String(domain.DecodeRow(session["user"]), "id")}}
	}
	call := func(method, path string, cookie *http.Cookie, csrf string, headers http.Header) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewBufferString(`{}`))
		r.AddCookie(cookie)
		for key, values := range headers {
			for _, value := range values {
				r.Header.Add(key, value)
			}
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	readCalls, writeCalls := 0, 0
	api.Runtime = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if r.Method == "GET" {
			readCalls++
		} else {
			writeCalls++
		}
		respond(w, 200, domain.Row{"actorId": p.UserID, "privateBody": "verified-private-body"})
	})
	const path = "/api/v1/runtime/personal/conversations"
	asRow(t, call("GET", path, cookieA, "", identity(a)), 200)
	asRow(t, call("GET", path, cookieB, "", nil), 200) // optional headers preserve existing clients
	for _, method := range []string{"GET", "POST"} {
		w := call(method, path, cookieB, domain.String(b, "csrfToken"), identity(a))
		row := asRow(t, w, 401)
		if domain.String(row, "code") != "auth_scope_changed" || w.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(w.Body.String(), "verified-private-body") || len(w.Result().Cookies()) != 0 {
			t.Fatal("foreign-cookie request leaked or changed session", row, w.Header())
		}
	}
	if readCalls != 2 || writeCalls != 0 {
		t.Fatal("stale account reached private handler", readCalls, writeCalls)
	}
	valid := asRow(t, call("GET", path, cookieB, "", identity(b)), 200)
	if domain.String(valid, "actorId") != domain.String(domain.DecodeRow(b["user"]), "id") {
		t.Fatal(valid)
	}
	partial := identity(a)
	partial.Del(expectedActorHeader)
	asRow(t, call("GET", path, cookieB, "", partial), 401)
	// A matching header cannot authenticate a missing or invalid cookie.
	bad := call("GET", path, &http.Cookie{Name: "orafo_session", Value: "not-a-session"}, "", identity(b))
	asRow(t, bad, 401)
	if bad.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("authentication refusal may be cached")
	}
}

func TestExpectedPrincipalCORSAllowsBrowserGuardHeaders(t *testing.T) {
	api := New(nil, nil)
	api.AllowedOrigins["http://cache-guard.localhost:5396"] = true
	r := httptest.NewRequest("OPTIONS", "/api/v1/cache/bootstrap", nil)
	r.Header.Set("Origin", "http://cache-guard.localhost:5396")
	r.Header.Set("Access-Control-Request-Method", "GET")
	r.Header.Set("Access-Control-Request-Headers", expectedWorkspaceHeader+", "+expectedActorHeader)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 204 || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), expectedWorkspaceHeader) || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), expectedActorHeader) {
		raw, _ := json.Marshal(w.Header())
		t.Fatal(w.Code, string(raw))
	}
}
