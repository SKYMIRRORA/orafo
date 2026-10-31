package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/knowledge"
)

func (s *Server) registerKnowledgeRetrieve(r chi.Router) {
	r.Post("/knowledge/retrieve", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		var in knowledge.RetrieveRequest
		if !knowledgeDecode(w, r, &in, "query") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Knowledge.Retrieve(r.Context(), p, in)
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, out)
	})
}