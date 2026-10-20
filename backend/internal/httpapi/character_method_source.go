package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerCharacterMethodSources(r chi.Router) {
	r.Post("/projects/{projectID}/character-methods/source-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.CharacterMethodSourceRequestV1
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		ctx := r.Context()
		if s.Assets != nil {
			ctx = data.WithCharacterMethodImageVerifier(ctx, data.CharacterMethodImageVerifier(s.Assets.VerifyCharacterMethodImage))
		}
		out, e := s.Store.PreviewCharacterMethodSource(ctx, p, chi.URLParam(r, "projectID"), in)
		if auth := s.textRevisionFreshReply(r); auth != nil {
			fail(w, r, auth)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, http.StatusOK, out)
	})
}
