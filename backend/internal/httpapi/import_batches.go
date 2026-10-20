package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/uploads"
)

func (s *Server) registerImportBatches(r chi.Router) {
	r.Get("/import-batches", s.listImportBatches)
	r.Post("/import-batches", s.createImportBatch)
	r.Get("/import-batches/{batchID}", s.getImportBatch)
	r.Post("/import-batches/{batchID}/items/{itemID}/inspect", s.inspectImportItem)
	r.Post("/import-batches/{batchID}/items/{itemID}/decision", s.decideImportItem)
}
func (s *Server) listImportBatches(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Uploads.ListImportBatches(r.Context(), p, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, map[string]any{"items": v, "maxItems": uploads.MaxBatchItems})
}
func (s *Server) createImportBatch(w http.ResponseWriter, r *http.Request) {
	var in uploads.ImportBatchInput
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Uploads.CreateImportBatch(r.Context(), p, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) getImportBatch(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Uploads.GetImportBatch(r.Context(), p, chi.URLParam(r, "batchID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) inspectImportItem(w http.ResponseWriter, r *http.Request) {
	var in uploads.InspectImportInput
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Uploads.InspectImportItem(r.Context(), p, chi.URLParam(r, "batchID"), chi.URLParam(r, "itemID"), in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) decideImportItem(w http.ResponseWriter, r *http.Request) {
	var in uploads.DecideImportInput
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Uploads.DecideImportItem(r.Context(), p, chi.URLParam(r, "batchID"), chi.URLParam(r, "itemID"), in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
