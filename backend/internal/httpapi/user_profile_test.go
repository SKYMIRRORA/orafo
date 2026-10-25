package httpapi

import (
	"context"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestUserProfileHTTPIdentityCASAndRecovery(t *testing.T) {
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "原登录名称", "password": "profile-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	uid := domain.String(domain.DecodeRow(session["user"]), "id")
	wid := domain.String(domain.DecodeRow(session["workspace"]), "id")
	asRow(t, request(api, "GET", "/api/v1/auth/profile", nil, nil, ""), 401)
	response := request(api, "GET", "/api/v1/auth/profile", nil, cookie, "")
	initial := asRow(t, response, 200)
	if response.Header().Get("Cache-Control") != "no-store" || domain.String(initial, "displayName") != "原登录名称" || initial["revision"].(float64) != 0 {
		t.Fatal(initial)
	}
	body := domain.Row{"displayName": "新显示名称", "expectedRevision": 0}
	asRow(t, request(api, "PUT", "/api/v1/auth/profile", body, cookie, ""), 403)
	saved := asRow(t, request(api, "PUT", "/api/v1/auth/profile", body, cookie, csrf), 200)
	if domain.String(saved, "displayName") != "新显示名称" || domain.String(saved, "loginName") != "原登录名称" || saved["revision"].(float64) != 1 {
		t.Fatal(saved)
	}
	// A repeated first-save request conflicts instead of silently overwriting.
	asRow(t, request(api, "PUT", "/api/v1/auth/profile", body, cookie, csrf), 409)
	recovered := asRow(t, request(api, "GET", "/api/v1/auth/profile", nil, cookie, ""), 200)
	if domain.String(recovered, "userId") != uid || recovered["revision"].(float64) != 1 {
		t.Fatal(recovered)
	}
	for _, bad := range []domain.Row{{"displayName": "其他", "expectedRevision": 1, "userId": domain.ID()}, {"displayName": "其他"}, {"displayName": "\n", "expectedRevision": 1}} {
		asRow(t, request(api, "PUT", "/api/v1/auth/profile", bad, cookie, csrf), 400)
	}
	// Profile edits do not mutate login identity, permissions, or the password.
	asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "原登录名称", "password": "profile-test-password"}, nil, ""), 200)
	asRow(t, request(api, "POST", "/api/v1/auth/login", domain.Row{"name": "新显示名称", "password": "profile-test-password"}, nil, ""), 401)
	principal := data.Principal{UserID: uid, WorkspaceID: wid, Role: "owner", TokenScope: "write"}
	if _, e := store.UpdateUserProfile(context.Background(), principal, data.UserProfileInput{DisplayName: "token不应修改", ExpectedRevision: 1}); e == nil {
		t.Fatal("bearer profile write accepted")
	}
	for _, scope := range []string{"read", "write"} {
		token := "profile-test-token-" + scope
		if _, e := store.Pool.Exec(context.Background(), `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,$4,$5,$6,now()+interval '1 hour')`, domain.ID(), uid, wid, "profile test", data.Hash(token), scope); e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("PUT", "/api/v1/auth/profile", strings.NewReader(`{"displayName":"token不能修改","expectedRevision":1}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		asRow(t, rec, 403)
	}
	results := make(chan int, 2)
	for _, name := range []string{"并发甲", "并发乙"} {
		go func(name string) {
			results <- request(api, "PUT", "/api/v1/auth/profile", domain.Row{"displayName": name, "expectedRevision": 1}, cookie, csrf).Code
		}(name)
	}
	first, second := <-results, <-results
	if !((first == 200 && second == 409) || (first == 409 && second == 200)) {
		t.Fatal("CAS concurrent results", first, second)
	}
	if _, e := store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, uid, wid); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", "/api/v1/auth/profile", nil, cookie, ""), 401)
}
