package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

func (s *Server) registerAssetCollectionManagement(r chi.Router) {
	r.Get("/projects/{projectID}/collections/{collectionID}/history", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.AssetCollectionHistory(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "collectionID"), r.URL.Query().Get("cursor"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/collections/{collectionID}/undo-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.AssetCollectionUndoPreview(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "collectionID"), r.URL.Query().Get("commandId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
}
