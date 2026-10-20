package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerResearchMethodRefresh(r chi.Router) {
	const run = "/projects/{projectID}/research-methods/invocations/{invocationID}"
	r.Post(run+"/refresh-preview", researchPost(s, false, func(r *http.Request, in domain.ResearchMethodRefreshRequestV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewResearchMethodRefresh(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(run+"/refresh", researchPost(s, true, func(r *http.Request, in data.ResearchMethodRefreshPlanV1) (any, error) {
		if e := researchPathAction(r, in.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.CommitResearchMethodRefresh(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Get(run+"/receipts/refresh/{messageID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		scope := characterScope(r, r.URL.Query().Get("branchId"))
		ctx := s.researchContext(r)
		out, e := s.Store.ResearchMethodRefreshReceipt(ctx, p, scope.ProjectID, scope.BranchID, chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
		if e == nil && out.Plan != nil {
			e = s.Store.CheckResearchMethodRefreshRead(ctx, p, scope.ProjectID, *out.Plan)
		}
		return out, e
	}))
}
