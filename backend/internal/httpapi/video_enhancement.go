package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func (s *Server) videoEnhancementService() (*media.VideoEnhancementService, error) {
	if s.Store == nil || s.Assets == nil {
		return nil, domain.E("capability_unavailable", "本地视频处理服务不可用")
	}
	return media.NewVideoEnhancementService(s.Store, s.Assets), nil
}

// Register only inside the existing authenticated /api/v1 router. Mutations
// additionally enforce the same fresh-session guard as other media methods.
func (s *Server) registerVideoEnhancements(router chi.Router) {
	router.Get("/creative-video/capabilities", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := Principal(r); !ok {
			fail(w, r, domain.E("unauthorized", "请先登录"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		respond(w, 200, domain.Row{"items": media.VideoEnhancementCapabilities(ctx, media.VideoEnhancementConfigFromEnv()), "limits": domain.Row{"maxInputBytes": 100 << 20, "maxDurationMs": 30000, "maxInputPixels": 2073600, "maxOutputPixels": 8294400, "maxOutputFrames": 1800, "maxProcessedPixels": 2_000_000_000, "wallSeconds": 600, "maxOutputBytes": 100 << 20}, "execution": "local-media-operation"})
	})
	base := "/projects/{projectID}/video-enhancements"
	post := func(fn func(*media.VideoEnhancementService, data.Principal, *http.Request) (media.VideoEnhancementOperation, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p, ok := Principal(r)
			if !ok || !data.CanEdit(p) {
				fail(w, r, domain.E("forbidden", "视频处理需要当前工作室编辑权限"))
				return
			}
			if e := s.textRevisionFreshReply(r); e != nil {
				fail(w, r, e)
				return
			}
			service, e := s.videoEnhancementService()
			if e != nil {
				fail(w, r, e)
				return
			}
			op, e := fn(service, p, r)
			if e != nil {
				fail(w, r, e)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			respond(w, 200, op)
		}
	}
	router.Post(base+"/prepare", post(func(service *media.VideoEnhancementService, p data.Principal, r *http.Request) (media.VideoEnhancementOperation, error) {
		var in media.VideoEnhancementPrepare
		if e := decode(nil, r, &in); e != nil {
			return media.VideoEnhancementOperation{}, e
		}
		return service.Prepare(r.Context(), p, chi.URLParam(r, "projectID"), in)
	}))
	path := base + "/{operationID}"
	router.Get(path, func(w http.ResponseWriter, r *http.Request) {
		p, ok := Principal(r)
		if !ok {
			fail(w, r, domain.E("unauthorized", "请先登录"))
			return
		}
		service, e := s.videoEnhancementService()
		if e != nil {
			fail(w, r, e)
			return
		}
		op, e := service.Get(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "operationID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		respond(w, 200, op)
	})
	router.Post(path+"/execute", post(func(service *media.VideoEnhancementService, p data.Principal, r *http.Request) (media.VideoEnhancementOperation, error) {
		var in struct {
			BranchID       string `json:"branchId"`
			ExpectedDigest string `json:"expectedDigest"`
		}
		if e := decode(nil, r, &in); e != nil {
			return media.VideoEnhancementOperation{}, e
		}
		return service.Execute(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, chi.URLParam(r, "operationID"), in.ExpectedDigest)
	}))
	router.Post(path+"/cancel", post(func(service *media.VideoEnhancementService, p data.Principal, r *http.Request) (media.VideoEnhancementOperation, error) {
		var in struct {
			BranchID string `json:"branchId"`
		}
		if e := decode(nil, r, &in); e != nil {
			return media.VideoEnhancementOperation{}, e
		}
		return service.Cancel(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, chi.URLParam(r, "operationID"))
	}))
}
