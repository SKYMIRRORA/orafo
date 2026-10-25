package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

// Team routes are inside the original authenticated/CSRF middleware. They
// organize people and references; no endpoint here dispatches a model or adopts
// a candidate. Private execution metadata is resolved only under an original
// author identity which the organization transaction has already checked.
func (s *Server) projectTeamResolvers() []data.TeamExecutionResolver {
	if s.DomainMethods == nil || s.DomainMethods.Repo == nil {
		return nil
	}
	return []data.TeamExecutionResolver{s.DomainMethods.ResolveProjectTeamExecution}
}

func teamBranch(r *http.Request) (string, error) {
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(values) != 1 || len(values["branchId"]) != 1 || !domain.ValidID(values.Get("branchId")) {
		return "", domain.E("invalid_argument", "请明确当前项目分支，不接受未知或重复查询字段")
	}
	return values.Get("branchId"), nil
}

func decodeTeamCommand(w http.ResponseWriter, r *http.Request, out *domain.TeamCommand) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	raw, err := io.ReadAll(r.Body)
	if err != nil || !utf8.Valid(raw) || !validDraftJSONUnicode(raw) || rejectDraftDuplicateKeys(raw) != nil {
		return domain.E("invalid_argument", "协作请求须为有效JSON，且不能包含重复字段")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return domain.E("invalid_argument", "协作请求无效或包含未知字段")
	}
	return nil
}

func (s *Server) registerProjectTeam(r chi.Router) {
	r.Get("/projects/{projectID}/team", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		branch, e := teamBranch(r)
		if e != nil {
			fail(w, r, e)
			return
		}
		v, e := s.Store.ProjectTeam(r.Context(), p, chi.URLParam(r, "projectID"), branch, s.projectTeamResolvers()...)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		respond(w, http.StatusOK, v)
	})
	r.Post("/projects/{projectID}/team/commands", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.TeamCommand
		if e := decodeTeamCommand(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		v, e := s.Store.ExecuteTeamCommand(r.Context(), p, chi.URLParam(r, "projectID"), in, s.projectTeamResolvers()...)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		respond(w, http.StatusOK, v)
	})
	r.Get("/projects/{projectID}/team/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		branch, e := teamBranch(r)
		if e != nil {
			fail(w, r, e)
			return
		}
		v, e := s.Store.TeamCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), branch, chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		respond(w, http.StatusOK, v)
	})
	r.Get("/projects/{projectID}/team/executions", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		project := chi.URLParam(r, "projectID")
		if !domain.ValidID(project) {
			fail(w, r, domain.E("invalid_argument", "项目身份无效"))
			return
		}
		branch, e := teamBranch(r)
		if e != nil {
			fail(w, r, e)
			return
		}
		// Never accept a producerActor query parameter from the caller.
		if e = s.Store.CheckProject(r.Context(), p, project); e != nil {
			fail(w, r, e)
			return
		}
		if s.DomainMethods == nil || s.DomainMethods.Repo == nil {
			fail(w, r, domain.E("capability_unavailable", "生产执行服务尚未配置，原有协作事项仍可使用"))
			return
		}
		v, e := s.DomainMethods.Repo.ListProjectCollaborationPlans(r.Context(), harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}, 50)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		respond(w, http.StatusOK, v)
	})
}
