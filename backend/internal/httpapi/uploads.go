package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/uploads"
	"strconv"
	"time"
)

func (s *Server) registerUploads(r chi.Router) {
	s.registerImportBatches(r)
	r.Get("/uploads/history", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Uploads.History(r.Context(), p, r.URL.Query().Get("projectId"), r.URL.Query().Get("before"), r.URL.Query().Get("scope"), r.URL.Query().Get("q"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/uploads", s.listUploads)
	r.Post("/uploads", s.createUpload)
	r.Get("/uploads/{uploadID}", s.getUpload)
	r.Put("/uploads/{uploadID}/parts/{part}", s.putUploadPart)
	r.Post("/uploads/{uploadID}/complete", s.completeUpload)
	r.Post("/uploads/{uploadID}/cancel", s.cancelUpload)
}
func (s *Server) listUploads(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Uploads.List(r.Context(), p, r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) createUpload(w http.ResponseWriter, r *http.Request) {
	var in uploads.Input
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Uploads.Create(r.Context(), p, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) getUpload(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Uploads.Get(r.Context(), p, chi.URLParam(r, "uploadID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) putUploadPart(w http.ResponseWriter, r *http.Request) {
	part, e := strconv.Atoi(chi.URLParam(r, "part"))
	if e != nil {
		fail(w, r, domain.E("invalid_argument", "分片序号无效"))
		return
	}
	p, _ := Principal(r)
	r.Body = http.MaxBytesReader(w, r.Body, uploads.ChunkSize+1)
	v, e := s.Uploads.Put(r.Context(), p, chi.URLParam(r, "uploadID"), part, r.URL.Query().Get("sha256"), r.Body)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) completeUpload(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
	defer cancel()
	v, e := s.Uploads.Complete(ctx, p, chi.URLParam(r, "uploadID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) cancelUpload(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Uploads.Cancel(r.Context(), p, chi.URLParam(r, "uploadID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
