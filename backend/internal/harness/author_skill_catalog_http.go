package harness

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

func (s *Service) authorSkillCatalogIdentity(r *http.Request, project string) (Scope, error) {
	ws, actor, e := s.access(r, project)
	if e != nil {
		return Scope{}, e
	}
	// Production injects this original-session verifier once. No new runtime or
	// provider client is created for catalog reads.
	if s.storyOutlineReauthenticate != nil {
		freshWS, freshActor, err := s.storyOutlineReauthenticate(r, false)
		if err != nil {
			return Scope{}, err
		}
		if freshWS != ws || freshActor != actor {
			return Scope{}, &RuntimeError{"AUTH_REVOKED", "当前账户或工作区已变化"}
		}
	}
	return Scope{WorkspaceID: ws, ProjectID: project, ActorID: actor}, nil
}

func (s *Service) authorSkillCatalogRoutes(router chi.Router) {
	read := func(exact bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			scope, e := s.authorSkillCatalogIdentity(r, q.Get("projectId"))
			if e != nil {
				writeError(w, e)
				return
			}
			var out any
			if exact {
				out, e = s.Repo.AuthorSkillVersion(r.Context(), scope, q.Get("skillId"), q.Get("version"))
			} else {
				limit := 0
				if q.Has("limit") {
					limit, e = strconv.Atoi(q.Get("limit"))
					if e != nil || limit < 1 {
						writeError(w, &RuntimeError{"SKILL_CATALOG_INVALID", "每页需要 1 至 50 项"})
						return
					}
				}
				out, e = s.Repo.AuthorSkillCatalog(r.Context(), scope, q.Get("skillId"), strings.TrimSpace(q.Get("q")), q.Get("cursor"), limit)
			}
			if e != nil {
				writeError(w, e)
				return
			}
			fresh, e := s.authorSkillCatalogIdentity(r, scope.ProjectID)
			if e != nil {
				writeError(w, e)
				return
			}
			if fresh.WorkspaceID != scope.WorkspaceID || fresh.ActorID != scope.ActorID {
				writeError(w, &RuntimeError{"AUTH_REVOKED", "当前账户或工作区已变化"})
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, out)
		}
	}
	router.Get("/skills/catalog", read(false))
	router.Get("/skills/version", read(true))
}
