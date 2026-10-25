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

func (s *Server) ugcLipsyncService() (*media.UgcLipsyncService, error) {
	if s.Store == nil || s.Assets == nil {
		return nil, domain.E("capability_unavailable", "本地口型同步服务不可用")
	}
	return media.NewUgcLipsyncService(s.Store, s.Assets), nil
}

// Register only inside the existing authenticated /api/v1 router. Mutations
// additionally enforce the same fresh-session guard as other media methods.
func (s *Server) registerUgcLipsync(router chi.Router) {
	router.Get("/ugc-lipsync/capabilities", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := Principal(r); !ok {
			fail(w, r, domain.E("unauthorized", "请先登录"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		respond(w, 200, media.UgcLipsyncCapabilities(ctx, media.UgcLipsyncConfigFromEnv()))
	})
	base := "/projects/{projectID}/ugc-lipsync"
	post := func(fn func(*media.UgcLipsyncService, data.Principal, *http.Request) (media.UgcLipsyncOperation, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p, ok := Principal(r)
			if !ok || !data.CanEdit(p) {
				fail(w, r, domain.E("forbidden", "口型同步需要当前工作室编辑权限"))
				return
			}
			if e := s.textRevisionFreshReply(r); e != nil {
				fail(w, r, e)
				return
			}
			service, e := s.ugcLipsyncService()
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
	router.Post(base+"/prepare", post(func(service *media.UgcLipsyncService, p data.Principal, r *http.Request) (media.UgcLipsyncOperation, error) {
		var in media.UgcLipsyncPrepare
		if e := decode(nil, r, &in); e != nil {
			return media.UgcLipsyncOperation{}, e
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
		service, e := s.ugcLipsyncService()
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
	router.Post(path+"/execute", post(func(service *media.UgcLipsyncService, p data.Principal, r *http.Request) (media.UgcLipsyncOperation, error) {
		var in struct {
			BranchID       string `json:"branchId"`
			ExpectedDigest string `json:"expectedDigest"`
		}
		if e := decode(nil, r, &in); e != nil {
			return media.UgcLipsyncOperation{}, e
		}
		return service.Execute(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, chi.URLParam(r, "operationID"), in.ExpectedDigest)
	}))
	router.Post(path+"/cancel", post(func(service *media.UgcLipsyncService, p data.Principal, r *http.Request) (media.UgcLipsyncOperation, error) {
		var in struct {
			BranchID string `json:"branchId"`
		}
		if e := decode(nil, r, &in); e != nil {
			return media.UgcLipsyncOperation{}, e
		}
		return service.Cancel(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, chi.URLParam(r, "operationID"))
	}))
}
