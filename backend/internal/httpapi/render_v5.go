package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"time"
)

// Called after the versioned /render decoder has checked a single exact object.
func (s *Server) AcceptRenderV5(w http.ResponseWriter, r *http.Request, id string, identity data.RenderRequestIdentity) {
	p, ok := Principal(r)
	if !ok {
		return
	}
	project := chi.URLParam(r, "projectID")
	ctx, done := context.WithTimeout(r.Context(), 25*time.Second)
	defer done()
	prior, e := s.Store.FindRenderRequestV5(ctx, p, project, id, identity)
	if e != nil {
		fail(w, r, e)
		return
	}
	reply := func(v data.ExistingRender) {
		body := domain.DecodeRow(v)
		body["statusUrl"] = "/api/v1/projects/" + project + "/render/" + id
		w.Header().Set("Cache-Control", "no-store")
		respond(w, 202, body)
	}
	if prior != nil {
		reply(*prior)
		return
	}
	if s.RenderV5Ready == nil {
		fail(w, r, domain.E("capability_unavailable", "V5图片运动执行服务尚未就绪"))
		return
	}
	if e = s.RenderV5Ready(ctx); e != nil {
		fail(w, r, e)
		return
	}
	reject := func(cause error) {
		prior, er := s.Store.RejectRenderPlanV5(ctx, p, project, id, identity, cause)
		if er != nil {
			fail(w, r, er)
			return
		}
		if prior != nil {
			reply(*prior)
			return
		}
		fail(w, r, cause)
	}
	snap, plan, e := s.Media.CompileV5(ctx, p, project, identity.BranchID, media.Options{Mode: identity.Mode, Width: identity.Width, Height: identity.Height})
	if e != nil {
		reject(renderPlanReadError(e))
		return
	}
	accepted, e := s.Store.AcceptRenderPlanV5(ctx, p, id, snap, plan, identity)
	if e != nil {
		reject(e)
		return
	}
	reply(accepted)
}
func (s *Server) cancelRenderV5(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "取消V5导出不接受额外查询参数"))
		return
	}
	var body data.RenderCancelRequestV5
	if e := decodeAudioDelivery(w, r, &body, []string{"actorId", "workspaceId", "branchId", "expectedPlanDigest"}, false); e != nil {
		fail(w, r, domain.E("invalid_argument", "V5取消请求须明确包含四个固定身份字段，不接受重复、额外字段或多个对象"))
		return
	}
	p, _ := Principal(r)
	out, e := s.Store.CancelRenderV5(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID"), body)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, 200, out)
}
