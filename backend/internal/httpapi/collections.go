package httpapi

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strconv"
)

func (s *Server) registerCollections(r chi.Router) {
	s.registerAssetCollectionManagement(r)
	r.Get("/projects/{projectID}/collections", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.Collections(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/collections/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.CollectionCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/collections/{collectionID}/preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		revision, _ := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
		v, e := s.Store.CollectionPreview(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "collectionID"), revision, nil)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Post("/projects/{projectID}/collections/preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if !data.CanEdit(p) {
			fail(w, r, domain.E("forbidden", "只读会话可查看已保存集合"))
			return
		}
		var input struct {
			BranchID   string          `json:"branchId"`
			ID         string          `json:"id"`
			Revision   int64           `json:"revision"`
			Definition json.RawMessage `json:"definition"`
		}
		if e := decode(w, r, &input); e != nil {
			fail(w, r, e)
			return
		}
		def, e := domain.DecodeCollectionDefinition(input.Definition)
		if e != nil {
			fail(w, r, e)
			return
		}
		v, e := s.Store.CollectionPreview(r.Context(), p, chi.URLParam(r, "projectID"), input.BranchID, input.ID, input.Revision, &def)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
}
