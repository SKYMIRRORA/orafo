package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerFilm(r chi.Router) {
	r.Post("/projects/{projectID}/film/step-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.FilmStepRequestV1
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewFilmStep(r.Context(), p, chi.URLParam(r, "projectID"), in)
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/film/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.FilmStepCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "commandID"))
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/scripts/{scriptID}/film-context", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.FilmContext(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "scriptID"))
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}
