package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/media"
)

type LongVideoMethodAdoptHTTPV1 struct {
	Plan       data.LongVideoMethodAdoptionPlanV1 `json:"plan"`
	EditLeases []domain.EditLeaseProof            `json:"editLeases,omitempty"`
}

func (v *LongVideoMethodAdoptHTTPV1) UnmarshalJSON(raw []byte) error {
	type plain LongVideoMethodAdoptHTTPV1
	return domain.StrictFilmJSON(raw, (*plain)(v), []string{"plan"})
}

func (s *Server) registerLongVideoMethods(r chi.Router) {
	s.registerLongVideoCovers(r)
	s.registerLongVideoPackages(r)
	s.registerLongVideoMethodHistory(r)
	const base = "/projects/{projectID}/long-video-methods"
	const inv = base + "/invocations/{invocationID}"
	r.Post(base+"/source-preview", researchPost(s, false, func(r *http.Request, in domain.LongVideoMethodSourcePreviewRequestV1) (any, error) {
		p, _ := Principal(r)
		return s.Store.PreviewLongVideoMethodSource(data.WithLongVideoMethodMediaVerifier(r.Context(), media.LongVideoSourceVerifier(s.Assets)), p, chi.URLParam(r, "projectID"), in)
	}))
	r.Post(base+"/preview", researchPost(s, false, func(r *http.Request, in harness.LongVideoMethodInvocationRequestV1) (any, error) {
		return s.DomainMethods.Repo.PreviewLongVideoMethodInvocation(r.Context(), characterScope(r, in.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Post(base+"/invocations", researchPost(s, true, func(r *http.Request, in harness.CreateLongVideoMethodInvocationV1) (any, error) {
		return s.DomainMethods.Repo.CreateLongVideoMethodInvocation(r.Context(), characterScope(r, in.Request.BranchID), in, s.DomainMethods.Gateway)
	}))
	r.Get(inv+"/admission", researchGet(s, func(r *http.Request) (any, error) {
		return s.DomainMethods.Repo.LongVideoMethodAdmission(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "invocationID"))
	}))
	r.Get(inv, researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.LongVideoMethodState(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"))
	}))
	r.Get(inv+"/receipts/{messageID}", researchGet(s, func(r *http.Request) (any, error) {
		p, _ := Principal(r)
		return s.Store.LongVideoMethodReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "invocationID"), chi.URLParam(r, "messageID"))
	}))
	path := func(r *http.Request, a domain.LongVideoMethodActionV1) error {
		if a.InvocationID != chi.URLParam(r, "invocationID") {
			return domain.E("scope_mismatch", "原视频方法与路径不一致")
		}
		return a.Validate()
	}
	r.Post(inv+"/actions", researchPost(s, true, func(r *http.Request, a domain.LongVideoMethodActionV1) (any, error) {
		if e := path(r, a); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		if a.Kind == "resume" {
			state, e := s.Store.LongVideoMethodState(r.Context(), p, chi.URLParam(r, "projectID"), a.BranchID, a.InvocationID)
			if e != nil {
				return nil, e
			}
			run, e := s.DomainMethods.Repo.Get(r.Context(), state.RunID)
			if e != nil {
				return nil, e
			}
			_, config, e := s.DomainMethods.Gateway.DomainMethodConfiguration("text.generate")
			if e != nil {
				return nil, e
			}
			if run.LongVideoMethodStructure == nil || config != run.LongVideoMethodStructure.ConfigurationID {
				return nil, domain.E("long_video_method_changed", "原文字服务配置已经变化，不能继续派发")
			}
		}
		return s.Store.LongVideoMethodAction(data.WithLongVideoMethodMediaVerifier(r.Context(), media.LongVideoSourceVerifier(s.Assets)), p, chi.URLParam(r, "projectID"), a)
	}))
	r.Post(inv+"/adoption-preview", researchPost(s, false, func(r *http.Request, a domain.LongVideoMethodActionV1) (any, error) {
		if e := path(r, a); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.PreviewLongVideoMethodAdoption(data.WithLongVideoMethodMediaVerifier(r.Context(), media.LongVideoSourceVerifier(s.Assets)), p, chi.URLParam(r, "projectID"), a)
	}))
	r.Post(inv+"/adopt", researchPost(s, true, func(r *http.Request, in LongVideoMethodAdoptHTTPV1) (any, error) {
		if e := path(r, in.Plan.Action); e != nil {
			return nil, e
		}
		p, _ := Principal(r)
		return s.Store.AdoptLongVideoMethod(data.WithLongVideoMethodMediaVerifier(r.Context(), media.LongVideoSourceVerifier(s.Assets)), p, chi.URLParam(r, "projectID"), in.Plan, in.EditLeases)
	}))
}
