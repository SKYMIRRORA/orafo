package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/media"
)

type InterviewMethodAdoptHTTPV1 struct {
	Plan       data.InterviewMethodAdoptionPlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof            `json:"editLeases,omitempty"`
}

func (v *InterviewMethodAdoptHTTPV1) UnmarshalJSON(raw []byte) error {
	type plain InterviewMethodAdoptHTTPV1
	return domain.StrictFilmJSON(raw, (*plain)(v), []string{"plan"})
}

func (s *Server) interviewContext(ctx context.Context) context.Context {
	return data.WithInterviewMethodMediaVerifier(ctx, media.InterviewSourceVerifier(s.Assets))
}
func (s *Server) registerInterviewMethods(r chi.Router) {
	s.registerInterviewMethodHistory(r)
	s.registerInterviewCoverMethods(r)
	if s.DomainMethods != nil && s.DomainMethods.Repo != nil {
		s.DomainMethods.Repo.InterviewMediaVerifier = media.InterviewSourceVerifier(s.Assets)
	}
	const base = "/projects/{projectID}/interview-methods"
	const inv = base + "/invocations/{invocationID}"
	r.Post(base+"/source-preview", researchPost(s, false, func(r *http.Request, in data.InterviewSourcePreviewRequestV1) (any, error) {
		p, _ := Principal(r)
		return s.Store.PreviewInterviewMethodSource(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(base+"/preview", researchPost(s, false, func(r *http.Request, in harness.InterviewMethodInvocationRequestV1) (any, error) {
		return s.DomainMethods.Repo.PreviewInterviewMethodInvocation(s.interviewContext(r.Context()), characterScope(r, in.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Post(base+"/invocations", researchPost(s, true, func(r *http.Request, in harness.CreateInterviewMethodInvocationV1) (any, error) {
		return s.DomainMethods.Repo.CreateInterviewMethodInvocation(s.interviewContext(r.Context()), characterScope(r, in.Request.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Get(inv+"/admission", researchGet(s, func(r *http.Request) (any, error) {
		return s.DomainMethods.Repo.InterviewMethodAdmission(s.interviewContext(r.Context()), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
	}))
	r.Get(inv, researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.InterviewMethodState(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"))
	}))
	r.Get(inv+"/receipts/{messageID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.InterviewMethodReceipt(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
	}))
	path := func(r *http.Request, a domain.InterviewMethodActionV1) error {
		if a.InvocationID != chi.URLParam(r, "invocationID") {
			return domain.E("scope_mismatch", "原节目方法与路径不一致")
		}
		return a.Validate()
	}
	r.Post(inv+"/actions", researchPost(s, true, func(r *http.Request, a domain.InterviewMethodActionV1) (any, error) {
		if e := path(r, a); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		if a.Kind == "resume" {
			state, e := s.Store.InterviewMethodState(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), a.BranchID, a.InvocationID)
			if e != nil {
				return nil, e
			}
			run, e := s.DomainMethods.Repo.Get(s.interviewContext(r.Context()), state.RunID)
			if e != nil {
				return nil, e
			}
			_, config, e := s.DomainMethods.Gateway.DomainMethodConfiguration("text.generate")
			if e != nil {
				return nil, e
			}
			if run.InterviewMethodProgram == nil || config != run.InterviewMethodProgram.ConfigurationID {
				return nil, domain.E("interview_method_changed", "原文字服务配置已经变化，不能继续派发")
			}
		}
		return s.Store.InterviewMethodAction(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), a)
	}))
	r.Post(inv+"/adoption-preview", researchPost(s, false, func(r *http.Request, a domain.InterviewMethodActionV1) (any, error) {
		if e := path(r, a); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewInterviewMethodAdoption(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), a)
	}))
	r.Post(inv+"/adopt", researchPost(s, true, func(r *http.Request, in InterviewMethodAdoptHTTPV1) (any, error) {
		if e := path(r, in.Plan.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.AdoptInterviewMethod(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), in.Plan, in.EditLeases)
	}))
	r.Post(inv+"/audio-preview", researchPost(s, false, func(r *http.Request, in data.InterviewMethodAudioPreviewRequestV1) (any, error) {
		if in.InvocationID != chi.URLParam(r, "invocationID") {
			return nil, domain.E("scope_mismatch", "声音预览与原方法路径不同")
		}
		p, _ := Principal(r)
		return s.Store.PreviewInterviewMethodAudio(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), in, s.AudioDeliveryCompiler)
	}))
	r.Post(inv+"/audio", researchPost(s, true, func(r *http.Request, in data.InterviewMethodAudioPlanV1) (any, error) {
		if in.Request.InvocationID != chi.URLParam(r, "invocationID") {
			return nil, domain.E("scope_mismatch", "声音制作与原方法路径不同")
		}
		p, _ := Principal(r)
		ctx := s.interviewContext(r.Context())
		project := chi.URLParam(r, "projectID")
		old, e := s.Store.InterviewMethodAudio(ctx, p, project, in.Request.BranchID, in.Request.InvocationID, in.Request.OperationID)
		if e != nil {
			return nil, e
		}
		if old.State == "not_found" {
			if s.AudioDeliveryReady == nil {
				return nil, domain.E("capability_unavailable", "原音频任务服务尚未就绪")
			}
			if e = s.AudioDeliveryReady(ctx); e != nil {
				return nil, e
			}
		}
		return s.Store.AcceptInterviewMethodAudio(ctx, p, project, in, s.AudioDeliveryCompiler)
	}))
	r.Get(inv+"/audio/{operationID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.InterviewMethodAudio(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	}))
	r.Post(inv+"/audio-review-preview", researchPost(s, false, func(r *http.Request, in data.InterviewAudioReviewPreviewRequestV1) (any, error) {
		if in.InvocationID != chi.URLParam(r, "invocationID") {
			return nil, domain.E("scope_mismatch", "声音核对与原制作路径不同")
		}
		p, _ := Principal(r)
		return s.Store.PreviewInterviewAudioReview(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), in, s.AudioDeliveryCompiler)
	}))
	r.Post(inv+"/audio-reviews", researchPost(s, true, func(r *http.Request, in data.InterviewAudioReviewRequestV1) (any, error) {
		if in.Plan.Request.InvocationID != chi.URLParam(r, "invocationID") {
			return nil, domain.E("scope_mismatch", "声音核对与原制作路径不同")
		}
		p, _ := Principal(r)
		return s.Store.ReviewInterviewAudio(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), in, s.AudioDeliveryCompiler)
	}))
	r.Get(inv+"/audio-reviews/{operationID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.InterviewAudioReview(s.interviewContext(r.Context()), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "operationID"))
	}))
}
