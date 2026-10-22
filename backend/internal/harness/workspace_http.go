package harness

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/sandbox"
)

func writeExecutionWorkspaceError(w http.ResponseWriter, e error) {
	var re *RuntimeError
	if errors.As(e, &re) {
		status := 0
		switch re.Code {
		case "WORKSPACE_LEASE_BUSY", "WORKSPACE_LEASE_STALE", "WORKSPACE_REVISION_CONFLICT", "WORKSPACE_PROFILE_MISMATCH", "WORKSPACE_RUN_NOT_COMPLETE", "WORKSPACE_LIMIT_REACHED":
			status = http.StatusConflict
		case "WORKSPACE_EXPIRED":
			status = http.StatusGone
		case "SANDBOX_SOURCE_REVOKED":
			status = http.StatusForbidden
		}
		if status != 0 {
			writeJSON(w, status, map[string]any{"error": map[string]any{"code": re.Code, "message": e.Error()}})
			return
		}
	}
	writeError(w, e)
}

func (s *Service) executionWorkspaceRoutes(router chi.Router) {
	router.Route("/sandbox/workspaces", func(router chi.Router) {
		router.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				next.ServeHTTP(w, r)
			})
		})
		router.Post("/", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			var in CreateExecutionWorkspaceRequest
			if e = decodePersonalJSON(w, r, &in, []string{"id", "projectId", "branchId", "name"}); e != nil {
				writeError(w, e)
				return
			}
			v, e := s.Repo.CreateExecutionWorkspace(r.Context(), scope, in, s.PythonSandboxProfileDigest)
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"workspace": v})
		})
		router.Get("/", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			scope.ProjectID, scope.BranchID = r.URL.Query().Get("projectId"), r.URL.Query().Get("branchId")
			v, e := s.Repo.ListExecutionWorkspaces(r.Context(), scope)
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"workspaces": v})
		})
		router.Get("/{workspaceID}", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			v, e := s.Repo.ReadExecutionWorkspace(r.Context(), scope, chi.URLParam(r, "workspaceID"))
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"workspace": v})
		})
		router.Get("/{workspaceID}/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			v, e := s.Repo.ReadExecutionWorkspaceCommand(r.Context(), scope, chi.URLParam(r, "workspaceID"), chi.URLParam(r, "commandID"))
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"command": v})
		})
		router.Post("/{workspaceID}/leases", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			var in ExecutionWorkspaceLeaseRequest
			if e = decodePersonalJSON(w, r, &in, []string{"id", "ownerId", "expectedRevision", "expectedEpoch"}); e != nil {
				writeError(w, e)
				return
			}
			v, e := s.Repo.AcquireExecutionWorkspaceLease(r.Context(), scope, chi.URLParam(r, "workspaceID"), in)
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"workspace": v})
		})
		router.Get("/{workspaceID}/checkpoints", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			v, e := s.Repo.ListExecutionCheckpoints(r.Context(), scope, chi.URLParam(r, "workspaceID"))
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"checkpoints": v})
		})
		router.Post("/{workspaceID}/checkpoints", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			var in SaveExecutionCheckpointRequest
			if e = decodePersonalJSON(w, r, &in, []string{"id", "runId", "expectedRevision", "leaseEpoch"}); e != nil {
				writeError(w, e)
				return
			}
			v, e := s.Repo.SaveExecutionCheckpoint(r.Context(), scope, chi.URLParam(r, "workspaceID"), in, s.PythonSandboxProfileDigest)
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"checkpoint": v})
		})
		router.Post("/{workspaceID}/restore", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			var in RestoreExecutionCheckpointRequest
			if e = decodePersonalJSON(w, r, &in, []string{"id", "checkpointId", "expectedRevision", "leaseEpoch", "ownerId"}); e != nil {
				writeError(w, e)
				return
			}
			v, e := s.Repo.RestoreExecutionCheckpoint(r.Context(), scope, chi.URLParam(r, "workspaceID"), in, s.PythonSandboxProfileDigest)
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"workspace": v})
		})
		router.Get("/{workspaceID}/checkpoints/{checkpointID}", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			v, e := s.Repo.ReadExecutionCheckpoint(r.Context(), scope, chi.URLParam(r, "workspaceID"), chi.URLParam(r, "checkpointID"))
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			writeJSON(w, 200, map[string]any{"checkpoint": v})
		})
		router.Get("/{workspaceID}/checkpoints/{checkpointID}/files/{slot}", func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.personalIdentity(r)
			if e != nil {
				writeError(w, e)
				return
			}
			files, e := s.Repo.ExecutionCheckpointFiles(r.Context(), scope, chi.URLParam(r, "workspaceID"), chi.URLParam(r, "checkpointID"))
			if e != nil {
				writeExecutionWorkspaceError(w, e)
				return
			}
			for _, f := range files {
				if f.Slot == chi.URLParam(r, "slot") {
					filename, _ := sandbox.PythonOutputFilename(sandbox.PythonOutputSpec{Slot: f.Slot, MediaType: f.MediaType})
					w.Header().Set("Content-Type", f.MediaType)
					w.Header().Set("X-Content-Type-Options", "nosniff")
					w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
					w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
					w.WriteHeader(200)
					_, _ = w.Write(f.Data)
					return
				}
			}
			http.NotFound(w, r)
		})
	})
}
