package harness

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

func (s *Service) sandboxRoutes(router chi.Router) {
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
			writeError(w, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", mime)
		if chi.URLParam(r, "slot") == "report" {
			w.Header().Set("Content-Disposition", `attachment; filename="inspection-report.json"`)
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		w.WriteHeader(200)
		_, _ = w.Write(b)
	})
}
