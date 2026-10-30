package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// registerAdminTasks mounts under the same developer+owner council group.
// Transition is owner/demo thin slice only (four states); not a real agent dispatch loop.
func (s *Server) registerAdminTasks(r chi.Router) {
	r.Get("/council/admin-tasks", func(w http.ResponseWriter, r *http.Request) {
		projectID := r.URL.Query().Get("projectId")
		if projectID == "" {
			fail(w, r, domain.E("invalid_argument", "缺少项目编号"))
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.ListAdminTasks(r.Context(), p, projectID)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/council/admin-tasks", func(w http.ResponseWriter, r *http.Request) {
		var in data.AdminTaskCreateInput
		if !knowledgeDecode(w, r, &in, "id", "goal", "projectId") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.CreateAdminTask(r.Context(), p, in, time.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 201, out)
	})
	r.Get("/council/admin-tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.GetAdminTask(r.Context(), p, chi.URLParam(r, "id"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/council/admin-tasks/{id}/continue", func(w http.ResponseWriter, r *http.Request) {
		var in data.AdminTaskContinueInput
		if !knowledgeDecode(w, r, &in, "option") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.ContinueAdminTaskPersisted(r.Context(), p, chi.URLParam(r, "id"), in, time.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	// Owner/demo: POST transition advances running -> needs_you|blocked|done for acceptance; no agent workers.
	r.Post("/council/admin-tasks/{id}/transition", func(w http.ResponseWriter, r *http.Request) {
		var in data.AdminTaskTransitionInput
		if !knowledgeDecode(w, r, &in, "status", "summary") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.TransitionAdminTask(r.Context(), p, chi.URLParam(r, "id"), in, time.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}
