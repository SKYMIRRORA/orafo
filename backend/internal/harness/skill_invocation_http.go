package harness

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func writeInvocationError(w http.ResponseWriter, e error) {
	w.Header().Set("Cache-Control", "private, no-store")
	var re *RuntimeError
	if errors.As(e, &re) && re.Code == "AUTH_UNAVAILABLE" {
		writeJSON(w, 503, map[string]any{"error": map[string]any{"code": "AUTH_UNAVAILABLE", "message": "方法访问暂不可核验，请保留原记录稍后查询"}})
		return
	}
	if !errors.As(e, &re) && !errors.Is(e, pgx.ErrNoRows) {
		writeJSON(w, 503, map[string]any{"error": map[string]any{"code": "METHOD_INVOCATION_UNAVAILABLE", "message": "原方法记录暂不可核验，请保留原身份稍后查询"}})
		return
	}
	writeError(w, e)
}
func (s *Service) invocationHTTPScope(r *http.Request, branch string) (Scope, error) {
	workspace, actor, e := s.access(r, chi.URLParam(r, "projectID"))
	if e != nil {
		return Scope{}, e
	}
	scope := Scope{WorkspaceID: workspace, ActorID: actor, ProjectID: chi.URLParam(r, "projectID"), BranchID: branch}
	if e = s.checkStoryOutlineScope(r, scope, r.Method != http.MethodGet); e != nil {
		return scope, e
	}
	return scope, nil
}
func (s *Service) writeInvocationResponse(w http.ResponseWriter, r *http.Request, scope Scope, status int, v any) {
	w.Header().Set("Cache-Control", "private, no-store")
	// These bounded DTOs have no provider job/configuration secrets. Their user
	// slot names are semantic data and must exactly match canonicalRequest; the
	// generic Run redactor would erase legitimate slots with internal-like names.
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > 4<<20 {
		writeInvocationError(w, errors.New("response unavailable"))
		return
	}
	if e = s.checkStoryOutlineScope(r, scope, false); e != nil {
		writeInvocationError(w, e)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(raw, '\n'))
}
func (s *Service) skillInvocationRoutes(router chi.Router) {
	router.Post("/projects/{projectID}/skill-invocation-preview", func(w http.ResponseWriter, r *http.Request) {
		var in SkillInvocationRequestV1
		if e := decodeJSON(w, r, &in); e != nil {
			writeInvocationError(w, e)
			return
		}
		scope, e := s.invocationHTTPScope(r, in.BranchID)
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		preview, e := s.Repo.PreviewSkillInvocation(r.Context(), scope, in, s.Gateway)
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		s.writeInvocationResponse(w, r, scope, 200, preview)
	})
	router.Post("/projects/{projectID}/skill-invocations", func(w http.ResponseWriter, r *http.Request) {
		var in CreateSkillInvocationV1
		if e := decodeJSON(w, r, &in); e != nil {
			writeInvocationError(w, e)
			return
		}
		scope, e := s.invocationHTTPScope(r, in.Request.BranchID)
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		admission, e := s.Repo.CreateSkillInvocation(r.Context(), scope, in, s.Gateway)
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		if admission.State == "rejected" {
			s.writeInvocationResponse(w, r, scope, 409, struct {
				Admission SkillInvocationAdmissionV1 `json:"admission"`
			}{admission})
			return
		}
		invocation, e := s.Repo.SkillInvocation(r.Context(), scope, in.Request.InvocationID)
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		s.writeInvocationResponse(w, r, scope, 202, struct {
			Admission  SkillInvocationAdmissionV1 `json:"admission"`
			Invocation SkillInvocationV1          `json:"invocation"`
		}{admission, invocation})
	})
	prefix := "/projects/{projectID}/branches/{branchID}"
	router.Get(prefix+"/skill-invocation-admissions/{invocationID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.invocationHTTPScope(r, chi.URLParam(r, "branchID"))
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		receipt, e := s.Repo.SkillInvocationAdmission(r.Context(), scope, chi.URLParam(r, "invocationID"))
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		s.writeInvocationResponse(w, r, scope, 200, receipt)
	})
	router.Get(prefix+"/skill-invocations/{invocationID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.invocationHTTPScope(r, chi.URLParam(r, "branchID"))
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		invocation, e := s.Repo.SkillInvocation(r.Context(), scope, chi.URLParam(r, "invocationID"))
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		s.writeInvocationResponse(w, r, scope, 200, invocation)
	})
	router.Post(prefix+"/skill-invocations/{invocationID}/inputs", func(w http.ResponseWriter, r *http.Request) {
		var in SkillInvocationInputV1
		if e := decodeJSON(w, r, &in); e != nil {
			writeInvocationError(w, e)
			return
		}
		if in.InvocationID != chi.URLParam(r, "invocationID") {
			writeInvocationError(w, invocationError("METHOD_INPUT_INVALID", "原方法身份不匹配"))
			return
		}
		scope, e := s.invocationHTTPScope(r, chi.URLParam(r, "branchID"))
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		receipt, e := s.Repo.AcceptSkillInvocationInput(r.Context(), scope, in)
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		s.writeInvocationResponse(w, r, scope, 202, receipt)
	})
	router.Get(prefix+"/skill-invocations/{invocationID}/inputs/{messageID}", func(w http.ResponseWriter, r *http.Request) {
		scope, e := s.invocationHTTPScope(r, chi.URLParam(r, "branchID"))
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		receipt, e := s.Repo.SkillInvocationInput(r.Context(), scope, chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
		if e != nil {
			writeInvocationError(w, e)
			return
		}
		s.writeInvocationResponse(w, r, scope, 200, receipt)
	})
}
