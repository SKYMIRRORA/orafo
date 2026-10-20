package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerAssetOrganization(r chi.Router) {
	r.Get("/projects/{projectID}/asset-metadata", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.AssetMetadata(r.Context(), p, chi.URLParam(r, "projectID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Post("/projects/{projectID}/asset-organization/preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.AssetOrganizationInput
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		v, e := s.Store.AssetOrganizationPreview(r.Context(), p, chi.URLParam(r, "projectID"), in)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/asset-organization/batches", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.AssetOrganizationHistory(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("cursor"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/asset-organization/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.AssetOrganizationReceipt(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Post("/projects/{projectID}/asset-organization/batches/{commandID}/undo-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in struct {
			BranchID string `json:"branchId"`
		}
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		v, e := s.Store.AssetOrganizationUndoPreview(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
}
