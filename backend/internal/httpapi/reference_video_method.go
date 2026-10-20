package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"strconv"
)

func (s *Server) referenceVideoService() (*harness.ReferenceVideoLocal, error) {
	if s.DomainMethods == nil {
		return nil, domain.E("dependency_unavailable", "原制作服务暂不可用")
	}
	return &harness.ReferenceVideoLocal{Repo: s.DomainMethods.Repo, Store: s.Store, Assets: s.Assets}, nil
}
func referenceVideoPost[T any](s *Server, fn func(*http.Request, T, *harness.ReferenceVideoLocal) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		if !data.CanEdit(p) {
			fail(w, r, domain.E("forbidden", "分析或控制视频需要编辑权限"))
			return
		}
		if e := s.textRevisionFreshReply(r); e != nil {
			fail(w, r, e)
			return
		}
		local, e := s.referenceVideoService()
		if e != nil {
			fail(w, r, e)
			return
		}
		var in T
		if e = decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := fn(r, in, local)
		s.productVisualReply(w, r, harness.ReferenceVideoPublic(out), e)
	}
}
func (s *Server) registerReferenceVideoMethods(router chi.Router) {
	base := "/projects/{projectID}/reference-video-methods"
	router.Post(base+"/source-preview", referenceVideoPost(s, func(r *http.Request, in domain.ReferenceVideoSourceSelectionV1, local *harness.ReferenceVideoLocal) (any, error) {
		return local.Preview(r.Context(), characterScope(r, in.BranchID), in)
	}))
	router.Post(base+"/analyses", referenceVideoPost(s, func(r *http.Request, in harness.CreateReferenceVideoAnalysisV1, local *harness.ReferenceVideoLocal) (any, error) {
		return local.Admit(r.Context(), characterScope(r, in.Request.Source.BranchID), in)
	}))
	path := base + "/analyses/{analysisID}"
	get := func(fn func(*http.Request, *harness.ReferenceVideoLocal) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			local, e := s.referenceVideoService()
			if e != nil {
				s.productVisualReply(w, r, nil, e)
				return
			}
			out, e := fn(r, local)
			s.productVisualReply(w, r, harness.ReferenceVideoPublic(out), e)
		}
	}
	router.Get(base+"/history", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		limit := 20
		if r.URL.Query().Has("limit") {
			v, e := strconv.Atoi(r.URL.Query().Get("limit"))
			if e != nil {
				return nil, domain.E("invalid_argument", "历史页数无效")
			}
			limit = v
		}
		return local.History(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), r.URL.Query().Get("cursor"), limit)
	}))
	router.Get(path+"/operations", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		limit := 50
		if r.URL.Query().Has("limit") {
			v, e := strconv.Atoi(r.URL.Query().Get("limit"))
			if e != nil {
				return nil, domain.E("invalid_argument", "操作页数无效")
			}
			limit = v
		}
		return local.Operations(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"), r.URL.Query().Get("cursor"), limit)
	}))
	router.Get(path+"/admission", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		return local.Admission(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"))
	}))
	router.Get(path, get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		return local.View(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"))
	}))
	router.Get(path+"/review", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		return local.Review(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"))
	}))
	router.Post(path+"/review", referenceVideoPost(s, func(r *http.Request, in domain.ReferenceVideoReviewWriteV1, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.SaveReview(r.Context(), p, characterScope(r, in.BranchID), chi.URLParam(r, "analysisID"), in)
	}))
	router.Get(path+"/review-operations/{operationID}", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.ReviewReceipt(r.Context(), p, characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"), chi.URLParam(r, "operationID"))
	}))
	router.Get(path+"/sounds", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.SoundView(r.Context(), p, characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"))
	}))
	router.Post(path+"/sound-preview", referenceVideoPost(s, func(r *http.Request, in domain.ReferenceVideoSoundRequestV1, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.PreviewSound(r.Context(), p, characterScope(r, in.BranchID), chi.URLParam(r, "analysisID"), in)
	}))
	router.Post(path+"/sounds", referenceVideoPost(s, func(r *http.Request, in domain.ReferenceVideoSoundSubmitV1, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.ApplySound(r.Context(), p, characterScope(r, in.Request.BranchID), chi.URLParam(r, "analysisID"), in)
	}))
	router.Get(path+"/sounds/{commandID}", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.SoundReceipt(r.Context(), p, characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"), chi.URLParam(r, "commandID"))
	}))
	router.Post(path+"/adoption-preview", referenceVideoPost(s, func(r *http.Request, in domain.ReferenceVideoAdoptionRequestV1, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.PreviewAdoption(r.Context(), p, characterScope(r, in.BranchID), chi.URLParam(r, "analysisID"), in)
	}))
	router.Post(path+"/adoptions", referenceVideoPost(s, func(r *http.Request, in domain.ReferenceVideoAdoptionSubmitV1, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.ApplyAdoption(r.Context(), p, characterScope(r, in.Request.BranchID), chi.URLParam(r, "analysisID"), in)
	}))
	router.Get(path+"/adoptions/{commandID}", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		p, _ := Principal(r)
		return local.AdoptionReceipt(r.Context(), p, characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"), chi.URLParam(r, "commandID"))
	}))
	router.Get(path+"/frames/{frameIndex}", func(w http.ResponseWriter, r *http.Request) {
		local, e := s.referenceVideoService()
		if e != nil {
			s.productVisualReply(w, r, nil, e)
			return
		}
		index, e := strconv.Atoi(chi.URLParam(r, "frameIndex"))
		if e != nil {
			fail(w, r, domain.E("invalid_argument", "关键帧索引无效"))
			return
		}
		raw, sha, e := local.Frame(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"), index)
		if e != nil {
			s.productVisualReply(w, r, nil, e)
			return
		}
		if e = s.textRevisionFreshReply(r); e != nil {
			fail(w, r, e)
			return
		}
		p, _ := Principal(r)
		if e = s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("ETag", `"`+sha+`"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	})
	router.Post(path+"/controls", referenceVideoPost(s, func(r *http.Request, in harness.ReferenceVideoControlV1, local *harness.ReferenceVideoLocal) (any, error) {
		return local.Control(r.Context(), characterScope(r, in.BranchID), chi.URLParam(r, "analysisID"), in)
	}))
	router.Get(path+"/controls/{messageID}", get(func(r *http.Request, local *harness.ReferenceVideoLocal) (any, error) {
		return local.ControlReceipt(r.Context(), characterScope(r, r.URL.Query().Get("branchId")), chi.URLParam(r, "analysisID"), chi.URLParam(r, "messageID"))
	}))
}
