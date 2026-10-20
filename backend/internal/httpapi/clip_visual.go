package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"time"
)

func (s *Server) clipVisualCommandReceipt(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	project, usage, id := chi.URLParam(r, "projectID"), chi.URLParam(r, "usageID"), chi.URLParam(r, "commandID")
	if !domain.ValidID(project) || !domain.ValidID(usage) || !domain.ValidID(id) {
		fail(w, r, domain.E("invalid_argument", "画面提交身份无效"))
		return
	}
	p, _ := Principal(r)
	ctx, done := context.WithTimeout(r.Context(), 5*time.Second)
	defer done()
	receipt, e := s.Store.ClipVisualCommandReceipt(ctx, p, project, q.Get("branchId"), usage, id)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, receipt)
}
