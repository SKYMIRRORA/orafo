package httpapi

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// Developer access is an operator-managed user allowlist, independent of
// workspace ownership, complimentary billing plans and browser preferences.
func parseDeveloperUserIDs(value string) map[string]bool {
	ids := map[string]bool{}
	for _, part := range strings.Split(value, ",") {
		id, err := uuid.Parse(strings.TrimSpace(part))
		if err == nil && id != uuid.Nil {
			ids[id.String()] = true
		}
	}
	return ids
}

func (s *Server) projectSession(ss data.Session, bearer bool) data.Session {
	ss.Developer = !bearer && ss.Principal.UserID != "" && s.developerUserIDs[ss.Principal.UserID]
	return ss
}

func developerOnlyPath(path string) bool {
	if path == "/api/v1/developer/console/observations" {
		return true
	}
	return path == "/api/v1/council" || strings.HasPrefix(path, "/api/v1/council/") || path == "/api/v1/developer/creative-team" || strings.HasPrefix(path, "/api/v1/developer/creative-team/") || path == "/api/v1/developer/models" || strings.HasPrefix(path, "/api/v1/developer/models/")
}

// This runs after authenticate has projected the current server-side allowlist.
// Council's existing owner and workspace checks still run inside its handlers.
func (s *Server) developerOnlyRoutes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if developerOnlyPath(r.URL.Path) {
			ss, ok := Session(r)
			if !ok || !ss.Developer {
				fail(w, r, domain.E("forbidden", "此功能仅开发者可访问"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
