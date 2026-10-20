package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

// These endpoints only pin an existing saved source. They never create a Run,
// replay an outline command or grant a delivery approval.
func (s *Server) registerStoryMethodSource(r chi.Router) {
	r.Post("/projects/{projectID}/story-method/source-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.StoryMethodSourcePreviewRequestV1
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewStoryMethodSource(r.Context(), p, chi.URLParam(r, "projectID"), in)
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
	r.Post("/projects/{projectID}/story-method/sources", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.StoryMethodSourceCaptureRequestV1
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.CaptureStoryMethodSource(r.Context(), p, chi.URLParam(r, "projectID"), in)
		if a := s.textRevisionFreshReply(r); a != nil {
			fail(w, r, a)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		status := 201
		if out.State == "rejected" {
			status = 409
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, status, out)
	})
	r.Get("/projects/{projectID}/story-method/sources/{sourceID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.StoryMethodSourceReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "sourceID"))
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
	r.Get("/projects/{projectID}/story-method/sources/{sourceID}/projection", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.StoryMethodSourceProjection(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "sourceID"))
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
