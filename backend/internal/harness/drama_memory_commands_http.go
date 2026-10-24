package harness

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
)

func (s *Service) dramaMemoryCommandRoutes(router chi.Router) {
	scopeFor := func(r *http.Request, project, branch string) (Scope, error) {
		ws, actor, e := s.access(r, project)
		return Scope{WorkspaceID: ws, ProjectID: project, BranchID: branch, ActorID: actor}, e
	}
	router.Get("/memories", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		scope, e := scopeFor(r, q.Get("projectId"), q.Get("branchId"))
		if e != nil {
			writeDramaError(w, e)
			return
		}
		limit := 50
		if q.Get("limit") != "" {
			limit, e = strconv.Atoi(q.Get("limit"))
			if e != nil {
				writeDramaError(w, memoryInvalid("分页条数无效"))
				return
			}
		}
		out, e := s.Repo.DramaMemories(r.Context(), scope, q.Get("targetObjectId"), q.Get("after"), limit)
		if e != nil {
			writeDramaError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, out)
	})
	router.Post("/memory-commands", func(w http.ResponseWriter, r *http.Request) {
		var in DramaMemoryCommandRequest
		if e := decodeDramaHTTP(w, r, &in); e != nil {
			writeDramaError(w, e)
			return
		}
		scope, e := scopeFor(r, in.ProjectID, in.BranchID)
		if e != nil {
			writeDramaError(w, e)
			return
		}
		out, e := s.Repo.ExecuteDramaMemoryCommand(r.Context(), scope, in)
		if e != nil {
			writeDramaError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, out)
	})
	router.Get("/memory-commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		scope, e := scopeFor(r, q.Get("projectId"), q.Get("branchId"))
		if e != nil {
			writeDramaError(w, e)
			return
		}
		out, e := s.Repo.DramaMemoryCommand(r.Context(), scope, q.Get("targetObjectId"), chi.URLParam(r, "commandID"))
		if e != nil {
			writeDramaError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, out)
	})
}
