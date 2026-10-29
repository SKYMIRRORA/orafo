package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func personalCommandHTTPBusinessDigest(t *testing.T, store *data.Store) string {
	t.Helper()
	var result strings.Builder
	for _, table := range []string{"personal_agent_profiles", "personal_agent_memories", "personal_agent_mutations", "personal_agents", "commands", "runtime_runs", "runtime_attempts", "billing_holds", "billing_hold_slices", "billing_admit", "billing_inflight", "provider_usage", "billing_orders", "billing_grants"} {
		var raw string
		if err := store.Pool.QueryRow(context.Background(), "SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb)::text FROM "+table+" t").Scan(&raw); err != nil {
			t.Fatal(table, err)
		}
		result.WriteString(table + ":" + data.Hash(raw) + "\n")
	}
	return data.Hash(result.String())
}

func TestPersonalAgentCommandCookieOnlyGuardWithoutDatabase(t *testing.T) {
	server := &Server{Store: &data.Store{}}
	for _, test := range []struct {
		name                         string
		session                      bool
		scope, authorization, cookie string
		want                         int
	}{
		{"anonymous", false, "", "", "", 401}, {"read-bearer", true, "read", "Bearer token", "", 403}, {"write-bearer", true, "write", "Bearer token", "token", 403}, {"missing-cookie", true, "", "", "", 401}, {"different-cookie", true, "", "", "other", 401}, {"invalid-id", true, "", "", "token", 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/api/v1/personal-agent/commands/invalid", nil)
			ctx := request.Context()
			if test.session {
				ctx = context.WithValue(ctx, sessionKey, data.Session{Token: "token", Principal: data.Principal{TokenScope: test.scope}})
			}
			route := chi.NewRouteContext()
			route.URLParams.Add("messageId", "invalid")
			ctx = context.WithValue(ctx, chi.RouteCtxKey, route)
			request = request.WithContext(ctx)
			if test.authorization != "" {
				request.Header.Set("Authorization", test.authorization)
			}
			if test.cookie != "" {
				request.AddCookie(&http.Cookie{Name: "orafo_session", Value: test.cookie})
			}
			out := httptest.NewRecorder()
			server.personalAgentCommand(out, request)
			if out.Code != test.want || !strings.Contains(out.Header().Get("Cache-Control"), "no-store") {
				t.Fatal(out.Code, out.Body.String(), out.Header())
			}
		})
	}
}

func TestPersonalAgentCommandOpenAPIMetadataOnlyCookieContract(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerPersonalAgentOpenAPI(paths, schemas)
	schema := domain.DecodeRow(schemas["PersonalAgentCommand"])
	properties := domain.DecodeRow(schema["properties"])
	if schema["additionalProperties"] != false || len(properties) != 8 {
		t.Fatal("metadata contract contains extra fields", schema)
	}
	for _, field := range []string{"schemaVersion", "workspaceId", "actorId", "messageId", "kind", "targetId", "requestDigest", "appliedAt"} {
		if properties[field] == nil {
			t.Fatal(field)
		}
	}
	if domain.Number(domain.DecodeRow(properties["schemaVersion"]), "const") != 1 {
		t.Fatal("schema version missing")
	}
	operation := domain.DecodeRow(domain.DecodeRow(paths["/personal-agent/commands/{messageId}"])["get"])
	raw, _ := json.Marshal(operation)
	if !strings.Contains(string(raw), `"sessionCookie"`) || strings.Contains(string(raw), `"bearerAuth"`) || operation["requestBody"] != nil {
		t.Fatal("operation widened transport", operation)
	}
	for _, code := range []string{"200", "400", "401", "403", "404"} {
		if domain.DecodeRow(operation["responses"])[code] == nil {
			t.Fatal(code)
		}
	}
}

