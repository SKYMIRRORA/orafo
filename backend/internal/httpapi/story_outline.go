package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) storyOutlineContext(ctx context.Context) context.Context {
	return data.WithStoryOutlineProposalResolver(ctx, s.StoryOutlineResolver)
}
func (s *Server) registerStoryOutline(r chi.Router) {
	r.Post("/projects/{projectID}/scripts/outline-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.StoryOutlineRequest
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewStoryOutline(s.storyOutlineContext(r.Context()), p, chi.URLParam(r, "projectID"), in)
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
	r.Post("/projects/{projectID}/scripts/outline-undo-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.StoryOutlineUndoRequest
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewStoryOutlineUndo(r.Context(), p, chi.URLParam(r, "projectID"), in)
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
	r.Get("/projects/{projectID}/scripts/outline-commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.StoryOutlineCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "commandID"))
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
