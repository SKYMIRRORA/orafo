package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
)

func (s *Server) registerEntityDetails(r chi.Router) {
	r.Get("/projects/{projectID}/entity-details/{entityID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.EntityDetails(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "entityID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Post("/projects/{projectID}/entity-details/{entityID}/binding-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var req data.DetailBindingRequest
		if e := decode(w, r, &req); e != nil {
			fail(w, r, e)
			return
		}
		v, e := s.Store.PreviewEntityDetailBindings(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "entityID"), req)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/entity-detail-commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.EntityDetailCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
}
