package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func (s *Server) longVideoCoverService() (*harness.LongVideoLocal, error) {
	if s.LongVideoMethods == nil {
		return nil, domain.E("long_video_cover_unavailable", "固定封面服务尚未配置")
	}
	return s.LongVideoMethods, nil
}
func (s *Server) registerLongVideoCovers(r chi.Router) {
	const inv = "/projects/{projectID}/long-video-methods/invocations/{invocationID}"
	match := func(r *http.Request, id string) error {
		if id != chi.URLParam(r, "invocationID") {
			return domain.E("scope_mismatch", "封面原制作与路径不同")
		}
		return nil
	}
	r.Post(inv+"/cover-preview", researchPost(s, false, func(r *http.Request, in harness.LongVideoCoverRequestV1) (any, error) {
		if e := match(r, in.InvocationID); e != nil {
			return nil, e
		}
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.PreviewCover(r.Context(), characterScope(r, in.BranchID), in)
	}))
	r.Post(inv+"/covers", researchPost(s, true, func(r *http.Request, in harness.LongVideoCoverPlanV1) (any, error) {
		if e := match(r, in.Request.InvocationID); e != nil {
			return nil, e
		}
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.CreateCover(r.Context(), characterScope(r, in.Request.BranchID), in)
	}))
	r.Get(inv+"/covers", researchGet(s, func(r *http.Request) (any, error) {
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.Covers(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
	}))
	r.Get(inv+"/covers/{operationID}", researchGet(s, func(r *http.Request) (any, error) {
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.Cover(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	}))
	r.Post(inv+"/cover-review-preview", researchPost(s, false, func(r *http.Request, in harness.LongVideoCoverReviewPreviewRequestV1) (any, error) {
		if e := match(r, in.InvocationID); e != nil {
			return nil, e
		}
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.PreviewCoverReview(r.Context(), characterScope(r, in.BranchID), in)
	}))
	r.Post(inv+"/cover-reviews", researchPost(s, true, func(r *http.Request, in harness.LongVideoCoverReviewRequestV1) (any, error) {
		if e := match(r, in.Plan.Request.InvocationID); e != nil {
			return nil, e
		}
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.ReviewCover(r.Context(), characterScope(r, in.Plan.Request.BranchID), in)
	}))
	r.Get(inv+"/cover-reviews/{operationID}", researchGet(s, func(r *http.Request) (any, error) {
		local, e := s.longVideoCoverService()
		if e != nil {
			return nil, e
		}
		return local.LookupCoverReview(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	}))
}
