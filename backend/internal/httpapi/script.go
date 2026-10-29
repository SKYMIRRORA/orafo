package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"strconv"
)

func (s *Server) registerScripts(r chi.Router) {
	s.registerStoryState(r)
	s.registerScriptFiles(r)
	r.Get("/projects/{projectID}/scripts/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		v, e := s.Store.ScriptCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Post("/projects/{projectID}/scripts/parse", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if e := s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
			fail(w, r, e)
			return
		}
		var input struct {
			Text     string `json:"text"`
			Fountain bool   `json:"fountain"`
		}
		if e := decode(w, r, &input); e != nil {
			fail(w, r, e)
			return
		}
		if len(input.Text) > 1000000 {
			fail(w, r, domain.E("invalid_argument", "解析文本上限1MB"))
			return
		}
		d := domain.ParseScript(input.Text, input.Fountain)
		respond(w, 200, d)
	})
	r.Get("/projects/{projectID}/scripts/{scriptID}/revisions/{revision}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		rev, e := strconv.ParseInt(chi.URLParam(r, "revision"), 10, 64)
		if e != nil || rev < 1 {
			fail(w, r, domain.E("invalid_argument", "修订号无效"))
			return
		}
		v, e := s.Store.ScriptRevision(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "scriptID"), rev)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, v)
	})
}
