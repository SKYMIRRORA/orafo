package harness

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Service) runDiagnosticsRoutes(router chi.Router) {
	router.Get("/runs/{runID}/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		developer := func() error {
			if s.runDiagnosticsAuthorize == nil {
				return &RuntimeError{"RUN_DIAGNOSTICS_DEVELOPER_REQUIRED", "只有已核开发者会话能读取原任务诊断。"}
			}
			return s.runDiagnosticsAuthorize(r)
		}
		access := func() (Run, error) {
			run, err := s.accessibleRun(r)
			var hidden *domain.Error
			if errors.As(err, &hidden) && hidden.Code == "not_found" {
				return Run{}, pgx.ErrNoRows
			}
			return run, err
		}
		if err := developer(); err != nil {
			writeError(w, err)
			return
		}
		project, branch, err := runTraceQuery(r)
		if err != nil {
			writeError(w, err)
			return
		}
		run, err := access()
		if err != nil {
			writeError(w, err)
			return
		}
		workspace, actor, err := s.identity(r)
		if err == nil && (workspace != run.Scope.WorkspaceID || actor != run.Scope.ActorID || project != run.Scope.ProjectID || branch != run.Scope.BranchID) {
			err = pgx.ErrNoRows
		}
		if err != nil {
			writeError(w, err)
			return
		}
		out, err := s.Repo.RunDiagnostics(r.Context(), run)
		if err != nil {
			writeError(w, err)
			return
		}
		if err = developer(); err != nil {
			writeError(w, err)
			return
		}
		fresh, err := access()
		if err == nil && (fresh.Scope.WorkspaceID != workspace || fresh.Scope.ActorID != actor || fresh.Scope.ProjectID != project || fresh.Scope.BranchID != branch) {
			err = pgx.ErrNoRows
		}
		if err == nil && (!traceSameHeader(RunTraceRun{fresh.Revision, fresh.State, fresh.Modality, fresh.CreatedAt}, out.Run) || !fresh.UpdatedAt.Equal(out.UpdatedAt)) {
			err = &RuntimeError{"RUN_DIAGNOSTICS_CONFLICT", "原任务在读取期间已更新，请只重新读取同一个原任务。"}
		}
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
}