func TestPersonalAgentCommandHTTPLostACKForgetMetadataAndSessionRenewal(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	session, err := store.Setup(ctx, "command-http-owner", "command-http-password")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: session.Token}
	base := "/api/v1/personal-agent"
	id, message := domain.ID(), domain.ID()
	body := data.CreatePersonalMemory{ID: id, MessageID: message, Text: "HTTP-ORIGINAL-PRIVATE-SECRET"}
	// Read nothing from the mutation's resource response: only GET confirms it.
	if out := request(api, "POST", base+"/memories", body, cookie, session.CSRFToken); out.Code != 201 {
		t.Fatal(out.Code, out.Body.String())
	}
	newText := "HTTP-UPDATED-PRIVATE-SECRET"
	asRow(t, request(api, "PATCH", base+"/memories/"+id, data.PatchPersonalMemory{MessageID: domain.ID(), ExpectedRevision: 1, Text: &newText}, cookie, session.CSRFToken), 200)
	asRow(t, request(api, "DELETE", base+"/memories/"+id, data.DeletePersonalMemory{MessageID: domain.ID(), ExpectedRevision: 2}, cookie, session.CSRFToken), 200)
	if _, err = store.Pool.Exec(ctx, `UPDATE auth_sessions SET expires_at=now()+interval '2 days' WHERE token_hash=$1`, data.Hash(session.Token)); err != nil {
		t.Fatal(err)
	}
	var oldExpiry time.Time
	if err = store.Pool.QueryRow(ctx, `SELECT expires_at FROM auth_sessions WHERE token_hash=$1`, data.Hash(session.Token)).Scan(&oldExpiry); err != nil {
		t.Fatal(err)
	}
	before := personalCommandHTTPBusinessDigest(t, store)
	endpoint := base + "/commands/" + message
	out := request(api, "GET", endpoint, nil, cookie, "")
	row := asRow(t, out, 200)
	if len(row) != 8 || row["kind"] != "memory.create" || row["targetId"] != id || row["workspaceId"] != session.Principal.WorkspaceID || row["actorId"] != session.Principal.UserID || row["messageId"] != message {
		t.Fatal("incorrect original metadata", row)
	}
	rawBody, _ := json.Marshal(body)
	if row["requestDigest"] != data.Hash(string(rawBody)) {
		t.Fatal("original typed request digest changed", row)
	}
	if out.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(out.Body.String(), body.Text) || strings.Contains(out.Body.String(), newText) {
		t.Fatal("private contents or cache policy leaked", out.Body.String(), out.Header())
	}
	for n := 0; n < 3; n++ {
		again := asRow(t, request(api, "GET", endpoint, nil, cookie, ""), 200)
		a, _ := json.Marshal(row)
		b, _ := json.Marshal(again)
		if string(a) != string(b) {
			t.Fatal("original receipt changed")
		}
	}
	if personalCommandHTTPBusinessDigest(t, store) != before {
		t.Fatal("metadata GET wrote business tables")
	}
	var renewed time.Time
	if err = store.Pool.QueryRow(ctx, `SELECT expires_at FROM auth_sessions WHERE token_hash=$1`, data.Hash(session.Token)).Scan(&renewed); err != nil || !renewed.After(oldExpiry) {
		t.Fatal("existing authentication renewal was changed", renewed, err)
	}
	t.Log("business table digests unchanged; existing auth_sessions expiry renewed separately")
}

func TestPersonalAgentCommandHTTPActorWorkspaceAndRevocation(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	a, err := store.Setup(ctx, "command-scope-a", "command-scope-password")
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.Register(ctx, "command-scope-b", "command-scope-password")
	if err != nil {
		t.Fatal(err)
	}
	foreignToken, foreignWorkspace := b.Token, b.Principal.WorkspaceID
	if _, err = store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), a.Principal.WorkspaceID, b.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	b, err = store.LoginWorkspace(ctx, "command-scope-b", "command-scope-password", a.Principal.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), foreignWorkspace, a.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	aForeign, err := store.LoginWorkspace(ctx, "command-scope-a", "command-scope-password", foreignWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	body := data.PatchPersonalProfile{MessageID: domain.ID(), ExpectedRevision: 0, Name: "PRIVATE-NAME-ORIGINAL", Instructions: "PRIVATE-INSTRUCTIONS-ORIGINAL"}
	if _, err = store.SavePersonalProfile(ctx, a.Principal, body); err != nil {
		t.Fatal(err)
	}
	endpoint := "/api/v1/personal-agent/commands/" + body.MessageID
	ac := &http.Cookie{Name: "orafo_session", Value: a.Token}
	asRow(t, request(api, "GET", endpoint, nil, nil, ""), 401)
	asRow(t, request(api, "GET", endpoint, nil, &http.Cookie{Name: "orafo_session", Value: b.Token}, ""), 404)
	asRow(t, request(api, "GET", endpoint, nil, &http.Cookie{Name: "orafo_session", Value: foreignToken}, ""), 404)
	asRow(t, request(api, "GET", endpoint, nil, &http.Cookie{Name: "orafo_session", Value: aForeign.Token}, ""), 404)
	profile := asRow(t, request(api, "GET", endpoint, nil, ac, ""), 200)
	if len(profile) != 7 || profile["targetId"] != nil || profile["kind"] != "profile" {
		t.Fatal(profile)
	}
	for _, scope := range []string{"read", "write"} {
		// A real stored bearer credential is scoped as owner but remains denied.
		token := domain.ID()
		if _, err = store.Pool.Exec(ctx, `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,'command-recovery-test',$4,$5,now()+interval '1 day')`, domain.ID(), a.Principal.UserID, a.Principal.WorkspaceID, data.Hash(token), scope); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("GET", endpoint, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		asRow(t, rec, 403)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, a.Principal.WorkspaceID, a.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	// Pre-auth revocation follows the unchanged global expired-session 401.
	asRow(t, request(api, "GET", endpoint, nil, ac, ""), 401)
	// A request already authenticated before revocation is fenced again by data.
	req := httptest.NewRequest("GET", endpoint, nil)
	req.AddCookie(ac)
	a.Token = ac.Value
	route := chi.NewRouteContext()
	route.URLParams.Add("messageId", body.MessageID)
	req = req.WithContext(context.WithValue(context.WithValue(req.Context(), sessionKey, a), chi.RouteCtxKey, route))
	out := httptest.NewRecorder()
	api.personalAgentCommand(out, req)
	asRow(t, out, 403)
}
