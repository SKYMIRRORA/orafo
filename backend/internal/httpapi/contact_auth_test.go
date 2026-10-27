package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

type contactRecordedSend struct{ method, address, code, purpose string }
type contactRecorder struct {
	mu    sync.Mutex
	ready bool
	err   error
	sends []contactRecordedSend
}

func (c *contactRecorder) Secret() []byte { return bytes.Repeat([]byte{0x42}, 32) }
func (c *contactRecorder) Ready(method string) (bool, string) {
	return c.ready && (method == "email" || method == "phone"), "测试发送服务"
}
func (c *contactRecorder) Send(_ context.Context, method, address, code, purpose string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sends = append(c.sends, contactRecordedSend{method, address, code, purpose})
	return c.err
}
func (c *contactRecorder) last() contactRecordedSend {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sends[len(c.sends)-1]
}

func TestContactPeerForwardingRequiresExplicitTrustedProxy(t *testing.T) {
	for _, tc := range []struct {
		remote, forwarded string
		trusted           []string
		want              string
	}{
		{"198.51.100.10:1234", "1.2.3.4", nil, "198.51.100.10"},
		{"127.0.0.1:1234", "198.51.100.10", []string{"127.0.0.0/8"}, "198.51.100.10"},
		{"127.0.0.1:1234", "1.2.3.4, 198.51.100.10", []string{"127.0.0.0/8"}, "198.51.100.10"},
		{"127.0.0.1:1234", "198.51.100.10, 10.1.1.1", []string{"127.0.0.0/8", "10.0.0.0/8"}, "198.51.100.10"},
		{"127.0.0.1:1234", "malformed", []string{"127.0.0.0/8"}, "127.0.0.1"},
		{"[::1]:1234", "198.51.100.10", nil, "::1"},
	} {
		if got := contactClientIP(tc.remote, tc.forwarded, tc.trusted); got != tc.want {
			t.Fatalf("%+v got %s", tc, got)
		}
	}
}

