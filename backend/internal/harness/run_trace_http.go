package harness

import (
	"io"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func runTraceQuery(r *http.Request) (string, string, error) {
	invalid := func() (string, string, error) {
		return "", "", &RuntimeError{"INVALID_RUN_TRACE_SCOPE", "Provide the exact original projectId and branchId, once each; no request body."}
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) != 2 {
		return invalid()
	}
	for k, v := range q {
		if (k != "projectId" && k != "branchId") || len(v) != 1 || !personalID(v[0]) {
			return invalid()
		}
	}
	if r.Body != nil {
		b, e := io.ReadAll(io.LimitReader(r.Body, 1))
		if e != nil || len(b) != 0 {
			return invalid()
		}
	}
	return q.Get("projectId"), q.Get("branchId"), nil
}

func (s *Service) runTraceRoutes(r chi.Router) {
	r.Get("/runs/{runID}/trace", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		project, branch, err := runTraceQuery(r)
		if err != nil {
			writeError(w, err)
			return
		}
		run, err := s.accessibleRun(r)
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
		out, err := s.Repo.RunTrace(r.Context(), run)
		if err != nil {
			writeError(w, err)
			return
		}
		// Repeat the original specialized authority after releasing the short read
		// transaction; no nested Pool borrow while the resolver holds a connection.
		fresh, err := s.accessibleRun(r)
		if err == nil && (fresh.Scope.WorkspaceID != workspace || fresh.Scope.ActorID != actor || fresh.Scope.ProjectID != project || fresh.Scope.BranchID != branch) {
			err = pgx.ErrNoRows
		}
		if err == nil && !traceSameHeader(RunTraceRun{fresh.Revision, fresh.State, fresh.Modality, fresh.CreatedAt}, out.Run) {
			err = &RuntimeError{"RUN_TRACE_CONFLICT", "原任务在读取期间已更新；请只重新读取同一个原任务。"}
		}
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
}
