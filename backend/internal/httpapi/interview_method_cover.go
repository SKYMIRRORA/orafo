package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func (s *Server) interviewLocalService() *harness.InterviewLocal {
	if s.InterviewLocal != nil {
		return s.InterviewLocal
	}
	if s.DomainMethods == nil {
		return nil
	}
	return &harness.InterviewLocal{Repo: s.DomainMethods.Repo, Store: s.Store, Assets: s.Assets, SourceArchiveBuilder: s.buildArchiveFile}
}
func (s *Server) registerInterviewCoverMethods(r chi.Router) {
	s.registerInterviewPackageMethods(r)
	const base = "/projects/{projectID}/interview-methods/invocations/{invocationID}"
	path := func(r *http.Request, id string) error {
		if id != chi.URLParam(r, "invocationID") {
			return domain.E("scope_mismatch", "封面与原制作路径不同")
		}
		return nil
	}
	r.Post(base+"/cover-preview", researchPost(s, false, func(r *http.Request, in harness.InterviewCoverRequestV1) (any, error) {
		if e := path(r, in.InvocationID); e != nil {
			return nil, e
		}
		return s.interviewLocalService().PreviewCover(s.interviewContext(r.Context()), characterScope(r, in.BranchID), in)
	}))
	r.Post(base+"/covers", researchPost(s, true, func(r *http.Request, in harness.InterviewCoverPlanV1) (any, error) {
		if e := path(r, in.Request.InvocationID); e != nil {
			return nil, e
		}
		return s.interviewLocalService().CreateCover(s.interviewContext(r.Context()), characterScope(r, in.Request.BranchID), in)
	}))
	r.Get(base+"/covers/{operationID}", researchGet(s, func(r *http.Request) (any, error) {
		return s.interviewLocalService().Cover(s.interviewContext(r.Context()), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	}))
	r.Post(base+"/cover-review-preview", researchPost(s, false, func(r *http.Request, in harness.InterviewCoverReviewPreviewRequestV1) (any, error) {
		if e := path(r, in.InvocationID); e != nil {
			return nil, e
		}
		return s.interviewLocalService().PreviewCoverReview(s.interviewContext(r.Context()), characterScope(r, in.BranchID), in)
	}))
	r.Post(base+"/cover-reviews", researchPost(s, true, func(r *http.Request, in harness.InterviewCoverReviewRequestV1) (any, error) {
		if e := path(r, in.Plan.Request.InvocationID); e != nil {
			return nil, e
		}
		return s.interviewLocalService().ReviewCover(s.interviewContext(r.Context()), characterScope(r, in.Plan.Request.BranchID), in)
	}))
	r.Get(base+"/cover-reviews/{operationID}", researchGet(s, func(r *http.Request) (any, error) {
		return s.interviewLocalService().CoverReview(s.interviewContext(r.Context()), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	}))
}
