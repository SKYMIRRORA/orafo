package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerChangeSets(r chi.Router) {
	r.Post("/projects/{projectID}/change-sets/preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var request domain.ChangeSetRequestV1
		if err := decode(w, r, &request); err != nil {
			fail(w, r, err)
			return
		}
		plan, err := s.Store.PreviewChangeSet(r.Context(), p, chi.URLParam(r, "projectID"), request)
		if fresh := s.textRevisionFreshReply(r); fresh != nil {
			fail(w, r, fresh)
			return
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, plan)
	})
}
