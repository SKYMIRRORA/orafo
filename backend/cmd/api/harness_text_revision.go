package main

import (
	"net/http"
	"strings"

	"orafo/internal/data"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
)

func configureHarnessTextRevision(svc *harness.Service, store *data.Store) {
	svc.Repo.ConfigureTextRevisionStore(store)
	svc.SetTextRevisionReauthenticate(func(r *http.Request) (string, string, error) {
		original, ok := httpapi.Principal(r)
		session, hasSession := httpapi.Session(r)
		if !ok || !hasSession {
			return "", "", &harness.RuntimeError{Code: "UNAUTHORIZED", Message: "需要有效的原会话"}
		}
		fresh, err := store.Authenticate(r.Context(), session.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			return "", "", &harness.RuntimeError{Code: "UNAUTHORIZED", Message: "当前凭据已失效"}
		}
		p := fresh.Principal
		if p.UserID != original.UserID || p.WorkspaceID != original.WorkspaceID || p.Role != original.Role || p.TokenScope != original.TokenScope || !data.CanEdit(p) {
			return "", "", &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "当前账户、工作区或编辑权限已变化"}
		}
		return p.WorkspaceID, p.UserID, nil
	})
}
