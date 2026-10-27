package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"sync"
	"testing"
)

func TestInvitationsAndLiveMemberPermissions(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "工作室所有者", "password": "owner-local-password"}, nil, "")
	ownerSession := asRow(t, setup, 201)
	ownerCookie, ownerCSRF := setup.Result().Cookies()[0], domain.String(ownerSession, "csrfToken")
	owner := data.Principal{UserID: domain.String(domain.DecodeRow(ownerSession["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(ownerSession["workspace"]), "id"), Role: "owner"}
	if e := store.GrantTier(ctx, owner.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "成员权限作品", "kind": "blank"}, ownerCookie, ownerCSRF), 201)
	members := asRow(t, request(api, "GET", "/api/v1/members", nil, ownerCookie, ""), 200)
	ownerMember := domain.DecodeRow(members["items"].([]any)[0])
	asRow(t, request(api, "PATCH", "/api/v1/members/"+domain.String(ownerMember, "id"), domain.Row{"disabled": true, "expectedRevision": 1}, ownerCookie, ownerCSRF), 409)
	invite := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 72}, ownerCookie, ownerCSRF), 201)
	token := domain.String(invite, "token")
	invitationID := domain.String(domain.DecodeRow(invite["invitation"]), "id")
	if !strings.HasPrefix(domain.String(invite, "acceptUrl"), "/invite#token=") {
		t.Fatal("invitation token should be in link fragment")
	}
	var storedHash string
	store.Pool.QueryRow(ctx, "SELECT token_hash FROM workspace_invitations WHERE id=$1", invitationID).Scan(&storedHash)
	if storedHash != data.Hash(token) || storedHash == token {
		t.Fatal("invitation token stored in plaintext")
	}
	inspect := asRow(t, request(api, "GET", "/api/v1/invitations/inspect?token="+token, nil, nil, ""), 200)
	if len(inspect) != 4 || inspect["status"] != "active" {
		t.Fatal("public invite leaks unnecessary identity", inspect)
	}
	accept := request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": token, "name": "受邀创作者", "password": "creator-local-password"}, nil, "")
	joined := asRow(t, accept, 201)
	memberCookie, memberCSRF := accept.Result().Cookies()[0], domain.String(joined, "csrfToken")
	uid := domain.String(domain.DecodeRow(joined["user"]), "id")
	if joined["role"] != "viewer" {
		t.Fatal("invitation role not reflected in session")
	}
	asRow(t, request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": token, "name": "重复接收", "password": "replay-local-password"}, nil, ""), 409)
	asRow(t, request(api, "GET", "/api/v1/projects/"+domain.String(project, "id"), nil, memberCookie, ""), 200)
	command := func(kind string, payload domain.Row, expected map[string]int64) domain.Row {
		return domain.Row{"commandId": domain.ID(), "type": kind, "schemaVersion": 1, "workspaceId": owner.WorkspaceID, "projectId": project["id"], "branchId": project["branchId"], "actor": domain.Row{"id": uid, "kind": "user"}, "scope": domain.Row{"entityIds": []string{}}, "expectedRevisions": expected, "payload": payload, "correlationId": domain.ID()}
	}
	commandsPath := "/api/v1/projects/" + domain.String(project, "id") + "/commands"
	asRow(t, request(api, "POST", commandsPath, command("comment.create", domain.Row{"text": "viewer cannot comment"}, nil), memberCookie, memberCSRF), 403)
	asRow(t, request(api, "POST", commandsPath, command("entity.create", domain.Row{"type": "note", "title": "viewer cannot create"}, nil), memberCookie, memberCSRF), 403)
	var membershipID string
	store.Pool.QueryRow(ctx, "SELECT id FROM memberships WHERE workspace_id=$1 AND user_id=$2", owner.WorkspaceID, uid).Scan(&membershipID)
	asRow(t, request(api, "PATCH", "/api/v1/members/"+membershipID, domain.Row{"role": "owner", "expectedRevision": 1}, memberCookie, memberCSRF), 403)
	asRow(t, request(api, "PATCH", "/api/v1/members/"+membershipID, domain.Row{"role": "reviewer", "expectedRevision": 1}, ownerCookie, ownerCSRF), 200)
	changedSession := asRow(t, request(api, "GET", "/api/v1/auth/session", nil, memberCookie, ""), 200)
	if changedSession["role"] != "reviewer" || domain.DecodeRow(changedSession["workspace"])["role"] != "reviewer" {
		t.Fatal("old cookie retained stale role")
	}
	asRow(t, request(api, "POST", commandsPath, command("comment.create", domain.Row{"text": "审核人实际评论"}, nil), memberCookie, memberCSRF), 200)
	asRow(t, request(api, "POST", commandsPath, command("entity.create", domain.Row{"type": "note", "title": "reviewer cannot create"}, nil), memberCookie, memberCSRF), 403)
	asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "reviewer cannot create project", "kind": "blank"}, memberCookie, memberCSRF), 403)
	ownerCommand := command("review.openRound", domain.Row{"title": "指定审核", "reviewerIds": []string{uid}}, nil)
	ownerCommand["actor"] = domain.Row{"kind": "user", "id": owner.UserID}
	roundResult := asRow(t, request(api, "POST", commandsPath, ownerCommand, ownerCookie, ownerCSRF), 200)
	roundID := ""
	for _, v := range roundResult["changes"].([]any) {
		r := domain.DecodeRow(v)
		if r["resourceType"] == "review" {
			roundID = domain.String(r, "resourceId")
		}
	}
	asRow(t, request(api, "POST", commandsPath, command("review.decide", domain.Row{"roundId": roundID, "decision": "approved"}, map[string]int64{roundID: 1}), memberCookie, memberCSRF), 200)
	// Ownership transfer is unsupported. A pre-existing key must nevertheless use
	// the current ordinary role and be revoked when that member is disabled.
	asRow(t, request(api, "PATCH", "/api/v1/members/"+membershipID, domain.Row{"role": "owner", "expectedRevision": 2}, ownerCookie, ownerCSRF), 400)
	apiToken := domain.Row{"token": strings.Repeat("a", 43)}
	if _, e := store.Pool.Exec(ctx, `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,'existing key',$4,'write',now()+interval '1 day')`, domain.ID(), uid, owner.WorkspaceID, data.Hash(domain.String(apiToken, "token"))); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "PATCH", "/api/v1/members/"+membershipID, domain.Row{"role": "editor", "expectedRevision": 2}, ownerCookie, ownerCSRF), 200)
	bearerGet := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+domain.String(apiToken, "token"))
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		return w
	}
	if asRow(t, bearerGet("/api/v1/auth/session"), 200)["role"] != "editor" {
		t.Fatal("API token retained former owner role")
	}
	asRow(t, request(api, "PATCH", "/api/v1/members/"+membershipID, domain.Row{"disabled": true, "expectedRevision": 3}, ownerCookie, ownerCSRF), 200)
	asRow(t, request(api, "GET", "/api/v1/auth/session", nil, memberCookie, ""), 401)
	asRow(t, bearerGet("/api/v1/projects"), 401)
	stale := data.Principal{UserID: uid, WorkspaceID: owner.WorkspaceID, Role: "owner"}
	if store.CheckProject(ctx, stale, domain.String(project, "id")) == nil {
		t.Fatal("stale principal bypassed disabled membership")
	}
	asRow(t, request(api, "PATCH", "/api/v1/members/"+membershipID, domain.Row{"disabled": false, "expectedRevision": 4}, ownerCookie, ownerCSRF), 200)
	asRow(t, request(api, "GET", "/api/v1/auth/session", nil, memberCookie, ""), 401)
	asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "受邀创作者", "password": "creator-local-password"}, nil, ""), 200)
	audit := request(api, "GET", "/api/v1/workspace/audit", nil, ownerCookie, "")
	asRow(t, audit, 200)
	if strings.Contains(audit.Body.String(), token) || strings.Contains(audit.Body.String(), storedHash) {
		t.Fatal("invitation credential leaked into audit")
	}
	// A token confined to read cannot issue a new write token or invite.
	readToken, e := store.IssueToken(ctx, owner, "read only", "read")
	if e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", "/api/v1/auth/tokens", strings.NewReader(`{"name":"escalation","scope":"write"}`))
	req.Header.Set("Authorization", "Bearer "+domain.String(readToken, "token"))
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	asRow(t, w, 403)
}

