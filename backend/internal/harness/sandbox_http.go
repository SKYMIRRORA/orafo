package harness

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"orafo/internal/domain"
	"unicode/utf8"
)

func (s *Service) sandboxRoutes(router chi.Router) {
	router.Post("/sandbox/python-executions", func(w http.ResponseWriter, r *http.Request) {
		workspace, actor, e := s.identity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in SandboxPythonRequest
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
		if e != nil || !utf8.Valid(raw) || r.URL.RawQuery != "" || domain.StrictFilmJSON(raw, &in, []string{"id", "sessionId", "projectId", "branchId", "assetIds", "code", "outputs"}) != nil || validSandboxPythonRequest(in) != nil {
			writeError(w, sandboxError("SANDBOX_PYTHON_INPUT_INVALID", "请提交完整原请求、Python代码及固定输出；不接受额外字段"))
			return
		}
		if s.PythonSandboxClient == nil || !domain.ValidSHA256(s.PythonSandboxProfileDigest) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]any{"code": "SANDBOX_PYTHON_UNAVAILABLE", "message": "独立Python环境尚未配置；未改用媒体检查或宿主执行"}})
			return
		}
		run, _, e := s.Repo.CreateSandboxPythonExecution(r.Context(), Scope{WorkspaceID: workspace, ActorID: actor}, in, s.PythonSandboxProfileDigest)
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := s.Repo.SandboxInspection(r.Context(), run)
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusAccepted, map[string]any{"run": run, "inspection": v})
	})
	router.Post("/sandbox/inspections", func(w http.ResponseWriter, r *http.Request) {
		workspace, actor, e := s.identity(r)
		if e != nil {
			writeError(w, e)
			return
		}
		var in SandboxInspectionRequest
		if e = decodePersonalJSON(w, r, &in, []string{"id", "sessionId", "projectId", "branchId", "assetIds", "purpose"}); e != nil {
			writeError(w, e)
			return
		}
		if s.SandboxClient == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]any{"code": "SANDBOX_UNAVAILABLE", "message": "素材检查环境尚未配置，请保留原素材稍后再试"}})
			return
		}
		run, _, e := s.Repo.CreateSandboxInspection(r.Context(), Scope{WorkspaceID: workspace, ActorID: actor}, in, "", "")
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := s.Repo.SandboxInspection(r.Context(), run)
		if e != nil {
			writeError(w, e)
			return
		}
		writeJSON(w, 202, map[string]any{"run": run, "inspection": v})
	})
	router.Get("/runs/{runID}/sandbox", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		v, e := s.Repo.SandboxInspection(r.Context(), run)
		if e != nil {
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, 200, map[string]any{"inspection": v, "resources": v.Resources})
	})
	router.Get("/runs/{runID}/sandbox/resources/{slot}", func(w http.ResponseWriter, r *http.Request) {
		run, e := s.accessibleRun(r)
		if e != nil {
			writeError(w, e)
			return
		}
		b, mime, e := s.Repo.sandboxArtifact(r.Context(), run, chi.URLParam(r, "slot"))
		if e != nil {
			writeSandboxArtifactError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", mime)
		if chi.URLParam(r, "slot") == "report" {
			w.Header().Set("Content-Disposition", `attachment; filename="inspection-report.json"`)
		} else if filename := sandboxResourceFilename(chi.URLParam(r, "slot")); filename != "" {
			w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		w.WriteHeader(200)
		_, _ = w.Write(b)
	})
}

func writeSandboxArtifactError(w http.ResponseWriter, e error) {
	var re *RuntimeError
	if errors.As(e, &re) && re.Code == "SANDBOX_SOURCE_REVOKED" {
		// Revocation is an authorization barrier, not malformed user input.
		// Keep the safe status endpoint readable, but never serve stale bytes.
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{"code": re.Code, "message": e.Error()}})
		return
	}
	writeError(w, e)
}
