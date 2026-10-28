package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func managementOwner(t *testing.T) (*Server, *data.Store, data.Principal, *http.Cookie, string) {
	t.Helper()
	api, store := testAPI(t)
	w := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "management-owner", "password": "management-password"}, nil, "")
	ss := asRow(t, w, 201)
	p := data.Principal{UserID: domain.String(domain.DecodeRow(ss["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(ss["workspace"]), "id"), Role: "owner"}
	if err := store.GrantTier(context.Background(), p.WorkspaceID, "yuhua"); err != nil {
		t.Fatal(err)
	}
	return api, store, p, w.Result().Cookies()[0], domain.String(ss, "csrfToken")
}

func TestMemberRevisionAndOwnershipBoundaries(t *testing.T) {
	api, store, owner, cookie, csrf := managementOwner(t)
	ctx := context.Background()
	invite := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer"}, cookie, csrf), 201)
	asRow(t, request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "ordinary-member", "password": "ordinary-password"}, nil, ""), 201)
	var memberID, ownerID string
	if err := store.Pool.QueryRow(ctx, `SELECT id FROM memberships WHERE workspace_id=$1 AND role='viewer'`, owner.WorkspaceID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if err := store.Pool.QueryRow(ctx, `SELECT id FROM memberships WHERE workspace_id=$1 AND role='owner'`, owner.WorkspaceID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/members/" + memberID
	for _, rev := range []any{nil, 0, -1, 1.5, "1", true, float64(9007199254740992)} {
		asRow(t, request(api, "PATCH", path, domain.Row{"role": "editor", "expectedRevision": rev}, cookie, csrf), 400)
	}
	asRow(t, request(api, "PATCH", path, domain.Row{"role": "editor"}, cookie, csrf), 400)
	asRow(t, request(api, "PATCH", path, domain.Row{"role": "owner", "expectedRevision": 1}, cookie, csrf), 400)
	asRow(t, request(api, "PATCH", "/api/v1/members/"+ownerID, domain.Row{"role": "editor", "expectedRevision": 1}, cookie, csrf), 400)
	unchanged := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
	if unchanged["role"] != "viewer" || unchanged["revision"] != float64(1) {
		t.Fatal("rejected patches mutated membership", unchanged)
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for _, role := range []string{"editor", "reviewer"} {
		wg.Add(1)
		go func(role string) {
			defer wg.Done()
			results <- request(api, "PATCH", path, domain.Row{"role": role, "expectedRevision": 1}, cookie, csrf)
		}(role)
	}
	wg.Wait()
	close(results)
	passed, conflicted := 0, 0
	for r := range results {
		switch r.Code {
		case 200:
			passed++
		case 409:
			if asRow(t, r, 409)["code"] != "revision_conflict" {
				t.Fatal(r.Body.String())
			}
			conflicted++
		default:
			t.Fatal(r.Code, r.Body.String())
		}
	}
	if passed != 1 || conflicted != 1 {
		t.Fatal(passed, conflicted)
	}
	current := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
	asRow(t, request(api, "PATCH", path, domain.Row{"role": current["role"], "expectedRevision": 1}, cookie, csrf), 409)
	noop := asRow(t, request(api, "PATCH", path, domain.Row{"role": current["role"], "expectedRevision": 2}, cookie, csrf), 200)
	if noop["revision"] != float64(2) {
		t.Fatal("no-op changed revision", noop)
	}
}

func TestManagementCreationIdentityAndMetadataRecovery(t *testing.T) {
	api, store, owner, cookie, csrf := managementOwner(t)
	ctx := context.Background()
	for _, kind := range []string{"invitation", "token"} {
		t.Run(kind, func(t *testing.T) {
			id := domain.ID()
			path := "/api/v1/invitations"
			body := domain.Row{"role": "reviewer", "expiresInHours": 72, "clientRequestId": id}
			if kind == "token" {
				path = "/api/v1/auth/tokens"
				body = domain.Row{"name": "recovery-key", "scope": "read", "clientRequestId": id}
			}
			var wg sync.WaitGroup
			results := make(chan *httptest.ResponseRecorder, 4)
			for range 4 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					results <- request(api, "POST", path, body, cookie, csrf)
				}()
			}
			wg.Wait()
			close(results)
			secrets, replays := 0, 0
			var originalSecret string
			for result := range results {
				row := asRow(t, result, 201)
				if result.Header().Get("Cache-Control") != "private, no-store" {
					t.Fatal("credential creation or metadata replay may be cached", kind, result.Header().Get("Cache-Control"))
				}
				metadata := row
				if kind == "invitation" {
					metadata = domain.DecodeRow(row["invitation"])
				}
				if metadata["id"] != id {
					t.Fatal(row)
				}
				if row["replayed"] == true {
					replays++
					if _, ok := row["token"]; ok {
						t.Fatal("replay returned a secret", row)
					}
					if _, ok := row["acceptUrl"]; ok {
						t.Fatal("replay returned a secret link", row)
					}
				} else {
					secrets++
					originalSecret = domain.String(row, "token")
					if originalSecret == "" || row["replayed"] != false {
						t.Fatal(row)
					}
				}
				if strings.Contains(result.Body.String(), "tokenHash") || strings.Contains(result.Body.String(), "token_hash") {
					t.Fatal("creation leaked a credential hash")
				}
			}
			if secrets != 1 || replays != 3 {
				t.Fatal(secrets, replays)
			}
			metadataResponse := request(api, "GET", path+"/"+id, nil, cookie, "")
			metadata := asRow(t, metadataResponse, 200)
			if metadataResponse.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal("original credential metadata may be cached", kind, metadataResponse.Header().Get("Cache-Control"))
			}
			if metadata["id"] != id || strings.Contains(metadataResponse.Body.String(), originalSecret) || strings.Contains(metadataResponse.Body.String(), data.Hash(originalSecret)) {
				t.Fatal("metadata leaked/changed original credential", metadata)
			}
			if kind == "token" {
				list := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
				found := false
				for _, raw := range list["items"].([]any) {
					item := domain.DecodeRow(raw)
					if item["id"] == id {
						listedAt, le := time.Parse(time.RFC3339Nano, domain.String(item, "createdAt"))
						originalAt, oe := time.Parse(time.RFC3339Nano, domain.String(metadata, "createdAt"))
						found = le == nil && oe == nil && listedAt.Equal(originalAt)
					}
				}
				if !found {
					t.Fatal("token list omitted original metadata creation time", list)
				}
			}
			if kind == "invitation" {
				body["role"] = "viewer"
			} else {
				body["scope"] = "write"
			}
			asRow(t, request(api, "POST", path, body, cookie, csrf), 409)
			if kind == "invitation" {
				body["role"] = "reviewer"
				body["expiresInHours"] = 1
				asRow(t, request(api, "POST", path, body, cookie, csrf), 409)
				body["expiresInHours"] = 72
			} else {
				body["scope"] = "read"
				body["name"] = "changed-key"
				asRow(t, request(api, "POST", path, body, cookie, csrf), 409)
				body["name"] = "recovery-key"
			}
			asRow(t, request(api, "DELETE", path+"/"+id, nil, cookie, csrf), 200)
			replayed := asRow(t, request(api, "POST", path, body, cookie, csrf), 201)
			if replayed["replayed"] != true || replayed["token"] != nil {
				t.Fatal("revoked original was recreated", replayed)
			}
			// Cross-workspace reuse cannot reveal the original metadata.
			other := owner
			other.WorkspaceID = domain.ID()
			if _, err := store.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'other workspace')`, other.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), other.UserID, other.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			var err error
			if kind == "invitation" {
				_, err = store.CreateInvitation(ctx, other, "reviewer", 72, id)
			} else {
				_, err = store.IssueToken(ctx, other, "recovery-key", "read", id)
			}
			if err == nil || err.Error() == "" {
				t.Fatal("cross-workspace ID reuse succeeded")
			}
			// Legacy callers without an ID still create separate records.
			delete(body, "clientRequestId")
			first := asRow(t, request(api, "POST", path, body, cookie, csrf), 201)
			second := asRow(t, request(api, "POST", path, body, cookie, csrf), 201)
			if kind == "invitation" {
				first, second = domain.DecodeRow(first["invitation"]), domain.DecodeRow(second["invitation"])
			}
			if first["id"] == second["id"] {
				t.Fatal("omitted IDs unexpectedly deduplicated")
			}
		})
	}
	for _, path := range []string{"/api/v1/invitations/", "/api/v1/auth/tokens/", "/api/v1/members/"} {
		asRow(t, request(api, "GET", path+domain.ID(), nil, cookie, ""), 404)
		asRow(t, request(api, "GET", path+"invalid", nil, cookie, ""), 400)
	}
}

func bearerRequest(api *Server, method, path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	return w
}

func TestOwnTokenRevocationUsesCurrentMembershipAndScope(t *testing.T) {
	api, store, owner, cookie, csrf := managementOwner(t)
	ctx := context.Background()
	read := asRow(t, request(api, "POST", "/api/v1/auth/tokens", domain.Row{"name": "read authority", "scope": "read"}, cookie, csrf), 201)
	write := asRow(t, request(api, "POST", "/api/v1/auth/tokens", domain.Row{"name": "write authority", "scope": "write"}, cookie, csrf), 201)
	target := asRow(t, request(api, "POST", "/api/v1/auth/tokens", domain.Row{"name": "target", "scope": "read"}, cookie, csrf), 201)
	path := "/api/v1/auth/tokens/" + domain.String(target, "id")
	asRow(t, bearerRequest(api, "DELETE", path, domain.String(read, "token")), 403)
	if _, err := store.Authenticate(ctx, domain.String(target, "token"), true); err != nil {
		t.Fatal("read-only request revoked target", err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	asRow(t, bearerRequest(api, "GET", path, domain.String(read, "token")), 200)
	// An active viewer can stop their own existing key using a writable session.
	asRow(t, bearerRequest(api, "DELETE", path, domain.String(write, "token")), 200)
	asRow(t, request(api, "DELETE", "/api/v1/auth/tokens/"+domain.String(write, "id"), nil, cookie, csrf), 200)
	metadata := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
	if metadata["revokedAt"] == nil {
		t.Fatal(metadata)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='reviewer' WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "DELETE", "/api/v1/auth/tokens/"+domain.String(read, "id"), nil, cookie, csrf), 200)
	foreign, err := store.Register(ctx, "foreign-key-owner", "foreign-key-password")
	if err != nil {
		t.Fatal(err)
	}
	foreignID := domain.ID()
	if _, err = store.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), foreign.Principal.UserID, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,'foreign key',$4,'read',now()+interval '1 day')`, foreignID, foreign.Principal.UserID, owner.WorkspaceID, data.Hash("foreign-key-secret")); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "GET", "/api/v1/auth/tokens/"+foreignID, nil, cookie, ""), 404)
	asRow(t, request(api, "DELETE", "/api/v1/auth/tokens/"+foreignID, nil, cookie, csrf), 404)
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RevokeToken(ctx, owner, domain.String(read, "id")); err == nil {
		t.Fatal("stale disabled principal revoked a key")
	}
	asRow(t, request(api, "GET", path, nil, cookie, ""), 401)
}

