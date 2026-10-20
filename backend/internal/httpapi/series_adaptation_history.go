package httpapi

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"strconv"
)

func (s *Server) registerSeriesAdaptationHistory(r chi.Router) {
	for _, records := range []bool{false, true} {
		path := "/projects/{projectID}/series-adaptations/history"
		if records {
			path = "/projects/{projectID}/series-adaptations/{invocationID}/records"
		}
		records := records
		r.Get(path, func(w http.ResponseWriter, r *http.Request) {
			scope, e := s.seriesHistoryReadScope(r, records)
			if e != nil {
				seriesHTTPError(w, r, e)
				return
			}
			limit := 20
			if raw := r.URL.Query().Get("limit"); raw != "" {
				limit, e = strconv.Atoi(raw)
				if e != nil || limit < 1 || limit > 50 {
					seriesHTTPError(w, r, domain.E("invalid", "每页可读取1至50项原记录"))
					return
				}
			}
			if records {
				v, e := s.DomainMethods.Repo.SeriesAdaptationHistoryRecords(s.seriesContext(r.Context()), scope, chi.URLParam(r, "invocationID"), r.URL.Query().Get("cursor"), r.URL.Query().Get("expectedDigest"), limit)
				s.seriesReply(w, r, v, e)
			} else {
				v, e := s.DomainMethods.Repo.SeriesAdaptationHistory(s.seriesContext(r.Context()), scope, r.URL.Query().Get("cursor"), limit)
				s.seriesReply(w, r, v, e)
			}
		})
	}
}

func (s *Server) seriesHistoryReadScope(r *http.Request, records bool) (harness.Scope, error) {
	if records {
		return s.seriesReadScope(r)
	}
	p, _ := Principal(r)
	scope := harness.Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: chi.URLParam(r, "projectID"), BranchID: r.URL.Query().Get("branchId")}
	if !domain.ValidProjectRecipeID(scope.ProjectID) || !domain.ValidProjectRecipeID(scope.BranchID) {
		return scope, domain.E("invalid_argument", "请选择明确项目和方案")
	}
	if s.DomainMethods == nil {
		return scope, errors.New("original runtime unavailable")
	}
	return scope, nil
}
