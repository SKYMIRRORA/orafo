package harness

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

func (s *Service) skillAuthoringOperationIdentity(r *http.Request, c SkillAuthoringOperation, write bool) (Scope, error) {
	scope, e := s.authorSkillCatalogIdentity(r, c.ProjectID)
	if e != nil {
		return scope, e
	}
	if write && s.storyOutlineReauthenticate != nil {
		ws, actor, e := s.storyOutlineReauthenticate(r, true)
		if e != nil {
			return scope, e
		}
		if ws != scope.WorkspaceID || actor != scope.ActorID {
			return scope, skillAuthorError("AUTH_REVOKED", "当前作者身份已变化")
		}
	}
	if c.WorkspaceID != "" && (c.WorkspaceID != scope.WorkspaceID || c.ActorID != scope.ActorID) {
		return scope, skillAuthorError("SKILL_AUTHOR_SCOPE_CONFLICT", "操作不属于当前作者范围")
	}
	if write && c.Copy != nil && c.Copy.Source.Namespace == "project" {
		ws, actor, e := s.access(r, c.Copy.Source.ProjectID)
		if e != nil {
			return scope, e
		}
		if ws != scope.WorkspaceID || actor != scope.ActorID {
			return scope, skillAuthorError("SKILL_AUTHOR_SCOPE_CONFLICT", "复用源不属于当前作者可读范围")
		}
	}
	return scope, nil
}
func (s *Service) skillAuthoringOperationRoutes(router chi.Router) {
	router.Get("/skill-authoring/source", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		scope, e := s.skillAuthoringOperationIdentity(r, SkillAuthoringOperation{ProjectID: q.Get("projectId")}, false)
		if e != nil {
			writeError(w, e)
			return
		}
		if q.Get("namespace") == "project" {
			ws, actor, e := s.access(r, q.Get("sourceProjectId"))
			if e != nil {
				writeError(w, e)
				return
			}
			if ws != scope.WorkspaceID || actor != scope.ActorID {
				writeError(w, skillAuthorError("SKILL_AUTHOR_SCOPE_CONFLICT", "原方法来源不可读"))
				return
			}
		}
		out, e := s.Repo.SkillAuthoringSource(r.Context(), scope, q.Get("namespace"), q.Get("sourceProjectId"), q.Get("skillId"), q.Get("version"))
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, out)
	})
	router.Post("/skill-authoring/preview", func(w http.ResponseWriter, r *http.Request) {
		var c SkillAuthoringOperation
		if e := decodeJSON(w, r, &c); e != nil {
			writeError(w, e)
			return
		}
		scope, e := s.skillAuthoringOperationIdentity(r, c, true)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.PreviewSkillAuthoringOperation(r.Context(), scope, c, s.Gateway)
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, out)
	})
	router.Post("/skill-authoring/operations", func(w http.ResponseWriter, r *http.Request) {
		var c SkillAuthoringOperation
		if e := decodeJSON(w, r, &c); e != nil {
			writeError(w, e)
			return
		}
		scope, e := s.skillAuthoringOperationIdentity(r, c, true)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.ExecuteSkillAuthoringOperation(r.Context(), scope, c, s.Gateway)
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, out)
	})
	router.Get("/skill-authoring/operations/{operationID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.skillAuthoringOperationIdentity(r, SkillAuthoringOperation{ProjectID: r.URL.Query().Get("projectId")}, false)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.SkillAuthoringOperationReceipt(r.Context(), scope, chi.URLParam(r, "operationID"))
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, out)
	})
	router.Get("/skill-authoring/operations", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.skillAuthoringOperationIdentity(r, SkillAuthoringOperation{ProjectID: r.URL.Query().Get("projectId")}, false)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.SkillAuthoringOperationPage(r.Context(), scope, r.URL.Query().Get("cursor"))
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, out)
	})
}
