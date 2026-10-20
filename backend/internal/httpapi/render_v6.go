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

// Shared by the real versioned endpoint and its integration harness. This is
// the V6 wire decoder; callers cannot substitute another version or silently
// drop extra fields. The outer endpoint also limits its read to 8192 bytes.
func (s *Server) AcceptRenderV6Request(w http.ResponseWriter, r *http.Request, raw []byte) {
	var in struct {
		ID                 string `json:"id"`
		SchemaVersion      int    `json:"schemaVersion"`
		BranchID           string `json:"branchId"`
		ExpectedPlanDigest string `json:"expectedPlanDigest"`
		Mode               string `json:"mode,omitempty"`
		Width              int    `json:"width,omitempty"`
		Height             int    `json:"height,omitempty"`
	}
	if len(raw) > 8192 || domain.StrictFilmJSON(raw, &in, []string{"id", "schemaVersion", "branchId", "expectedPlanDigest"}) != nil || in.SchemaVersion != 6 {
		fail(w, r, domain.E("invalid_argument", "V6导出请求必须为完整单一对象，不接受重复、额外或另一版本字段"))
		return
	}
	if in.Mode == "" {
		in.Mode = "final"
	}
	if in.Width == 0 {
		in.Width = 1280
	}
	if in.Height == 0 {
		in.Height = 720
	}
	s.AcceptRenderV6(w, r, in.ID, data.RenderRequestIdentity{BranchID: in.BranchID, Mode: in.Mode, Width: in.Width, Height: in.Height, ExpectedPlanDigest: in.ExpectedPlanDigest})
}

func (s *Server) ReadRenderV6(w http.ResponseWriter, r *http.Request) {
	p, ok := Principal(r)
	if !ok {
		return
	}
	v, e := s.Store.RenderReceiptV6(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, 200, v)
}

// Called after the versioned /render decoder has checked a single exact object.
func (s *Server) AcceptRenderV6(w http.ResponseWriter, r *http.Request, id string, identity data.RenderRequestIdentity) {
	p, ok := Principal(r)
	if !ok {
		return
	}
	project := chi.URLParam(r, "projectID")
	ctx, done := context.WithTimeout(r.Context(), 125*time.Second)
	defer done()
	prior, e := s.Store.FindRenderRequestV6(ctx, p, project, id, identity)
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
	if s.RenderV6Ready == nil {
		fail(w, r, domain.E("capability_unavailable", "V6动态包装执行服务尚未就绪"))
		return
	}
	if e = s.RenderV6Ready(ctx); e != nil {
		fail(w, r, e)
		return
	}
	reject := func(cause error) {
		prior, er := s.Store.RejectRenderPlanV6(ctx, p, project, id, identity, cause)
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
	snap, plan, e := s.Media.CompileV6(ctx, p, project, identity.BranchID, media.Options{Mode: identity.Mode, Width: identity.Width, Height: identity.Height})
	if e != nil {
		reject(renderPlanReadError(e))
		return
	}
	accepted, e := s.Store.AcceptRenderPlanV6(ctx, p, id, snap, plan, identity)
	if e != nil {
		reject(e)
		return
	}
	reply(accepted)
}
func (s *Server) cancelRenderV6(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "取消V6导出不接受额外查询参数"))
		return
	}
	var body data.RenderCancelRequestV6
	if e := decodeAudioDelivery(w, r, &body, []string{"actorId", "workspaceId", "branchId", "expectedPlanDigest"}, false); e != nil {
		fail(w, r, domain.E("invalid_argument", "V6取消请求须明确包含四个固定身份字段，不接受重复、额外字段或多个对象"))
		return
	}
	p, _ := Principal(r)
	out, e := s.Store.CancelRenderV6(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID"), body)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, 200, out)
}
