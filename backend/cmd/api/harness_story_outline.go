package main

import (
	"errors"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
	"strings"
)

func configureHarnessStoryOutline(svc *harness.Service, store *data.Store) data.StoryOutlineProposalResolver {
	svc.Repo.ConfigureStoryOutlineStore()
	svc.SetStoryOutlineReauthenticate(func(r *http.Request, edit bool) (string, string, error) {
		original, ok := httpapi.Principal(r)
		session, hasSession := httpapi.Session(r)
		if !ok || !hasSession {
			return "", "", &harness.RuntimeError{Code: "UNAUTHORIZED", Message: "需要有效的原会话"}
		}
		fresh, err := store.Authenticate(r.Context(), session.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			var denied *domain.Error
			if errors.As(err, &denied) && denied.Code == "unauthenticated" {
				return "", "", &harness.RuntimeError{Code: "UNAUTHORIZED", Message: "当前凭据已失效"}
			}
			return "", "", &harness.RuntimeError{Code: "AUTH_UNAVAILABLE", Message: "当前凭据暂不可核验；保留原身份稍后查询"}
		}
		p := fresh.Principal
		if p.UserID != original.UserID || p.WorkspaceID != original.WorkspaceID || p.Role != original.Role || p.TokenScope != original.TokenScope || (edit && !data.CanEdit(p)) {
			return "", "", &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "当前账户、工作区或所需权限已变化"}
		}
		return p.WorkspaceID, p.UserID, nil
	})
	return svc.Repo.ResolveStoryOutlineProposal
}
