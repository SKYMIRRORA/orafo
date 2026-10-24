package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

// Real isolated PostgreSQL, session middleware and TCP HTTP. This test never
// configures a Gateway, admits a Run or contacts a model provider.
func TestCreativeTeamManagementPGHTTPCookieLifecycleRevocationAndOriginalReceipt(t *testing.T) {
	api, store := testAPI(t)
	server := httptest.NewServer(api)
	defer server.Close()
	ctx := context.Background()
	var cookie *http.Cookie
	var csrf string
	call := func(method, path string, body any, want int) []byte {
		t.Helper()
		var input io.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			input = bytes.NewReader(raw)
		}
		req, err := http.NewRequest(method, server.URL+path, input)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != want {
			t.Fatalf("%s %s: HTTP %d want %d: %s (%v)", method, path, response.StatusCode, want, raw, err)
		}
		if cookies := response.Cookies(); len(cookies) > 0 {
			cookie = cookies[0]
		}
		return raw
	}
	decode := func(raw []byte, value any) {
		t.Helper()
		if err := json.Unmarshal(raw, value); err != nil {
			t.Fatal(err)
		}
	}
	var session struct {
		User      struct{ ID string } `json:"user"`
		Workspace struct{ ID string } `json:"workspace"`
		CSRFToken string              `json:"csrfToken"`
		Developer bool                `json:"developer"`
		Role      string              `json:"role"`
	}
	decode(call("POST", "/api/v1/auth/setup", domain.Row{"name": "隔离管理验收", "password": "isolated-management-fixture-only"}, 201), &session)
	csrf = session.CSRFToken
	if cookie == nil || !cookie.HttpOnly || session.Role != "owner" || session.Developer {
		t.Fatal("setup must yield a real ordinary-owner session")
	}
	persona, ok := creativeteam.PersonaByID("episode_writer")
	if !ok {
		t.Fatal("reviewed writer missing")
	}
	definition := persona.Definition
	document, _ := json.Marshal(definition)
	save := creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: definition.PersonaID, ExpectedRevision: 0, Document: document}
	const base = "/api/v1/developer/creative-team"
	const documents = base + "/documents?kind=definition&key=episode_writer"
	const actions = base + "/documents/definition/episode_writer/actions"
	counts := func() [5]int64 {
		t.Helper()
		var result [5]int64
		if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM creative_team_documents),(SELECT count(*) FROM creative_team_revisions),(SELECT count(*) FROM creative_team_commands),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&result[0], &result[1], &result[2], &result[3], &result[4]); err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := counts()
	for _, path := range []string{base + "/catalog", documents, base + "/commands/" + save.CommandID} {
		call("GET", path, nil, 403)
	}
	call("POST", base+"/documents", save, 403)
	if counts() != before {
		t.Fatal("ordinary owner reached configuration persistence")
	}
	api.developerUserIDs = map[string]bool{session.User.ID: true}
	decode(call("GET", "/api/v1/auth/session", nil, 200), &session)
	if !session.Developer || session.Role != "owner" {
		t.Fatal("allowlist did not project onto the actual session")
	}
	var catalog creativeteam.CatalogSnapshot
	decode(call("GET", base+"/catalog", nil, 200), &catalog)
	if len(catalog.Personas) != 36 || len(catalog.RecipeTemplates) != 8 {
		t.Fatal("actual developer catalog incomplete")
	}
	var first creativeteam.CommandReceipt
	decode(call("POST", base+"/documents", save, 200), &first)
	if first.Ref.Revision != 1 || first.HeadRevision != 1 || first.Enabled {
		t.Fatal("save must create an inactive immutable revision", first)
	}
	stale := save
	stale.CommandID = domain.ID()
	afterSave := counts()
	call("POST", base+"/documents", stale, 409)
	if counts() != afterSave {
		t.Fatal("stale head CAS left a new revision or receipt")
	}
	for _, action := range []string{"validate", "stage", "activate"} {
		in := creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: first.Ref.Revision, Digest: first.Ref.Digest, ExpectedActivationRevision: 0}
		var receipt creativeteam.CommandReceipt
		decode(call("POST", actions, in, 200), &receipt)
		if action == "activate" && (!receipt.Enabled || receipt.Ref != first.Ref || receipt.ActivationRevision != 1) {
			t.Fatal("validated/staged revision was not actually activated", receipt)
		}
	}
	definition.ProfessionalPrompt += "\n仅供隔离管理验收的新草稿。"
	document, _ = json.Marshal(definition)
	secondSave := creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: definition.PersonaID, ExpectedRevision: 1, Document: document}
	call("POST", base+"/documents", secondSave, 200)
	var view creativeteam.DocumentView
	decode(call("GET", documents, nil, 200), &view)
	if view.HeadRevision != 2 || view.ActiveRef == nil || *view.ActiveRef != first.Ref || !view.Enabled || view.ActivationRevision != 1 {
		t.Fatal("saving a draft silently replaced the active definition", view)
	}
	stop := creativeteam.ActionInput{CommandID: domain.ID(), Action: "disable", Revision: first.Ref.Revision, Digest: first.Ref.Digest, ExpectedActivationRevision: 0}
	afterDraft := counts()
	call("POST", actions, stop, 409)
	if counts() != afterDraft {
		t.Fatal("stale activation CAS persisted a control receipt")
	}
	stop.CommandID, stop.ExpectedActivationRevision = domain.ID(), 1
	var stopped creativeteam.CommandReceipt
	decode(call("POST", actions, stop, 200), &stopped)
	decode(call("GET", documents, nil, 200), &view)
	if stopped.Enabled || view.Enabled || view.ActivationRevision != 2 || view.ActiveRef == nil || *view.ActiveRef != first.Ref {
		t.Fatal("disable must stop new dispatch without losing the original active ref", view, stopped)
	}
	beforeRecovery := counts()
	delete(api.developerUserIDs, session.User.ID)
	decode(call("GET", "/api/v1/auth/session", nil, 200), &session)
	if session.Developer || session.Role != "owner" {
		t.Fatal("ordinary owner retained a revoked developer projection")
	}
	for _, path := range []string{base + "/catalog", documents, base + "/commands/" + save.CommandID, base + "/commands/" + stop.CommandID} {
		call("GET", path, nil, 403)
	}
	call("POST", base+"/documents", secondSave, 403)
	call("POST", actions, stop, 403)
	if counts() != beforeRecovery {
		t.Fatal("revoked developer read or wrote through a stale session")
	}
	api.developerUserIDs[session.User.ID] = true
	var recoveredFirst, recoveredStop creativeteam.CommandReceipt
	decode(call("GET", base+"/commands/"+save.CommandID, nil, 200), &recoveredFirst)
	decode(call("GET", base+"/commands/"+stop.CommandID, nil, 200), &recoveredStop)
	if !reflect.DeepEqual(first, recoveredFirst) || !reflect.DeepEqual(stopped, recoveredStop) || counts() != beforeRecovery {
		t.Fatal("GET recovery replaced or recomputed an original receipt")
	}
	if beforeRecovery[3] != 0 || beforeRecovery[4] != 0 {
		t.Fatal("configuration lifecycle unexpectedly admitted Runtime work")
	}
}