func TestInvitationAcceptanceSharesLoginAttemptWindow(t *testing.T) {
	api, store, owner, cookie, csrf := managementOwner(t)
	ctx := context.Background()
	if _, err := store.Register(ctx, "existing-victim", "victim-password"); err != nil {
		t.Fatal(err)
	}
	invite := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "reviewer"}, cookie, csrf), 201)
	// One failed ordinary login consumes the same name-based window as invite acceptance.
	asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "Existing-Victim", "password": "wrong-password"}, nil, ""), 401)
	if _, err := store.Pool.Exec(ctx, `UPDATE auth_login_failures SET hits=7 WHERE name_key='existing-victim'`); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "EXISTING-VICTIM", "password": "wrong-password"}, nil, ""), 401)
	asRow(t, request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "existing-victim", "password": "victim-password"}, nil, ""), 429)
	asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "existing-victim", "password": "victim-password"}, nil, ""), 429)
	var count int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatal("blocked attempt joined workspace", count, err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE auth_login_failures SET window_start=now()-interval '16 minutes' WHERE name_key='existing-victim'`); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "existing-victim", "password": "victim-password"}, nil, ""), 201)
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_login_failures WHERE name_key='existing-victim'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("successful acceptance did not clear login attempts", count, err)
	}
	if _, err := store.Register(ctx, "burst-victim", "victim-password"); err != nil {
		t.Fatal(err)
	}
	burstInvite := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer"}, cookie, csrf), 201)
	var wg sync.WaitGroup
	codes := make(chan int, 16)
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": burstInvite["token"], "name": "BURST-VICTIM", "password": "wrong-password"}, nil, "").Code
		}()
	}
	wg.Wait()
	close(codes)
	denied, limited := 0, 0
	for code := range codes {
		switch code {
		case 401:
			denied++
		case 429:
			limited++
		default:
			t.Fatal("unexpected concurrent acceptance response", code)
		}
	}
	if denied != 8 || limited != 8 {
		t.Fatal("concurrent invite acceptance bypassed shared login limit", denied, limited)
	}
}

func TestManagementOriginalScopeAndEndedRequests(t *testing.T) {
	api, store, owner, cookie, csrf := managementOwner(t)
	ctx := context.Background()
	invitationID, tokenID := domain.ID(), domain.ID()
	inviteBody := domain.Row{"role": "viewer", "expiresInHours": 72, "clientRequestId": invitationID}
	tokenBody := domain.Row{"name": "original", "scope": "write", "clientRequestId": tokenID}
	invite := asRow(t, request(api, "POST", "/api/v1/invitations", inviteBody, cookie, csrf), 201)
	key := asRow(t, request(api, "POST", "/api/v1/auth/tokens", tokenBody, cookie, csrf), 201)
	for _, invalid := range []any{"", "invalid", nil, true, 1} {
		asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "clientRequestId": invalid}, cookie, csrf), 400)
		asRow(t, request(api, "POST", "/api/v1/auth/tokens", domain.Row{"name": "invalid", "scope": "read", "clientRequestId": invalid}, cookie, csrf), 400)
	}
	other, err := store.Register(ctx, "co-owner", "co-owner-password")
	if err != nil {
		t.Fatal(err)
	}
	foreignCookie := &http.Cookie{Name: "orafo_session", Value: other.Token}
	var ownerMemberID string
	if err = store.Pool.QueryRow(ctx, `SELECT id FROM memberships WHERE workspace_id=$1 AND user_id=$2`, owner.WorkspaceID, owner.UserID).Scan(&ownerMemberID); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/invitations/" + invitationID, "/api/v1/auth/tokens/" + tokenID, "/api/v1/members/" + ownerMemberID} {
		asRow(t, request(api, "GET", path, nil, foreignCookie, ""), 404)
	}
	// Historical co-owner memberships are valid, but the creator remains part of
	// an idempotent request's identity even when both actors own the same workspace.
	if _, err = store.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), other.Principal.UserID, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	coOwner := other.Principal
	coOwner.WorkspaceID = owner.WorkspaceID
	if _, err = store.CreateInvitation(ctx, coOwner, "viewer", 72, invitationID); err == nil {
		t.Fatal("co-owner reused another actor's invitation ID")
	} else if e, ok := err.(*domain.Error); !ok || e.Code != "conflict" {
		t.Fatal(err)
	}
	if _, err = store.IssueToken(ctx, coOwner, "original", "write", tokenID); err == nil {
		t.Fatal("co-owner reused another actor's key ID")
	} else if e, ok := err.(*domain.Error); !ok || e.Code != "conflict" {
		t.Fatal(err)
	}
	if _, err = store.Invitation(ctx, coOwner, invitationID); err != nil {
		t.Fatal("co-owner cannot read workspace invitation metadata", err)
	}
	if _, err = store.AccessToken(ctx, coOwner, tokenID); err == nil {
		t.Fatal("co-owner read another actor's key metadata")
	} else if e, ok := err.(*domain.Error); !ok || e.Code != "not_found" {
		t.Fatal(err)
	}
	// Expiry and loss of capacity never revive the request or require a fresh
	// quota admission merely to return the original metadata.
	if _, err = store.Pool.Exec(ctx, `UPDATE workspace_invitations SET expires_at=now()-interval '1 second' WHERE id=$1`, invitationID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE access_tokens SET expires_at=now()-interval '1 second' WHERE id=$1`, tokenID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE billing_subscriptions SET ends_at=now()-interval '1 second' WHERE workspace_id=$1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	replayedInvite := asRow(t, request(api, "POST", "/api/v1/invitations", inviteBody, cookie, csrf), 201)
	if replayedInvite["replayed"] != true || domain.DecodeRow(replayedInvite["invitation"])["status"] != "expired" || replayedInvite["token"] != nil {
		t.Fatal(replayedInvite)
	}
	replayedKey := asRow(t, request(api, "POST", "/api/v1/auth/tokens", tokenBody, cookie, csrf), 201)
	if replayedKey["replayed"] != true || replayedKey["token"] != nil {
		t.Fatal(replayedKey)
	}
	asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer"}, cookie, csrf), 400)
	asRow(t, request(api, "POST", "/api/v1/auth/tokens", domain.Row{"name": "new", "scope": "read"}, cookie, csrf), 400)
	audit := request(api, "GET", "/api/v1/workspace/audit", nil, cookie, "")
	asRow(t, audit, 200)
	for _, secret := range []string{domain.String(invite, "token"), domain.String(key, "token"), data.Hash(domain.String(invite, "token")), data.Hash(domain.String(key, "token"))} {
		if strings.Contains(audit.Body.String(), secret) {
			t.Fatal("management audit leaked a credential")
		}
	}
}