func TestInvitationExpiryRevocationConcurrencyAndWorkspaceIsolation(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "邀请所有者", "password": "invitation-owner-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(session, "csrfToken")
	owner := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	if e := store.GrantTier(ctx, owner.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	makeInvite := func() domain.Row {
		t.Helper()
		return asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "editor", "expiresInHours": 1}, cookie, csrf), 201)
	}
	revoked := makeInvite()
	revokedID := domain.String(domain.DecodeRow(revoked["invitation"]), "id")
	asRow(t, request(api, "DELETE", "/api/v1/invitations/"+revokedID, nil, cookie, csrf), 200)
	asRow(t, request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": revoked["token"], "name": "拒绝撤销邀请", "password": "invitation-test-password"}, nil, ""), 409)
	expired := makeInvite()
	expiredID := domain.String(domain.DecodeRow(expired["invitation"]), "id")
	store.Pool.Exec(ctx, "UPDATE workspace_invitations SET expires_at=now()-interval '1 second' WHERE id=$1", expiredID)
	asRow(t, request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": expired["token"], "name": "拒绝过期邀请", "password": "invitation-test-password"}, nil, ""), 409)
	var users int
	store.Pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&users)
	if users != 1 {
		t.Fatal("failed invitation created user")
	}
	concurrent := makeInvite()
	var wg sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, name := range []string{"同时接收甲", "同时接收乙"} {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			results <- request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": concurrent["token"], "name": name, "password": "invitation-test-password"}, nil, "")
		}(name)
	}
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	var memberSession domain.Row
	for result := range results {
		if result.Code == 201 {
			successes++
			memberSession = asRow(t, result, 201)
		} else if result.Code == 409 {
			conflicts++
		} else {
			t.Fatal(result.Code, result.Body.String())
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatal("one-use invite admitted multiple users")
	}
	joinedUser := domain.DecodeRow(memberSession["user"])
	workspaceB := domain.ID()
	store.Pool.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'另一个工作区')", workspaceB)
	store.Pool.Exec(ctx, "INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')", domain.ID(), workspaceB, owner.UserID)
	otherOwner := owner
	otherOwner.WorkspaceID = workspaceB
	if e := store.GrantTier(ctx, workspaceB, "yuhua"); e != nil {
		t.Fatal(e)
	}
	inviteB, e := store.CreateInvitation(ctx, otherOwner, "reviewer", 1)
	if e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "DELETE", "/api/v1/invitations/"+domain.String(domain.DecodeRow(inviteB["invitation"]), "id"), nil, cookie, csrf), 404)
	asRow(t, request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inviteB["token"], "name": joinedUser["name"], "password": "incorrect-password"}, nil, ""), 401)
	joinedB := request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inviteB["token"], "name": joinedUser["name"], "password": "invitation-test-password"}, nil, "")
	resultB := asRow(t, joinedB, 201)
	if domain.DecodeRow(resultB["user"])["id"] != joinedUser["id"] || domain.DecodeRow(resultB["workspace"])["id"] != workspaceB {
		t.Fatal("existing account identity not reused")
	}
	var membershipB string
	store.Pool.QueryRow(ctx, "SELECT id FROM memberships WHERE workspace_id=$1 AND user_id=$2", workspaceB, joinedUser["id"]).Scan(&membershipB)
	asRow(t, request(api, "PATCH", "/api/v1/members/"+membershipB, domain.Row{"role": "owner", "expectedRevision": 1}, cookie, csrf), 404)
	asRow(t, request(api, "POST", "/api/v1/workspaces/"+workspaceB+"/switch", nil, cookie, csrf), 200)
	asRow(t, request(api, "POST", "/api/v1/workspaces/"+domain.ID()+"/switch", nil, cookie, csrf), 404)
	// Existing multiple-owner data remains valid. Two owners cannot concurrently
	// disable themselves and remove the last active owner.
	var firstID, secondID string
	store.Pool.QueryRow(ctx, "SELECT id FROM memberships WHERE workspace_id=$1 AND user_id=$2", owner.WorkspaceID, owner.UserID).Scan(&firstID)
	store.Pool.QueryRow(ctx, "SELECT id FROM memberships WHERE workspace_id=$1 AND user_id=$2", owner.WorkspaceID, joinedUser["id"]).Scan(&secondID)
	if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE id=$1`, secondID); e != nil {
		t.Fatal(e)
	}
	second := data.Principal{UserID: domain.String(joinedUser, "id"), WorkspaceID: owner.WorkspaceID, Role: "owner"}
	out := make(chan error, 2)
	for _, item := range []struct {
		p  data.Principal
		id string
	}{{owner, firstID}, {second, secondID}} {
		wg.Add(1)
		go func(p data.Principal, id string) {
			defer wg.Done()
			_, err := store.UpdateMember(ctx, p, id, domain.Row{"disabled": true, "expectedRevision": 1})
			out <- err
		}(item.p, item.id)
	}
	wg.Wait()
	close(out)
	successful := 0
	for err := range out {
		if err == nil {
			successful++
		}
	}
	var ownerCount int
	store.Pool.QueryRow(ctx, "SELECT count(*) FROM memberships WHERE workspace_id=$1 AND role='owner' AND disabled_at IS NULL", owner.WorkspaceID).Scan(&ownerCount)
	if successful != 1 || ownerCount != 1 {
		t.Fatal("concurrent demotion removed every owner")
	}
	var auditCount int
	store.Pool.QueryRow(ctx, "SELECT count(*) FROM workspace_audit").Scan(&auditCount)
	if auditCount < 8 {
		t.Fatal("member changes lack durable audit")
	}
	// Ensure public inspect is exactly a small safe object, not serialized table data.
	inspected := request(api, "GET", "/api/v1/invitations/inspect?token="+domain.String(expired, "token"), nil, nil, "")
	var public map[string]any
	json.Unmarshal(inspected.Body.Bytes(), &public)
	if len(public) != 4 || public["status"] != "expired" {
		t.Fatal(public)
	}
}