func TestContactAuthRejectsAuthorityAndUnsafeRequestsBeforeDatabase(t *testing.T) {
	api := &Server{}
	for _, session := range []data.Session{{}, {Principal: data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), Role: "owner"}}, {Developer: true, Principal: data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), TokenScope: "write"}}} {
		r := httptest.NewRequest("GET", "/api/v1/auth/login-settings", nil)
		r = r.WithContext(context.WithValue(r.Context(), sessionKey, session))
		w := httptest.NewRecorder()
		api.contactLoginSettings(w, r)
		if w.Code != 403 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for _, tc := range []struct{ body, contentType, fetchSite string }{
		{`{"method":"email","address":"a@example.com"}`, "text/plain", ""},
		{`{"method":"email","address":"a@example.com"}`, "application/json", "cross-site"},
		{`{"method":"email","address":"a@example.com","unknown":true}`, "application/json", ""},
		{`{} {}`, "application/json", ""},
	} {
		r := httptest.NewRequest("POST", "/api/v1/auth/code/request", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.contentType)
		r.Header.Set("Sec-Fetch-Site", tc.fetchSite)
		w := httptest.NewRecorder()
		api.requestContactLoginCode(w, r)
		if w.Code != 400 && w.Code != 403 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

// A real migrated private schema and real auth/CSRF middleware. Delivery is an
// in-process recorder, so this exercises no external mail/SMS or paid models.
func TestContactAuthPGHTTPAdminBindingLoginShutdownAndRecoveryBoundaries(t *testing.T) {
	api, store := testAPI(t)
	recorder := &contactRecorder{ready: true}
	api.ContactDelivery = recorder
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "contact-owner", "password": "contact-test-password"}, nil, "")
	row := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := row["csrfToken"].(string)
	uid := row["user"].(map[string]any)["id"].(string)
	call := func(method, path string, body any, authenticated bool, want int) domain.Row {
		t.Helper()
		var c *http.Cookie
		var token string
		if authenticated {
			c = cookie
			token = csrf
		}
		w := request(api, method, "/api/v1"+path, body, c, token)
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("cacheable auth response", path, w.Header())
		}
		return asRow(t, w, want)
	}
	methods := call("GET", "/auth/methods", nil, false, 200)
	if methods["email"] != false || methods["phone"] != false || methods["password"] != true {
		t.Fatal(methods)
	}
	call("POST", "/auth/code/request", domain.Row{"method": "email", "address": "owner@example.com"}, false, 403)
	if len(recorder.sends) != 0 {
		t.Fatal("disabled channel sent externally")
	}
	call("GET", "/auth/login-settings", nil, true, 403)
	api.developerUserIDs = map[string]bool{uid: true}
	settings := call("GET", "/auth/login-settings", nil, true, 200)
	if settings["emailEnabled"] != false || settings["phoneEnabled"] != false {
		t.Fatal(settings)
	}
	// Channel configuration cannot be enabled just because a browser toggled it.
	recorder.ready = false
	call("PUT", "/auth/login-settings", domain.Row{"expectedRevision": settings["revision"], "emailEnabled": true, "phoneEnabled": false}, true, 503)
	recorder.ready = true
	if w := request(api, "PUT", "/api/v1/auth/login-settings", domain.Row{"expectedRevision": settings["revision"], "emailEnabled": true, "phoneEnabled": false}, cookie, ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
	settings = call("PUT", "/auth/login-settings", domain.Row{"expectedRevision": settings["revision"], "emailEnabled": true, "phoneEnabled": true}, true, 200)
	call("PUT", "/auth/login-settings", domain.Row{"expectedRevision": 1, "emailEnabled": false, "phoneEnabled": false}, true, 409)
	// Fixture-only time advancement; the data suite independently tests limits.
	advance := func() {
		t.Helper()
		if _, err := store.Pool.Exec(context.Background(), `UPDATE auth_contact_limits SET window_start=now()-interval '2 days',last_hit=now()-interval '2 days'`); err != nil {
			t.Fatal(err)
		}
	}
	bind := func(method, address string) {
		t.Helper()
		advance()
		call("POST", "/auth/contacts/code", domain.Row{"method": method, "address": address, "password": "wrong-password"}, true, 400)
		receipt := call("POST", "/auth/contacts/code", domain.Row{"method": method, "address": address, "password": "contact-test-password"}, true, 200)
		encoded, _ := json.Marshal(receipt)
		sent := recorder.last()
		if strings.Contains(string(encoded), sent.code) || strings.Contains(string(encoded), sent.address) {
			t.Fatal("receipt leaked private delivery")
		}
		call("POST", "/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": sent.code}, false, 401)
		wrong := "000000"
		if wrong == sent.code {
			wrong = "111111"
		}
		call("POST", "/auth/contacts", domain.Row{"challengeId": receipt["challengeId"], "code": wrong}, true, 400)
		call("GET", "/auth/contacts", nil, true, 200)
		contact := call("POST", "/auth/contacts", domain.Row{"challengeId": receipt["challengeId"], "code": sent.code}, true, 200)
		if contact["method"] != method {
			t.Fatal(contact)
		}
	}
	bind("email", "Owner+film@Example.com")
	bind("phone", "13800138000")
	items := call("GET", "/auth/contacts", nil, true, 200)["items"].([]any)
	if len(items) != 2 {
		t.Fatal(items)
	}
	for _, identity := range []struct{ method, address string }{{"email", "owner+film@example.com"}, {"phone", "+8613800138000"}} {
		advance()
		receipt := call("POST", "/auth/code/request", domain.Row{"method": identity.method, "address": identity.address}, false, 200)
		code := recorder.last().code
		login := request(api, "POST", "/api/v1/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": code}, nil, "")
		logged := asRow(t, login, 200)
		if logged["user"].(map[string]any)["id"] != uid || logged["developer"] != true {
			t.Fatal(logged)
		}
		c := login.Result().Cookies()[0]
		if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != int(data.SessionLifetime.Seconds()) || logged["csrfToken"] == "" {
			t.Fatal("session cookie/CSRF missing")
		}
		call("POST", "/auth/code/login", domain.Row{"challengeId": receipt["challengeId"], "code": code}, false, 401)
	}
	// Unknown valid identities receive the same receipt/message, but cannot sign up.
	advance()
	unknown := call("POST", "/auth/code/request", domain.Row{"method": "email", "address": "not-linked@example.com"}, false, 200)
	call("POST", "/auth/code/login", domain.Row{"challengeId": unknown["challengeId"], "code": recorder.last().code}, false, 401)
	var users int
	if err := store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&users); err != nil || users != 1 {
		t.Fatal(users, err)
	}
	// Disable and re-enable: the original challenge remains invalid forever.
	advance()
	original := call("POST", "/auth/code/request", domain.Row{"method": "email", "address": "owner+film@example.com"}, false, 200)
	originalCode := recorder.last().code
	settings = call("PUT", "/auth/login-settings", domain.Row{"expectedRevision": settings["revision"], "emailEnabled": false, "phoneEnabled": true}, true, 200)
	call("POST", "/auth/code/login", domain.Row{"challengeId": original["challengeId"], "code": originalCode}, false, 401)
	settings = call("PUT", "/auth/login-settings", domain.Row{"expectedRevision": settings["revision"], "emailEnabled": true, "phoneEnabled": true}, true, 200)
	call("POST", "/auth/code/login", domain.Row{"challengeId": original["challengeId"], "code": originalCode}, false, 401)
	// The old browser session and password fallback survive channel changes.
	call("GET", "/auth/contacts", nil, true, 200)
	asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "contact-owner", "password": "contact-test-password"}, nil, ""), 200)
	call("POST", "/auth/contacts/email/remove", domain.Row{"password": "wrong-password"}, true, 400)
	call("POST", "/auth/contacts/email/remove", domain.Row{"password": "contact-test-password"}, true, 200)
	if got := call("GET", "/auth/contacts", nil, true, 200)["items"].([]any); len(got) != 1 {
		t.Fatal(got)
	}
	// Raw provider errors are never sent to fail(), logs or the browser.
	advance()
	recorder.err = errors.New("credential-private code=123456")
	failed := call("POST", "/auth/code/request", domain.Row{"method": "email", "address": "not-linked@example.com"}, false, 503)
	encoded, _ := json.Marshal(failed)
	if strings.Contains(string(encoded), "credential-private") || strings.Contains(string(encoded), "123456") {
		t.Fatal(string(encoded))
	}
	// An existing unready channel cannot prevent turning the other channel off.
	recorder.ready = false
	settings = call("PUT", "/auth/login-settings", domain.Row{"expectedRevision": settings["revision"], "emailEnabled": true, "phoneEnabled": false}, true, 200)
	delete(api.developerUserIDs, uid)
	call("GET", "/auth/login-settings", nil, true, 403)
}

func TestContactAuthOpenAPIHasAllRoutesAndPrivateSecurity(t *testing.T) {
	paths := OpenAPI()["paths"].(domain.Row)
	for _, path := range []string{"/auth/methods", "/auth/code/request", "/auth/code/login", "/auth/login-settings", "/auth/contacts", "/auth/contacts/code", "/auth/contacts/{method}/remove"} {
		if paths[path] == nil {
			t.Fatal("missing contact auth route", path)
		}
	}
	for _, path := range []string{"/auth/login-settings", "/auth/contacts", "/auth/contacts/code", "/auth/contacts/{method}/remove"} {
		for method, value := range paths[path].(domain.Row) {
			if method != "get" && method != "post" && method != "put" {
				continue
			}
			if len(value.(domain.Row)["security"].([]domain.Row)) != 1 {
				t.Fatal(path, "not cookie-only")
			}
		}
	}
}
