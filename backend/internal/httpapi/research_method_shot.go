package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type ResearchMethodShotHTTPV1 struct {
	Plan       data.ResearchMethodShotCommandPlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof              `json:"editLeases,omitempty"`
}

func (s *Server) registerResearchMethodShots(r chi.Router) {
	const run = "/projects/{projectID}/research-methods/invocations/{invocationID}"
	r.Post(run+"/shot-preview", researchPost(s, false, func(r *http.Request, in domain.ResearchMethodShotRequestV1) (any, error) {
		if e := researchPathAction(r, in.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewResearchMethodShotCommand(s.researchContext(r), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(run+"/shot", researchPost(s, true, func(r *http.Request, in ResearchMethodShotHTTPV1) (any, error) {
		if e := researchPathAction(r, in.Plan.Shot.Request.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.ExecuteResearchMethodShotCommand(s.researchContext(r), p, chi.URLParam(r, "projectID"), in.Plan, in.EditLeases)
	}))
	r.Get(run+"/receipts/shot/{messageID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		scope := characterScope(r, r.URL.Query().Get("branchId"))
		ctx := s.researchContext(r)
		out, e := s.Store.ResearchMethodShotCommandReceipt(ctx, p, scope.ProjectID, scope.BranchID, chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
		if e == nil && out.Plan != nil {
			e = s.Store.CheckResearchMethodReadSources(ctx, p, scope.ProjectID, scope.BranchID, out.InvocationID, out.Plan.Shot.Request.Action.ExpectedRevision)
		}
		return out, e
	}))
}
