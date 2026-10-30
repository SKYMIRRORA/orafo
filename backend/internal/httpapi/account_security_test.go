package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestAccountSecurityRejectsFieldsThatDecodeToTheSameCommandOrSecret(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		out  any
	}{
		{"request-id-case", `{"requestId":"original","RequestID":"shadow"}`, &data.ChangeOwnPassword{}},
		{"request-id-unicode-fold", `{"requestId":"original","requeſtId":"shadow"}`, &data.ChangeOwnPassword{}},
		{"current-password-case", `{"currentPassword":"original-password","CurrentPassword":"shadow-password"}`, &data.ChangeOwnPassword{}},
		{"new-password-case", `{"newPassword":"original-password","NEWPASSWORD":"shadow-password"}`, &data.ChangeOwnPassword{}},
		{"new-password-unicode-fold", `{"newPassword":"original-password","newPaſſword":"shadow-password"}`, &data.ChangeOwnPassword{}},
		{"revoke-request-case", `{"requestId":"original","REQUESTID":"shadow"}`, &data.RevokeOwnSessions{}},
		{"target-session-case", `{"targetSessionId":"original","TargetSessionID":"shadow"}`, &data.RevokeOwnSessions{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(tc.raw))
			if err := decodeAccountSecurity(httptest.NewRecorder(), r, tc.out); err == nil {
				t.Fatal("two fields were accepted as the same original command, credential or session target")
			}
		})
	}
}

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

