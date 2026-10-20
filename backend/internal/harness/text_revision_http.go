package harness

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func writeTextRevisionError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "private, no-store")
	var admission *textRevisionAdmissionError
	if errors.As(err, &admission) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{"code": "TEXT_REVISION_CREATE_REJECTED", "message": "原创建请求已明确拒绝", "admission": admission.Admission}})
		return
	}
	err = runtimeDomainError(err)
	var typed *RuntimeError
	if !errors.As(err, &typed) && !errors.Is(err, pgx.ErrNoRows) {
		err = &RuntimeError{"TEXT_REVISION_UNAVAILABLE", "文字提案暂不可核验；保留原身份，请稍后重试"}
	}
	writeError(w, err)
}

func textRevisionDecodeError(err error) error {
	converted := runtimeDomainError(err)
	var typed *RuntimeError
	if errors.As(converted, &typed) {
		return converted
	}
	return &RuntimeError{"INVALID_JSON", "请求必须为完整且精确的 JSON 对象"}
}

func (s *Service) SetTextRevisionReauthenticate(f func(*http.Request) (string, string, error)) {
	s.textRevisionReauthenticate = f
}
func (s *Service) freshTextRevisionIdentity(r *http.Request) (string, string, error) {
	if s.textRevisionReauthenticate == nil {
		return "", "", &RuntimeError{"AUTH_UNAVAILABLE", "文字提案需要当前凭据复核"}
	}
	return s.textRevisionReauthenticate(r)
}
func (s *Service) textRevisionRunAccess(r *http.Request, run Run) error {
	ws, actor, err := s.freshTextRevisionIdentity(r)
	if err != nil {
		return err
	}
	if run.TextRevisionSelection == nil || ws != run.Scope.WorkspaceID || actor != run.Scope.ActorID {
		return pgx.ErrNoRows
	}
	if s.projectAccess == nil {
		return &RuntimeError{"AUTH_UNAVAILABLE", "项目权限复核未配置"}
	}
	if err = s.projectAccess(r.Context(), ws, actor, run.Scope.ProjectID); err != nil {
		return err
	}
	return readTextRevisionAuthority(r.Context(), s.Repo.Pool, run.Scope)
}
func textRevisionReadRequest(r *http.Request) error {
	if r.URL.RawQuery != "" {
		return &RuntimeError{"INVALID_JSON", "此入口不接受查询参数"}
	}
	if r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, 1))
		if err != nil || len(b) != 0 {
			return &RuntimeError{"INVALID_JSON", "读取提案不接受请求体"}
		}
	}
	return nil
}
func (s *Service) writeTextRevisionResponse(w http.ResponseWriter, r *http.Request, run Run, status int, value any) {
	w.Header().Set("Cache-Control", "private, no-store")
	raw, err := json.Marshal(publicRuntimeValue(value))
	if err != nil || len(raw) > 4<<20 {
		writeTextRevisionError(w, &RuntimeError{"TEXT_REVISION_RESPONSE_TOO_LARGE", "完整提案超出返回上限，未返回部分内容"})
		return
	}
	if err = s.textRevisionRunAccess(r, run); err != nil {
		writeTextRevisionError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}
func (s *Service) textRevisionRoutes(router chi.Router) {
	router.Post("/projects/{projectID}/text-revision-runs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.RawQuery != "" {
			writeTextRevisionError(w, &RuntimeError{"INVALID_JSON", "创建提案不接受查询参数"})
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
		if err != nil {
			writeTextRevisionError(w, &RuntimeError{"TEXT_REVISION_REQUEST_TOO_LARGE", "创建提案请求超过上限"})
			return
		}
		var in CreateTextRevisionRunRequest
		if err = json.Unmarshal(raw, &in); err != nil {
			writeTextRevisionError(w, textRevisionDecodeError(err))
			return
		}
		ws, actor, err := s.freshTextRevisionIdentity(r)
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		project := chi.URLParam(r, "projectID")
		if !textRevisionUUID(project) {
			writeTextRevisionError(w, &RuntimeError{"TEXT_REVISION_SELECTION_INVALID", "项目身份无效"})
			return
		}
		if s.projectAccess == nil {
			writeTextRevisionError(w, &RuntimeError{"AUTH_UNAVAILABLE", "项目权限未配置"})
			return
		}
		if err = s.projectAccess(r.Context(), ws, actor, project); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		run, err := s.Repo.CreateTextRevisionRun(r.Context(), Scope{WorkspaceID: ws, ActorID: actor, ProjectID: project, BranchID: in.BranchID}, in)
		if err != nil {
			var admission *textRevisionAdmissionError
			if errors.As(err, &admission) {
				freshWS, freshActor, freshErr := s.freshTextRevisionIdentity(r)
				if freshErr != nil {
					writeTextRevisionError(w, freshErr)
					return
				}
				if freshWS != ws || freshActor != actor {
					writeTextRevisionError(w, &RuntimeError{"AUTH_REVOKED", "当前身份已变化"})
					return
				}
				if freshErr = readTextRevisionAuthority(r.Context(), s.Repo.Pool, Scope{WorkspaceID: ws, ProjectID: project, BranchID: in.BranchID, ActorID: actor}); freshErr != nil {
					writeTextRevisionError(w, freshErr)
					return
				}
			}
			writeTextRevisionError(w, err)
			return
		}
		s.writeTextRevisionResponse(w, r, run, http.StatusAccepted, run)
	})
	router.Get("/projects/{projectID}/text-revision-run-admissions/{runID}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if err := textRevisionReadRequest(r); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		ws, actor, err := s.freshTextRevisionIdentity(r)
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		project := chi.URLParam(r, "projectID")
		if !textRevisionUUID(project) {
			writeTextRevisionError(w, pgx.ErrNoRows)
			return
		}
		if s.projectAccess == nil {
			writeTextRevisionError(w, &RuntimeError{"AUTH_UNAVAILABLE", "项目权限复核未配置"})
			return
		}
		if err = s.projectAccess(r.Context(), ws, actor, project); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		a, err := s.Repo.TextRevisionRunAdmission(r.Context(), Scope{WorkspaceID: ws, ActorID: actor, ProjectID: project}, chi.URLParam(r, "runID"))
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		newWS, newActor, err := s.freshTextRevisionIdentity(r)
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		if newWS != ws || newActor != actor {
			writeTextRevisionError(w, &RuntimeError{"AUTH_REVOKED", "当前身份已变化"})
			return
		}
		if err = s.projectAccess(r.Context(), ws, actor, project); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		if err = readTextRevisionAuthority(r.Context(), s.Repo.Pool, Scope{WorkspaceID: ws, ActorID: actor, ProjectID: project, BranchID: a.Scope.BranchID}); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		writeJSON(w, 200, a)
	})
	s.textRevisionHandoffRoutes(router)
	router.Get("/runs/{runID}/text-revision-proposals", func(w http.ResponseWriter, r *http.Request) {
		if err := textRevisionReadRequest(r); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		run, err := s.Repo.Get(r.Context(), chi.URLParam(r, "runID"))
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		if err = s.textRevisionRunAccess(r, run); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		proposals, err := s.Repo.TextRevisionProposals(r.Context(), run)
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		s.writeTextRevisionResponse(w, r, run, 200, map[string]any{"runId": run.ID, "proposals": proposals})
	})
	router.Get("/runs/{runID}/text-revision-proposals/{proposalID}", func(w http.ResponseWriter, r *http.Request) {
		if err := textRevisionReadRequest(r); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		run, err := s.Repo.Get(r.Context(), chi.URLParam(r, "runID"))
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		if err = s.textRevisionRunAccess(r, run); err != nil {
			writeTextRevisionError(w, err)
			return
		}
		proposal, err := s.Repo.TextRevisionProposal(r.Context(), run, chi.URLParam(r, "proposalID"))
		if err != nil {
			writeTextRevisionError(w, err)
			return
		}
		s.writeTextRevisionResponse(w, r, run, 200, proposal)
	})
}
