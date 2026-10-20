package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

func (s *Server) registerBrief(r chi.Router) {
	r.Get("/projects/{projectID}/brief-context", s.briefContext)
}
func (s *Server) briefContext(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.BriefContext(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
