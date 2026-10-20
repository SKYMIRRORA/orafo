package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) cancelLegacyRender(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "取消导出不接受额外查询参数"))
		return
	}
	var body data.RenderCancelRequest
	if e := decodeAudioDelivery(w, r, &body, []string{"schemaVersion", "actorId", "workspaceId", "branchId", "expectedPlanDigest"}, false); e != nil {
		fail(w, r, domain.E("invalid_argument", "取消请求须明确包含版本和四个固定身份字段"))
		return
	}
	p, _ := Principal(r)
	out, e := s.Store.CancelLegacyRender(r.Context(), p, chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID"), body)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, 200, out)
}
