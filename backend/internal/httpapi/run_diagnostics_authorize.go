package httpapi

import (
	"crypto/subtle"
	"errors"
	"net/http"

	"orafo/internal/domain"
	"orafo/internal/harness"
)

// AuthorizeRunDiagnostics re-reads the original browser cookie on each call.
// The developer allowlist belongs to this Server's startup configuration; this
// does not claim hot configuration revocation. No Repo transaction is held here.
func (s *Server) AuthorizeRunDiagnostics(r *http.Request) error {
	denied := func() error {
		return &harness.RuntimeError{Code: "RUN_DIAGNOSTICS_DEVELOPER_REQUIRED", Message: "原任务诊断需要当前同账号、同工作室的开发者浏览器会话。"}
	}
	ss, ok := Session(r)
	if s == nil || s.Store == nil || !ok || !ss.Developer || ss.Principal.TokenScope != "" || r.Header.Get("Authorization") != "" {
		return denied()
	}
	cookie, err := r.Cookie("orafo_session")
	if err != nil || cookie.Value == "" || ss.Token == "" || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(ss.Token)) != 1 {
		return denied()
	}
	current, err := s.Store.Authenticate(r.Context(), cookie.Value, false)
	if err != nil {
		var absent *domain.Error
		if errors.As(err, &absent) && absent.Code == "unauthenticated" {
			return denied()
		}
		return err
	}
	current = s.projectSession(current, false)
	if !current.Developer || current.Principal.TokenScope != "" || current.Principal.UserID != ss.Principal.UserID || current.Principal.WorkspaceID != ss.Principal.WorkspaceID || !expectedPrincipalMatches(r, current.Principal) {
		return denied()
	}
	return nil
}