func TestAccountSecurityPGHTTPIdentityReplayErrorsAndSecretBoundary(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "security-boundary-owner", "password": "original-boundary-password"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(ss, "csrfToken")
	current, err := store.Authenticate(ctx, cookie.Value, false)
	if err != nil {
		t.Fatal(err)
	}
	extra := request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "security-boundary-owner", "password": "original-boundary-password"}, nil, "")
	asRow(t, extra, 200)
	foreign, err := store.Register(ctx, "security-boundary-foreign", "foreign-boundary-password")
	if err != nil {
		t.Fatal(err)
	}
	foreignCookie := &http.Cookie{Name: "orafo_session", Value: foreign.Token}
	// Synthetic bearer stays valid, but cannot enter these browser-only routes.
	bearer := domain.ID() + domain.ID()
	if _, err = store.Pool.Exec(ctx, `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,'security-boundary-fixture',$4,'write',now()+interval '1 day')`, domain.ID(), current.Principal.UserID, current.Principal.WorkspaceID, data.Hash(bearer)); err != nil {
		t.Fatal(err)
	}
	send := func(method, path string, body any, c *http.Cookie, token string, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		if c != nil {
			r.AddCookie(c)
		}
		if token != "" {
			r.Header.Set("X-CSRF-Token", token)
		}
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("private security response was cacheable")
		}
		for _, secret := range []string{"original-boundary-password", "new-boundary-password", "wrong-boundary-password", cookie.Value, csrf, foreign.Token, bearer, "password_hash", "token_hash", "csrf_token"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("security response body disclosed private credential material")
			}
		}
		return w
	}
	in := domain.Row{"requestId": domain.ID(), "currentPassword": "original-boundary-password", "newPassword": "new-boundary-password"}
	wrong := domain.Row{"requestId": domain.ID(), "currentPassword": "wrong-boundary-password", "newPassword": "new-boundary-password"}
	asRow(t, send("POST", "/api/v1/auth/security/password", wrong, cookie, csrf, nil), 400)
	asRow(t, send("GET", "/api/v1/auth/security/sessions", nil, cookie, "", nil), 200)
	asRow(t, send("POST", "/api/v1/auth/security/password", in, cookie, csrf, map[string]string{expectedActorHeader: domain.ID(), expectedWorkspaceHeader: current.Principal.WorkspaceID}), 401)
	for _, path := range []string{"/auth/security/sessions", "/auth/security/commands/" + domain.String(in, "requestId")} {
		asRow(t, send("GET", "/api/v1"+path, nil, cookie, "", map[string]string{"Authorization": "Bearer " + bearer}), 403)
	}
	asRow(t, send("POST", "/api/v1/auth/security/password", in, cookie, csrf, map[string]string{"Authorization": "Bearer " + bearer}), 403)
	asRow(t, send("GET", "/api/v1/auth/security/commands/"+domain.String(in, "requestId"), nil, cookie, "", nil), 404)
	var commands int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM account_security_commands`).Scan(&commands); err != nil || commands != 0 {
		t.Fatal("rejected commands wrote a receipt", commands, err)
	}
	// Duplicate aliases must be rejected before bcrypt or the durable command.
	raw := `{"requestId":"` + domain.String(in, "requestId") + `","RequestID":"` + domain.ID() + `","currentPassword":"original-boundary-password","newPassword":"new-boundary-password"}`
	r := httptest.NewRequest("POST", "/api/v1/auth/security/password", strings.NewReader(raw))
	r.AddCookie(cookie)
	r.Header.Set("X-CSRF-Token", csrf)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	asRow(t, w, 400)
	var hits int
	if err = store.Pool.QueryRow(ctx, `SELECT hits FROM account_password_checks WHERE actor_id=$1`, current.Principal.UserID).Scan(&hits); err != nil || hits != 1 {
		t.Fatal("ambiguous request consumed a password check", hits, err)
	}
	receipt := asRow(t, send("POST", "/api/v1/auth/security/password", in, cookie, csrf, nil), 200)
	commandPath := "/api/v1/auth/security/commands/" + domain.String(in, "requestId")
	asRow(t, send("GET", commandPath, nil, foreignCookie, "", nil), 404)
	// A second browser of the same actor may read the immutable original, but
	// cannot mutate/replay it using a different session secret.
	login := request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "security-boundary-owner", "password": "new-boundary-password"}, nil, "")
	next := asRow(t, login, 200)
	nextCookie := login.Result().Cookies()[0]
	recovered := asRow(t, send("GET", commandPath, nil, nextCookie, "", nil), 200)
	if domain.String(recovered, "requestId") != domain.String(receipt, "requestId") || recovered["revokedSessions"] != receipt["revokedSessions"] {
		t.Fatal("new browser changed the original receipt")
	}
	asRow(t, send("POST", "/api/v1/auth/security/password", in, nextCookie, domain.String(next, "csrfToken"), nil), 409)
	asRow(t, send("GET", "/api/v1/auth/security/sessions", nil, cookie, "", nil), 200)
	if _, err = store.Authenticate(ctx, bearer, true); err != nil {
		t.Fatal("browser password change silently revoked an API token", err)
	}
	foreignSessions, err := store.OwnAccountSessions(ctx, foreign.Principal, foreign.Token)
	if err != nil || len(foreignSessions.Sessions) != 1 {
		t.Fatal("foreign fixture sessions", err)
	}
	foreignRevoke := domain.Row{"requestId": domain.ID(), "targetSessionId": foreignSessions.Sessions[0].ID}
	foreignReceipt := asRow(t, send("POST", "/api/v1/auth/security/revoke-sessions", foreignRevoke, cookie, csrf, nil), 200)
	if foreignReceipt["revokedSessions"].(float64) != 0 {
		t.Fatal("another actor's session was revoked")
	}
	if _, err = store.Authenticate(ctx, foreign.Token, false); err != nil {
		t.Fatal("foreign browser lost authority", err)
	}
	all := domain.Row{"requestId": domain.ID()}
	revoked := asRow(t, send("POST", "/api/v1/auth/security/revoke-sessions", all, cookie, csrf, nil), 200)
	if revoked["revokedSessions"].(float64) != 1 {
		t.Fatal("expected only the other own browser to be revoked", revoked)
	}
	asRow(t, send("POST", "/api/v1/auth/security/revoke-sessions", all, cookie, csrf, nil), 200)
	asRow(t, send("GET", commandPath, nil, cookie, "", nil), 200)
	asRow(t, send("GET", "/api/v1/auth/security/sessions", nil, nextCookie, "", nil), 401)
}

func TestAccountSecurityPGHTTPRevokedInFlightWorkspaceSwitchCannotMintSession(t *testing.T) {
	for _, operation := range []string{"password", "revoke_sessions"} {
		t.Run(operation, func(t *testing.T) {
			api, store := testAPI(t)
			ctx := context.Background()
			setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "switch-security-owner", "password": "switch-original-password"}, nil, "")
			ss := asRow(t, setup, 201)
			keeper, keeperCSRF := setup.Result().Cookies()[0], domain.String(ss, "csrfToken")
			current, err := store.Authenticate(ctx, keeper.Value, false)
			if err != nil {
				t.Fatal(err)
			}
			extra := request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "switch-security-owner", "password": "switch-original-password"}, nil, "")
			old := asRow(t, extra, 200)
			oldCookie := extra.Result().Cookies()[0]
			host, err := store.Register(ctx, "switch-security-host", "switch-host-password")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), host.Principal.WorkspaceID, current.Principal.UserID); err != nil {
				t.Fatal(err)
			}
			// Pause after the real authentication/CSRF middleware has accepted
			// the old Cookie, before the actual switch handler/store finalizer.
			// No fake auth result, response or database adapter is injected.
			entered, release := make(chan struct{}), make(chan struct{})
			released := false
			defer func() {
				if !released {
					close(release)
				}
			}()
			gate := api.authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-release; api.switchWorkspace(w, r) }))
			route := chi.NewRouteContext()
			route.URLParams.Add("workspaceID", host.Principal.WorkspaceID)
			r := httptest.NewRequest("POST", "/api/v1/workspaces/"+host.Principal.WorkspaceID+"/switch", nil)
			r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, route))
			r.AddCookie(oldCookie)
			r.Header.Set("X-CSRF-Token", domain.String(old, "csrfToken"))
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { w := httptest.NewRecorder(); gate.ServeHTTP(w, r); done <- w }()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("old browser never passed actual authentication")
			}
			body := domain.Row{"requestId": domain.ID()}
			path := "/api/v1/auth/security/revoke-sessions"
			if operation == "password" {
				path = "/api/v1/auth/security/password"
				body["currentPassword"] = "switch-original-password"
				body["newPassword"] = "switch-new-password"
			}
			receipt := asRow(t, request(api, "POST", path, body, keeper, keeperCSRF), 200)
			if receipt["revokedSessions"].(float64) != 1 {
				t.Fatal("old browser was not revoked by the real security command", receipt)
			}
			close(release)
			released = true
			var response *httptest.ResponseRecorder
			select {
			case response = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("workspace switch did not finish")
			}
			if response.Code == 200 {
				cookies := response.Result().Cookies()
				if len(cookies) > 0 {
					if _, err = store.Authenticate(ctx, cookies[len(cookies)-1].Value, false); err == nil {
						t.Fatal("revoked in-flight browser minted a valid replacement session by switching workspace")
					}
				}
				t.Fatal("revoked in-flight browser incorrectly reported switch success")
			}
			asRow(t, response, 401)
			var replacementSessions int
			if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_sessions WHERE user_id=$1 AND workspace_id=$2`, current.Principal.UserID, host.Principal.WorkspaceID).Scan(&replacementSessions); err != nil || replacementSessions != 0 {
				t.Fatal("revoked switch retained a replacement session", replacementSessions, err)
			}
			// A still-authorized browser retains the ordinary switch behavior.
			valid := request(api, "POST", "/api/v1/workspaces/"+host.Principal.WorkspaceID+"/switch", nil, keeper, keeperCSRF)
			asRow(t, valid, 200)
			cookies := valid.Result().Cookies()
			fresh, err := store.Authenticate(ctx, cookies[len(cookies)-1].Value, false)
			if err != nil || fresh.Principal.WorkspaceID != host.Principal.WorkspaceID {
				t.Fatal("valid original browser could no longer switch", err)
			}
		})
	}
}
