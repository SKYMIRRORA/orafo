package harness

import (
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"orafo/internal/domain"
)

func (s *Service) SetStoryOutlineReauthenticate(f func(*http.Request, bool) (string, string, error)) {
	s.storyOutlineReauthenticate = f
}
func (s *Service) freshStoryOutlineIdentity(r *http.Request, edit bool) (string, string, error) {
	if s.storyOutlineReauthenticate == nil {
		return "", "", &RuntimeError{"AUTH_UNAVAILABLE", "起稿需要当前凭据复核"}
	}
	return s.storyOutlineReauthenticate(r, edit)
}
func writeStoryOutlineError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "private, no-store")
	var admission *storyOutlineAdmissionError
	if errors.As(err, &admission) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{"code": "STORY_OUTLINE_CREATE_REJECTED", "message": "原起稿请求已明确拒绝", "admission": admission.Admission}})
		return
	}
	err = runtimeDomainError(err)
	var typed *RuntimeError
	if errors.As(err, &typed) && typed.Code == "AUTH_UNAVAILABLE" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]any{"code": typed.Code, "message": typed.Message}})
		return
	}
	if !errors.As(err, &typed) && !errors.Is(err, pgx.ErrNoRows) {
		err = &RuntimeError{"STORY_OUTLINE_UNAVAILABLE", "原起稿暂不可核验；保留原身份稍后查询"}
	}
	writeError(w, err)
}
func (s *Service) checkStoryOutlineScope(r *http.Request, scope Scope, edit bool) error {
	ws, actor, err := s.freshStoryOutlineIdentity(r, edit)
	if err != nil {
		return err
	}
	if ws != scope.WorkspaceID || actor != scope.ActorID {
		return &RuntimeError{"AUTH_REVOKED", "当前账户或工作区已变化"}
	}
	if s.projectAccess == nil {
		return &RuntimeError{"AUTH_UNAVAILABLE", "项目权限复核未配置"}
	}
	if err = s.projectAccess(r.Context(), ws, actor, scope.ProjectID); err != nil {
		return err
	}
	return readStoryOutlineAuthority(r.Context(), s.Repo.Pool, scope, edit)
}
func (s *Service) storyOutlineRunAccess(r *http.Request, run Run) error {
	if err := validateStoryOutlineRun(run); err != nil {
		return err
	}
	return s.checkStoryOutlineScope(r, run.Scope, r.Method != http.MethodGet && r.Method != http.MethodHead)
}
func (s *Service) writeStoryOutlineResponse(w http.ResponseWriter, r *http.Request, scope Scope, status int, value any) {
	w.Header().Set("Cache-Control", "private, no-store")
	raw, err := json.Marshal(publicRuntimeValue(value))
	if err != nil || len(raw) > 4<<20 {
		writeStoryOutlineError(w, &RuntimeError{"STORY_OUTLINE_RESPONSE_TOO_LARGE", "完整起稿超过返回上限；未返回部分提案"})
		return
	}
	if err = s.checkStoryOutlineScope(r, scope, false); err != nil {
		writeStoryOutlineError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}
func (s *Service) storyScopeFromPath(r *http.Request, edit bool) (Scope, error) {
	ws, actor, err := s.freshStoryOutlineIdentity(r, edit)
	if err != nil {
		return Scope{}, err
	}
	scope := Scope{WorkspaceID: ws, ActorID: actor, ProjectID: chi.URLParam(r, "projectID"), BranchID: chi.URLParam(r, "branchID")}
	if !domain.ValidProjectRecipeID(scope.ProjectID) || !domain.ValidProjectRecipeID(scope.BranchID) {
		return Scope{}, pgx.ErrNoRows
	}
	return scope, s.checkStoryOutlineScope(r, scope, edit)
}
func (s *Service) storyOutlineRoutes(router chi.Router) {
	router.Get("/projects/{projectID}/branches/{branchID}/story-outline-context", func(w http.ResponseWriter, r *http.Request) {
		if err := textRevisionReadRequest(r); err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		scope, err := s.storyScopeFromPath(r, false)
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		value, err := s.Repo.StoryOutlineContext(r.Context(), scope)
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		s.writeStoryOutlineResponse(w, r, scope, 200, value)
	})
	router.Post("/projects/{projectID}/story-outline-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.RawQuery != "" {
			writeStoryOutlineError(w, &RuntimeError{"INVALID_JSON", "起稿不接受查询参数"})
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil {
			writeStoryOutlineError(w, &RuntimeError{"STORY_OUTLINE_REQUEST_TOO_LARGE", "起稿请求超过上限"})
			return
		}
		var in CreateStoryOutlineRunRequest
		if err = json.Unmarshal(raw, &in); err != nil {
			writeStoryOutlineError(w, textRevisionDecodeError(err))
			return
		}
		ws, actor, err := s.freshStoryOutlineIdentity(r, true)
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		scope := Scope{WorkspaceID: ws, ActorID: actor, ProjectID: chi.URLParam(r, "projectID"), BranchID: in.BranchID}
		if err = s.checkStoryOutlineScope(r, scope, true); err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		run, err := s.Repo.CreateStoryOutlineRun(r.Context(), scope, in)
		if err != nil {
			var rejected *storyOutlineAdmissionError
			if errors.As(err, &rejected) {
				if freshErr := s.checkStoryOutlineScope(r, scope, false); freshErr != nil {
					writeStoryOutlineError(w, freshErr)
					return
				}
			}
			writeStoryOutlineError(w, err)
			return
		}
		admission, err := acceptedStoryAdmission(run)
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		s.writeStoryOutlineResponse(w, r, scope, http.StatusAccepted, map[string]any{"run": run, "admission": admission})
	})
	router.Get("/projects/{projectID}/branches/{branchID}/story-outline-run-admissions/{runID}", func(w http.ResponseWriter, r *http.Request) {
		if err := textRevisionReadRequest(r); err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		scope, err := s.storyScopeFromPath(r, false)
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		value, err := s.Repo.StoryOutlineRunAdmission(r.Context(), scope, chi.URLParam(r, "runID"))
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		s.writeStoryOutlineResponse(w, r, scope, 200, value)
	})
	router.Get("/runs/{runID}/story-outline-proposals", func(w http.ResponseWriter, r *http.Request) {
		if err := textRevisionReadRequest(r); err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		run, err := s.Repo.Get(r.Context(), chi.URLParam(r, "runID"))
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		if err = s.storyOutlineRunAccess(r, run); err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		value, err := s.Repo.StoryOutlineProposals(r.Context(), run)
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		s.writeStoryOutlineResponse(w, r, run.Scope, 200, map[string]any{"runId": run.ID, "proposals": value})
	})
	router.Get("/runs/{runID}/story-outline-proposals/{proposalID}", func(w http.ResponseWriter, r *http.Request) {
		if err := textRevisionReadRequest(r); err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		run, err := s.Repo.Get(r.Context(), chi.URLParam(r, "runID"))
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		if err = s.storyOutlineRunAccess(r, run); err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		value, err := s.Repo.StoryOutlineProposal(r.Context(), run, chi.URLParam(r, "proposalID"))
		if err != nil {
			writeStoryOutlineError(w, err)
			return
		}
		s.writeStoryOutlineResponse(w, r, run.Scope, 200, value)
	})
}