func TestUserManagementOpenAPIRecoveryAndRevisionContract(t *testing.T) {
	api := New(nil, nil)
	published := asRow(t, request(api, "GET", "/api/v1/openapi.json", nil, nil, ""), 200)
	publishedPaths := domain.DecodeRow(published["paths"])
	registered := map[string]bool{}
	if err := chi.Walk(api.Router, func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered[method+" "+path] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for path, writeMethod := range map[string]string{"/invitations/{invitationID}": "DELETE", "/auth/tokens/{tokenID}": "DELETE", "/members/{memberID}": "PATCH"} {
		item := domain.DecodeRow(publishedPaths[path])
		for _, method := range []string{"GET", writeMethod} {
			if !registered[method+" /api/v1"+path] {
				t.Fatal("user management method is absent from the actual server router", method, path)
			}
			op := domain.DecodeRow(item[strings.ToLower(method)])
			if domain.DecodeRow(op["responses"])["200"] == nil {
				t.Fatal("actual published document lost a recovery or existing write method", method, path)
			}
		}
	}
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	patch := paths["/members/{memberID}"].(domain.Row)["patch"].(domain.Row)["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
	if len(patch["required"].([]string)) != 1 || patch["required"].([]string)[0] != "expectedRevision" || patch["properties"].(domain.Row)["expectedRevision"].(domain.Row)["minimum"] != 1 {
		t.Fatal("member CAS revision is optional or nonpositive", patch)
	}
	for _, path := range []string{"/invitations", "/auth/tokens"} {
		op := paths[path].(domain.Row)["post"].(domain.Row)
		input := op["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
		if input["properties"].(domain.Row)["clientRequestId"].(domain.Row)["format"] != "uuid" {
			t.Fatal("missing request identity", path)
		}
		result := op["responses"].(domain.Row)["201"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
		branches := result["oneOf"].([]domain.Row)
		if len(branches) != 2 || branches[0]["properties"].(domain.Row)["token"] == nil || branches[1]["properties"].(domain.Row)["token"] != nil || branches[1]["additionalProperties"] != false {
			t.Fatal("replay schema permits a second secret", path)
		}
	}
	accept := paths["/invitations/accept"].(domain.Row)["post"].(domain.Row)["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
	modes := accept["properties"].(domain.Row)["accountMode"].(domain.Row)["enum"].([]string)
	if len(modes) != 2 || modes[0] != "existing" || modes[1] != "new" {
		t.Fatal("invitation account mode must be explicit", modes)
	}
	for _, field := range accept["required"].([]string) {
		if field == "accountMode" {
			t.Fatal("legacy invitation acceptance must remain compatible")
		}
	}
}

func TestInvitationAccountModesDoNotCreateOrReuseUnexpectedAccounts(t *testing.T) {
	api, store, owner, cookie, csrf := managementOwner(t)
	ctx := context.Background()
	existing, err := store.Register(ctx, "mode-existing", "existing-mode-password")
	if err != nil {
		t.Fatal(err)
	}
	counts := func(wantUsers, wantMemberships int) {
		t.Helper()
		var users, memberships int
		if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM memberships)`).Scan(&users, &memberships); err != nil || users != wantUsers || memberships != wantMemberships {
			t.Fatal("unexpected account or membership mutation", users, memberships, wantUsers, wantMemberships, err)
		}
	}
	makeInvite := func() domain.Row {
		t.Helper()
		return asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer"}, cookie, csrf), 201)
	}
	accept := func(invite domain.Row, name, password string, mode any, includeMode bool, status int) domain.Row {
		t.Helper()
		body := domain.Row{"token": invite["token"], "name": name, "password": password}
		if includeMode {
			body["accountMode"] = mode
		}
		return asRow(t, request(api, "POST", "/api/v1/invitations/accept", body, nil, ""), status)
	}
	invitation := makeInvite()
	counts(2, 2)
	for _, invalid := range []any{"", "auto", nil, true, 1} {
		accept(invitation, "mode-existing", "existing-mode-password", invalid, true, 400)
		counts(2, 2)
	}
	missing := accept(invitation, "misspelled-existing", "existing-mode-password", "existing", true, 401)
	wrong := accept(invitation, "mode-existing", "incorrect-mode-password", "existing", true, 401)
	if missing["code"] != "unauthenticated" || wrong["code"] != missing["code"] || wrong["message"] != missing["message"] {
		t.Fatal("existing mode disclosed account existence through its error", missing, wrong)
	}
	counts(2, 2)
	conflict := accept(invitation, "MODE-EXISTING", "existing-mode-password", "new", true, 409)
	if conflict["code"] != "conflict" || !strings.Contains(domain.String(conflict, "message"), "已有账号") {
		t.Fatal("new mode silently reused an existing account", conflict)
	}
	counts(2, 2)
	metadata := asRow(t, request(api, "GET", "/api/v1/invitations/"+domain.String(domain.DecodeRow(invitation["invitation"]), "id"), nil, cookie, ""), 200)
	if metadata["status"] != "active" || metadata["acceptedAt"] != nil {
		t.Fatal("rejected mode consumed invitation", metadata)
	}
	joined := accept(invitation, "MODE-EXISTING", "existing-mode-password", "existing", true, 201)
	if domain.DecodeRow(joined["user"])["id"] != existing.Principal.UserID || domain.DecodeRow(joined["workspace"])["id"] != owner.WorkspaceID {
		t.Fatal("existing mode changed identity or workspace", joined)
	}
	counts(2, 3)
	var failures int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM auth_login_failures WHERE name_key='mode-existing'`).Scan(&failures); err != nil || failures != 0 {
		t.Fatal("explicit existing mode did not clear successful login attempts", failures, err)
	}
	newAccount := accept(makeInvite(), "mode-new", "new-mode-password", "new", true, 201)
	if domain.DecodeRow(newAccount["user"])["id"] == existing.Principal.UserID {
		t.Fatal("new mode reused an existing identity")
	}
	counts(3, 4)
	// The optional mode does not change either branch of the historical API.
	accept(makeInvite(), "mode-legacy-new", "legacy-mode-password", nil, false, 201)
	counts(4, 5)
	legacy, err := store.Register(ctx, "mode-legacy-existing", "legacy-existing-password")
	if err != nil {
		t.Fatal(err)
	}
	legacyJoined := accept(makeInvite(), "mode-legacy-existing", "legacy-existing-password", nil, false, 201)
	if domain.DecodeRow(legacyJoined["user"])["id"] != legacy.Principal.UserID {
		t.Fatal("legacy auto mode no longer reuses authenticated accounts")
	}
	counts(5, 7)
	// Separate invitations racing to create the same new name cannot turn the
	// second request into an existing-account login or create another identity.
	firstInvite, secondInvite := makeInvite(), makeInvite()
	var wg sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, inv := range []domain.Row{firstInvite, secondInvite} {
		wg.Add(1)
		go func(inv domain.Row) {
			defer wg.Done()
			results <- request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inv["token"], "name": "mode-concurrent-new", "password": "concurrent-mode-password", "accountMode": "new"}, nil, "")
		}(inv)
	}
	wg.Wait()
	close(results)
	created, conflicted := 0, 0
	for result := range results {
		switch result.Code {
		case 201:
			created++
		case 409:
			if asRow(t, result, 409)["code"] != "conflict" {
				t.Fatal(result.Body.String())
			}
			conflicted++
		default:
			t.Fatal(result.Code, result.Body.String())
		}
	}
	if created != 1 || conflicted != 1 {
		t.Fatal("new account race did not preserve explicit mode", created, conflicted)
	}
	counts(6, 8)
}

func TestInvitationAcceptanceRechecksExpiryAfterIdentityLock(t *testing.T) {
	for _, tc := range []struct {
		name               string
		mode               string
		expireWhileWaiting bool
	}{
		{"new_account_expires", "new", true},
		{"existing_account_expires", "existing", true},
		{"existing_account_still_valid", "existing", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api, store, _, cookie, csrf := managementOwner(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			name, password := "identity-lock-joiner", "identity-lock-password"
			if tc.mode == "existing" {
				if _, err := store.Register(ctx, name, password); err != nil {
					t.Fatal(err)
				}
			}
			invitation := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, cookie, csrf), 201)
			invitationID := domain.String(domain.DecodeRow(invitation["invitation"]), "id")
			var beforeUsers, beforeMembers, beforeSessions, beforeAudit int
			if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM memberships),(SELECT count(*) FROM auth_sessions),(SELECT count(*) FROM workspace_audit)`).Scan(&beforeUsers, &beforeMembers, &beforeSessions, &beforeAudit); err != nil {
				t.Fatal(err)
			}
			blocker, err := store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer blocker.Rollback(context.Background())
			var blockerPID int32
			if err = blocker.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blockerPID); err != nil {
				t.Fatal(err)
			}
			if _, err = blocker.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(lower($1),812942))`, name); err != nil {
				t.Fatal(err)
			}
			if tc.expireWhileWaiting {
				// Ten seconds is only the initial admission window. Both subsequent
				// transitions synchronize on observed DB state, not a guessed sleep.
				if _, err = store.Pool.Exec(ctx, `UPDATE workspace_invitations SET expires_at=clock_timestamp()+interval '10 seconds' WHERE id=$1`, invitationID); err != nil {
					t.Fatal(err)
				}
			}
			body, err := json.Marshal(domain.Row{"token": invitation["token"], "name": name, "password": password, "accountMode": tc.mode})
			if err != nil {
				t.Fatal(err)
			}
			finished := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				r := httptest.NewRequest("POST", "/api/v1/invitations/accept", strings.NewReader(string(body))).WithContext(ctx)
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				api.ServeHTTP(w, r)
				finished <- w
			}()
			waitForDB := func(description, query string, args ...any) {
				t.Helper()
				ticker := time.NewTicker(10 * time.Millisecond)
				defer ticker.Stop()
				for {
					var ready bool
					if err := store.Pool.QueryRow(ctx, query, args...).Scan(&ready); err != nil {
						t.Fatal(description, err)
					}
					if ready {
						return
					}
					select {
					case response := <-finished:
						t.Fatalf("acceptance ended before %s: HTTP %d %s", description, response.Code, response.Body.String())
					case <-ctx.Done():
						t.Fatal(description, ctx.Err())
					case <-ticker.C:
					}
				}
			}
			waitForDB("the acceptance waiting on the held identity lock", `SELECT EXISTS(SELECT 1 FROM pg_locks waiting JOIN pg_locks held ON waiting.locktype=held.locktype AND waiting.database IS NOT DISTINCT FROM held.database AND waiting.classid=held.classid AND waiting.objid=held.objid AND waiting.objsubid=held.objsubid WHERE held.pid=$1 AND held.locktype='advisory' AND held.granted AND NOT waiting.granted)`, blockerPID)
			if tc.expireWhileWaiting {
				waitForDB("the original invitation expiry", `SELECT clock_timestamp()>expires_at FROM workspace_invitations WHERE id=$1`, invitationID)
			}
			var releasedAfter time.Time
			if err = store.Pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&releasedAfter); err != nil {
				t.Fatal(err)
			}
			if err = blocker.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			var response *httptest.ResponseRecorder
			select {
			case response = <-finished:
			case <-ctx.Done():
				t.Fatal("acceptance did not finish after the identity lock was released", ctx.Err())
			}
			var afterUsers, afterMembers, afterSessions, afterAudit int
			if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM memberships),(SELECT count(*) FROM auth_sessions),(SELECT count(*) FROM workspace_audit)`).Scan(&afterUsers, &afterMembers, &afterSessions, &afterAudit); err != nil {
				t.Fatal(err)
			}
			var acceptedAt *time.Time
			var acceptedBy *string
			if err = store.Pool.QueryRow(ctx, `SELECT accepted_at,accepted_by::text FROM workspace_invitations WHERE id=$1`, invitationID).Scan(&acceptedAt, &acceptedBy); err != nil {
				t.Fatal(err)
			}
			if tc.expireWhileWaiting {
				if response.Code != 409 || asRow(t, response, 409)["code"] != "invitation_expired" {
					t.Fatalf("expired invitation was admitted after the identity wait: HTTP %d; users %d->%d members %d->%d sessions %d->%d; acceptedAt=%v", response.Code, beforeUsers, afterUsers, beforeMembers, afterMembers, beforeSessions, afterSessions, acceptedAt)
				}
				if afterUsers != beforeUsers || afterMembers != beforeMembers || afterSessions != beforeSessions || afterAudit != beforeAudit || acceptedAt != nil || acceptedBy != nil || len(response.Result().Cookies()) != 0 {
					t.Fatal("expired acceptance retained account, membership, session, audit, invitation, or cookie changes", beforeUsers, afterUsers, beforeMembers, afterMembers, beforeSessions, afterSessions, beforeAudit, afterAudit, acceptedAt, acceptedBy)
				}
				var hits int
				if err = store.Pool.QueryRow(ctx, `SELECT hits FROM auth_login_failures WHERE name_key=lower($1)`, name).Scan(&hits); err != nil || hits != 1 {
					t.Fatal("rejected acceptance did not preserve its claimed attempt", hits, err)
				}
			} else {
				asRow(t, response, 201)
				if afterUsers != beforeUsers || afterMembers != beforeMembers+1 || afterSessions != beforeSessions+1 || afterAudit != beforeAudit+1 || acceptedAt == nil || acceptedBy == nil || acceptedAt.Before(releasedAfter) {
					t.Fatal("valid acceptance did not preserve identity or record its real consumption time", beforeUsers, afterUsers, beforeMembers, afterMembers, beforeSessions, afterSessions, beforeAudit, afterAudit, acceptedAt, releasedAfter)
				}
			}
		})
	}
}
