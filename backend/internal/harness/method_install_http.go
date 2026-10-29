package harness

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

func sameMethodRunRequest(old Run, in CreateRunRequest) bool {
	if old.Method == nil {
		return in.MethodSelection == nil
	}
	s := in.MethodSelection
	return s != nil && old.Method.InstallID == s.InstallID && old.Method.InstallRevision == s.ExpectedRevision && old.Method.DependencyLockID == s.DependencyLockID
}
func (s *Service) methodInstallRoutes(router chi.Router) {
	router.Get("/method-installs/legacy-runs", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.MethodLegacyPage(r.Context(), Scope{WorkspaceID: ws, ProjectID: project, ActorID: actor}, r.URL.Query().Get("skillId"), r.URL.Query().Get("cursor"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/method-installs/sources", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.MethodSourcePage(r.Context(), Scope{WorkspaceID: ws, ProjectID: project, ActorID: actor}, r.URL.Query().Get("skillId"), r.URL.Query().Get("cursor"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/method-installs/legacy/{runID}", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.MethodLegacyPreview(r.Context(), Scope{WorkspaceID: ws, ProjectID: project, ActorID: actor}, chi.URLParam(r, "runID"), s.Gateway)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Post("/method-installs/legacy-bindings", func(w http.ResponseWriter, r *http.Request) {
		var c MethodLegacyCommand
		if e := decodeJSON(w, r, &c); e != nil {
			writeError(w, e)
			return
		}
		ws, actor, e := s.access(r, c.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.BindLegacyMethod(r.Context(), Scope{WorkspaceID: ws, ProjectID: c.ProjectID, ActorID: actor}, c, s.Gateway)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Get("/method-installs", func(w http.ResponseWriter, r *http.Request) {
		project := r.URL.Query().Get("projectId")
		ws, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		items, next, e := s.Repo.MethodInstallPage(r.Context(), Scope{WorkspaceID: ws, ProjectID: project, ActorID: actor}, s.Gateway, r.URL.Query().Get("cursor"), r.URL.Query().Get("skillId"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, map[string]any{"installs": items, "nextCursor": next})
	})
	router.Get("/method-installs/preview", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		project := q.Get("projectId")
		ws, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		preview, e := s.Repo.MethodInstallPreview(r.Context(), Scope{WorkspaceID: ws, ProjectID: project, ActorID: actor}, q.Get("kind"), q.Get("installId"), q.Get("targetRef"), s.Gateway)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, preview)
	})
	router.Get("/method-installs/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		project := r.URL.Query().Get("projectId")
		ws, actor, e := s.access(r, project)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.MethodInstallReceipt(r.Context(), Scope{WorkspaceID: ws, ProjectID: project, ActorID: actor}, chi.URLParam(r, "commandID"))
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
	router.Post("/method-installs/commands", func(w http.ResponseWriter, r *http.Request) {
		var c MethodInstallCommand
		if e := decodeJSON(w, r, &c); e != nil {
			writeError(w, e)
			return
		}
		ws, actor, e := s.access(r, c.ProjectID)
		if e != nil {
			writeError(w, e)
			return
		}
		out, e := s.Repo.ExecuteMethodInstall(r.Context(), Scope{WorkspaceID: ws, ProjectID: c.ProjectID, ActorID: actor}, c, s.Gateway)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 200, out)
	})
}
