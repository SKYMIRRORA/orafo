package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

func (s *Server) registerStoryState(r chi.Router) {
	r.Get("/projects/{projectID}/scripts/{scriptID}/story-state", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.StoryState(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "scriptID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}
