package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) registerEntityRevisions(r chi.Router) {
	r.Get("/projects/{projectID}/entities/{entityID}/revisions", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.ListEntityRevisions(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "entityID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, domain.Row{"revisions": v})
	})
	r.Get("/projects/{projectID}/entities/{entityID}/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		rev, e := strconv.ParseInt(chi.URLParam(r, "revision"), 10, 64)
		if e != nil || rev < 1 {
			fail(w, r, domain.E("invalid_argument", "修订号无效"))
			return
		}
		v, e := s.Store.EntityRevision(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "entityID"), rev)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, v)
	})
}
