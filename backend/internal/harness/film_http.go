package harness

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

func writeFilmError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "private, no-store")
	var rejected *filmAdmissionError
	if errors.As(err, &rejected) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{"code": "FILM_CREATE_REJECTED", "message": "原制作请求已明确拒绝", "admission": rejected.Admission}})
		return
	}
	var runtime *RuntimeError
	var provider *gateway.Error
	if (!errors.As(err, &runtime) && !errors.As(err, &provider) && !errors.Is(err, pgx.ErrNoRows)) || runtime != nil && (runtime.Code == "FILM_UNAVAILABLE" || runtime.Code == "AUTH_UNAVAILABLE") {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]any{"code": "FILM_UNAVAILABLE", "message": "原制作暂不可核验；保留原身份稍后查询"}})
		return
	}
	writeError(w, err)
}

func (s *Service) writeFilmResponse(w http.ResponseWriter, r *http.Request, scope Scope, status int, value any) {
	w.Header().Set("Cache-Control", "private, no-store")
	raw, err := json.Marshal(publicRuntimeValue(value))
	if err != nil || len(raw) > 4<<20 {
		writeFilmError(w, &RuntimeError{"FILM_UNAVAILABLE", "完整制作回执暂不可读"})
		return
	}
	// The same fresh session and member/branch read check used by story applies
	// after serialization too. Reading a receipt never acquires edit authority.
	if err = s.checkStoryOutlineScope(r, scope, false); err != nil {
		writeFilmError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}

func (s *Service) filmRunAccess(r *http.Request, run Run) error {
	if err := validateFilmRun(run); err != nil {
		return err
	}
	return s.checkStoryOutlineScope(r, run.Scope, r.Method != http.MethodGet && r.Method != http.MethodHead)
}

func (s *Service) filmRoutes(router chi.Router) {
	router.Post("/projects/{projectID}/film-runs", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			writeFilmError(w, &RuntimeError{"INVALID_JSON", "制作提交不接受查询参数"})
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<10))
		if err != nil {
			writeFilmError(w, &RuntimeError{"INVALID_JSON", "制作请求超过上限"})
			return
		}
		var in CreateFilmRunRequest
		if err = json.Unmarshal(raw, &in); err != nil {
			writeFilmError(w, textRevisionDecodeError(err))
			return
		}
		ws, actor, err := s.freshStoryOutlineIdentity(r, true)
		if err != nil {
			writeFilmError(w, err)
			return
		}
		scope := Scope{WorkspaceID: ws, ActorID: actor, ProjectID: chi.URLParam(r, "projectID"), BranchID: in.BranchID}
		if err = s.checkStoryOutlineScope(r, scope, true); err != nil {
			writeFilmError(w, err)
			return
		}
		run, err := s.createFilmRun(r.Context(), scope, in)
		if err != nil {
			var rejected *filmAdmissionError
			if errors.As(err, &rejected) {
				if fresh := s.checkStoryOutlineScope(r, scope, false); fresh != nil {
					writeFilmError(w, fresh)
					return
				}
			}
			writeFilmError(w, err)
			return
		}
		admission, err := acceptedFilmAdmission(run)
		if err != nil {
			writeFilmError(w, err)
			return
		}
		s.writeFilmResponse(w, r, scope, http.StatusAccepted, FilmRunResponse{Run: run, Admission: admission})
	})
	router.Get("/projects/{projectID}/branches/{branchID}/film-run-admissions/{runID}", func(w http.ResponseWriter, r *http.Request) {
		if err := textRevisionReadRequest(r); err != nil {
			writeFilmError(w, err)
			return
		}
		scope, err := s.storyScopeFromPath(r, false)
		if err != nil {
			writeFilmError(w, err)
			return
		}
		value, err := s.Repo.FilmRunAdmission(r.Context(), scope, chi.URLParam(r, "runID"))
		if err != nil {
			writeFilmError(w, err)
			return
		}
		s.writeFilmResponse(w, r, scope, http.StatusOK, value)
	})
}
