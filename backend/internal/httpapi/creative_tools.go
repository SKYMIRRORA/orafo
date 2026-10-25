package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) registerCreativeTools(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Post("/creative-tools/projects", s.prepareCreativeTool)
		r.Get("/creative-tools/projects/{operationID}", s.readCreativeToolReceipt)
	})
}

func (s *Server) prepareCreativeTool(w http.ResponseWriter, r *http.Request) {
	var in domain.CreativeToolRequest
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	out, e := s.Store.PrepareCreativeTool(r.Context(), p, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, http.StatusOK, out)
}

func (s *Server) readCreativeToolReceipt(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	out, e := s.Store.CreativeToolReceipt(r.Context(), p, chi.URLParam(r, "operationID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, http.StatusOK, out)
}
