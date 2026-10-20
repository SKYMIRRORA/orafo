package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"time"
)

func (s *Server) clipPictureMotionCommandReceipt(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	project, usage, id := chi.URLParam(r, "projectID"), chi.URLParam(r, "usageID"), chi.URLParam(r, "commandID")
	if !domain.ValidID(project) || !domain.ValidID(usage) || !domain.ValidID(id) {
		fail(w, r, domain.E("invalid_argument", "图片运动提交身份无效"))
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	v, e := s.Store.ClipPictureMotionCommandReceipt(ctx, p, project, q.Get("branchId"), usage, id)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, v)
}
