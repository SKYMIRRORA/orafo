package httpapi

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func (s *Server) layerAnimationService() (*media.LayerAnimationService, error) {
	if s.Store == nil || s.Assets == nil {
		return nil, domain.E("capability_unavailable", "画板动画服务不可用")
	}
	renderer, _ := media.LayerAnimationRendererFromEnv()
	return &media.LayerAnimationService{Store: s.Store, Assets: s.Assets, Renderer: renderer}, nil
}
func (s *Server) registerLayerAnimations(router chi.Router) {
	router.Get("/layer-animations/capabilities", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if _, ok := Principal(r); !ok {
			fail(w, r, domain.E("unauthorized", "请先登录"))
			return
		}
		service, err := s.layerAnimationService()
		available := false
		reason := "需要实际固定的画板Canvas运行包、FFmpeg和FFprobe"
		if err == nil {
			_, err = service.Renderer.Profile(r.Context())
			if err == nil {
				available = true
				reason = "仅画板逐层位置、旋转、透明度的线性关键帧动画；不包含角色骨骼或自动口型"
			}
		}
		respond(w, 200, domain.Row{"available": available, "reason": reason, "engine": domain.LayerAnimationEngineV1, "execution": "deterministic_local_tool", "limits": domain.Row{"maxDurationTick": 5000, "maxPixels": 2073600, "maxLayers": 64, "maxTracks": 16, "fps": []int{12, 24}}})
	})
	base := "/projects/{projectID}/layer-animations"
	router.Get("/projects/{projectID}/layer-animation-designs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		p, ok := Principal(r)
		if !ok {
			fail(w, r, domain.E("unauthorized", "请先登录"))
			return
		}
		for key, values := range r.URL.Query() {
			if key != "branchId" || len(values) != 1 {
				fail(w, r, domain.E("invalid_argument", "动画来源查询参数无效"))
				return
			}
		}
		service, err := s.layerAnimationService()
		if err != nil {
			fail(w, r, err)
			return
		}
		rows, err := service.Designs(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, domain.Row{"designs": rows})
	})
	handle := func(write bool, fn func(*media.LayerAnimationService, data.Principal, *http.Request) (domain.LayerAnimationRunV1, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			p, ok := Principal(r)
			if !ok {
				fail(w, r, domain.E("unauthorized", "请先登录"))
				return
			}
			if write {
				r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
				if !data.CanEdit(p) {
					fail(w, r, domain.E("forbidden", "只读身份不能制作动画"))
					return
				}
				if err := s.textRevisionFreshReply(r); err != nil {
					fail(w, r, err)
					return
				}
			}
			service, err := s.layerAnimationService()
			if err != nil {
				fail(w, r, err)
				return
			}
			op, err := fn(service, p, r)
			if errors.Is(err, pgx.ErrNoRows) {
				err = domain.E("not_found", "原动画任务未找到")
			}
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, op)
		}
	}
	router.Post(base, handle(true, func(service *media.LayerAnimationService, p data.Principal, r *http.Request) (domain.LayerAnimationRunV1, error) {
		var in domain.LayerAnimationRequestV1
		if err := decode(nil, r, &in); err != nil {
			return domain.LayerAnimationRunV1{}, err
		}
		return service.Prepare(r.Context(), p, chi.URLParam(r, "projectID"), in)
	}))
	router.Get(base+"/{operationID}", handle(false, func(service *media.LayerAnimationService, p data.Principal, r *http.Request) (domain.LayerAnimationRunV1, error) {
		for key, values := range r.URL.Query() {
			if key != "branchId" || len(values) != 1 {
				return domain.LayerAnimationRunV1{}, domain.E("invalid_argument", "动画查询参数无效")
			}
		}
		return service.Get(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "operationID"))
	}))
	for _, action := range []string{"execute", "cancel"} {
		action := action
		router.Post(base+"/{operationID}/"+action, handle(true, func(service *media.LayerAnimationService, p data.Principal, r *http.Request) (domain.LayerAnimationRunV1, error) {
			var in struct {
				BranchID       string `json:"branchId"`
				ExpectedDigest string `json:"expectedDigest"`
			}
			if err := decode(nil, r, &in); err != nil {
				return domain.LayerAnimationRunV1{}, err
			}
			if action == "cancel" {
				return service.Cancel(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, chi.URLParam(r, "operationID"))
			}
			return service.Execute(r.Context(), p, chi.URLParam(r, "projectID"), in.BranchID, chi.URLParam(r, "operationID"), in.ExpectedDigest)
		}))
	}
}
