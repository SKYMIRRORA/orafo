package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerComic(r chi.Router) {
	s.registerComicRender(r)
	r.Post("/projects/{projectID}/comic/command-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.Command
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		if in.ProjectID != chi.URLParam(r, "projectID") {
			fail(w, r, domain.E("scope_mismatch", "预览项目与原命令不一致"))
			return
		}
		out, e := s.Store.PreviewComicCommand(r.Context(), p, in)
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}
