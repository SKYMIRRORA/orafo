package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
)

func writeRunAdmissionError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "private, no-store")
	var rejected *runAdmissionError
	if errors.As(err, &rejected) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{"code": "RUN_CREATE_REJECTED", "message": "原请求已明确拒绝", "admission": rejected.Admission}})
		return
	}
	err = runtimeDomainError(err)
	var e *RuntimeError
	if !errors.As(err, &e) && !errors.Is(err, pgx.ErrNoRows) || e != nil && (e.Code == "RUN_ADMISSION_UNAVAILABLE" || e.Code == "AUTH_UNAVAILABLE") {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": map[string]any{"code": "RUN_ADMISSION_UNAVAILABLE", "message": "原请求暂不可核验；请保留原身份稍后查询"}})
		return
	}
	writeError(w, err)
}
func (s *Service) writeRunAdmissionResponse(w http.ResponseWriter, r *http.Request, scope Scope, status int, value any) {
	w.Header().Set("Cache-Control", "private, no-store")
	raw, err := json.Marshal(publicRuntimeValue(value))
	if err != nil || len(raw) > 4<<20 {
		writeRunAdmissionError(w, runAdmissionUnavailable())
		return
	}
	if err = s.checkStoryOutlineScope(r, scope, false); err != nil {
		writeRunAdmissionError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}

// Peeking does not alter legacy decoding. Presence of admissionVersion always
// opts into strict decoding, including null/unsupported version values.
func (s *Service) protectedImageDispatch(w http.ResponseWriter, r *http.Request) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		writeRunAdmissionError(w, &RuntimeError{"INVALID_JSON", "请求过大或不完整"})
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	if _, ok := fields["admissionVersion"]; !ok {
		return false
	}
	if r.URL.RawQuery != "" {
		writeRunAdmissionError(w, &RuntimeError{"INVALID_JSON", "准入不接受查询参数"})
		return true
	}
	var in ProtectedImageRunRequest
	if err = json.Unmarshal(raw, &in); err != nil {
		writeRunAdmissionError(w, textRevisionDecodeError(err))
		return true
	}
	if err = protectedRequestIdentity(in); err != nil {
		writeRunAdmissionError(w, err)
		return true
	}
	ws, actor, err := s.freshStoryOutlineIdentity(r, true)
	if err != nil {
		writeRunAdmissionError(w, err)
		return true
	}
	scope := Scope{WorkspaceID: ws, ActorID: actor, ProjectID: in.ProjectID, BranchID: in.BranchID}
	if err = s.checkStoryOutlineScope(r, scope, true); err != nil {
		writeRunAdmissionError(w, err)
		return true
	}
	response, err := s.createProtectedImageRun(r.Context(), scope, in)
	if err != nil {
		var rejected *runAdmissionError
		if errors.As(err, &rejected) {
			if fresh := s.checkStoryOutlineScope(r, scope, false); fresh != nil {
				writeRunAdmissionError(w, fresh)
				return true
			}
		}
		writeRunAdmissionError(w, err)
		return true
	}
	s.writeRunAdmissionResponse(w, r, scope, http.StatusAccepted, response)
	return true
}
func (s *Service) runAdmissionRoutes(router chi.Router) {
	router.Get("/projects/{projectID}/branches/{branchID}/run-admissions/{runID}", func(w http.ResponseWriter, r *http.Request) {
		if err := textRevisionReadRequest(r); err != nil {
			writeRunAdmissionError(w, err)
			return
		}
		scope, err := s.storyScopeFromPath(r, false)
		if err != nil {
			writeRunAdmissionError(w, err)
			return
		}
		value, err := s.Repo.RunAdmission(r.Context(), scope, chi.URLParam(r, "runID"))
		if err != nil {
			writeRunAdmissionError(w, err)
			return
		}
		s.writeRunAdmissionResponse(w, r, scope, http.StatusOK, value)
	})
}
