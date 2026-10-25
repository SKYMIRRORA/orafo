package harness

import (
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"orafo/internal/domain"
	"unicode/utf8"
)

func (s *Service) webReadRoutes(router chi.Router) {
	router.Post("/sandbox/web-reads", func(w http.ResponseWriter, r *http.Request) {
		workspace, actor, e := s.identity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in WebReadRequestV1
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
		if e != nil || !utf8.Valid(raw) || r.URL.RawQuery != "" || domain.StrictFilmJSON(raw, &in, []string{"id", "sessionId", "projectId", "branchId", "urls"}) != nil || ValidateWebReadRequestV1(in) != nil {
			writeError(w, sandboxError("WEB_READ_INPUT_INVALID", "请提交固定原任务、工程分支和明确公开HTTPS地址，不接受额外字段"))
			return
		}
		if !s.WebReadRuntime.Available() {
			writeJSON(w, 503, map[string]any{"error": map[string]any{"code": "WEB_READ_UNAVAILABLE", "message": "独立公开网页浏览环境尚未配置"}})
			return
		}
		run, _, e := s.Repo.CreateWebReadRun(r.Context(), Scope{WorkspaceID: workspace, ActorID: actor}, in, s.WebReadRuntime.ProfileDigest)
		if e != nil {
			writeError(w, e)
			return
		}
		detail, e := s.Repo.WebReadDetail(r.Context(), run)
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 202, map[string]any{"run": run, "webRead": detail})
	})
	router.Get("/runs/{runID}/web-read", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		if r.URL.RawQuery != "" {
			writeError(w, sandboxError("WEB_READ_INPUT_INVALID", "不接受查询参数"))
			return
		}
		detail, e := s.Repo.WebReadDetail(r.Context(), run)
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, map[string]any{"webRead": detail, "resources": detail.Resources})
	})
	router.Get("/runs/{runID}/web-read/resources/{slot}", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		if r.URL.RawQuery != "" {
			writeError(w, sandboxError("WEB_READ_INPUT_INVALID", "不接受查询参数"))
			return
		}
		slot := chi.URLParam(r, "slot")
		b, mime, e := s.Repo.WebReadArtifact(r.Context(), run, slot)
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		w.Header().Set("Content-Disposition", `attachment; filename="web-read-`+slot+`"`)
		w.WriteHeader(200)
		_, _ = w.Write(b)
	})
}
