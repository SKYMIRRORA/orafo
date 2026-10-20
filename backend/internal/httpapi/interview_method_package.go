package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type InterviewPackagePublishHTTPV1 struct {
	Plan       data.InterviewPackagePlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof     `json:"editLeases,omitempty"`
}

func (v *InterviewPackagePublishHTTPV1) UnmarshalJSON(raw []byte) error {
	type p InterviewPackagePublishHTTPV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"plan"})
}
func (s *Server) registerInterviewPackageMethods(r chi.Router) {
	const base = "/projects/{projectID}/interview-methods/invocations/{invocationID}"
	r.Post(base+"/package-preview", researchPost(s, false, func(r *http.Request, in data.InterviewPackageRequestV1) (any, error) {
		if in.InvocationID != chi.URLParam(r, "invocationID") {
			return nil, domain.E("scope_mismatch", "固定包与原制作路径不同")
		}
		return s.interviewLocalService().PreviewPackage(s.interviewContext(r.Context()), characterScope(r, in.BranchID), in, s.AudioDeliveryCompiler)
	}))
	r.Post(base+"/packages", researchPost(s, true, func(r *http.Request, in InterviewPackagePublishHTTPV1) (any, error) {
		if in.Plan.Request.InvocationID != chi.URLParam(r, "invocationID") {
			return nil, domain.E("scope_mismatch", "固定包与原制作路径不同")
		}
		return s.interviewLocalService().PublishPackage(s.interviewContext(r.Context()), characterScope(r, in.Plan.Request.BranchID), in.Plan, in.EditLeases, s.AudioDeliveryCompiler)
	}))
	r.Get(base+"/packages/{operationID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.InterviewPackageReceipt(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	}))
}
