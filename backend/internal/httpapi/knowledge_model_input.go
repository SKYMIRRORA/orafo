package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
)

// Routes inherit ordinary authenticated/CSRF middleware; Store rechecks current
// owner/editor membership for both mutation and original-ID recovery.
func (s *Server) registerKnowledgeModelInput(r chi.Router) {
	r.Post("/knowledge/memes/{id}/model-input/commands", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		var in data.KnowledgeModelInputCommand
		if !knowledgeDecode(w, r, &in, "commandId", "action", "expectedRevision", "expectedPermissionRevision") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.KnowledgeModelInputCommand(r.Context(), p, chi.URLParam(r, "id"), in)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, out)
	})
	r.Get("/knowledge/memes/{id}/model-input/commands/{commandId}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		p, _ := Principal(r)
		out, e := s.Store.KnowledgeModelInputCommandReceipt(r.Context(), p, chi.URLParam(r, "id"), chi.URLParam(r, "commandId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, out)
	})
}
