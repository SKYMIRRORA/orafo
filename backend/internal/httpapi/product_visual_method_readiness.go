package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) productVisualReadiness(w http.ResponseWriter, r *http.Request) {
	local, err := s.productVisualReadService()
	if err != nil {
		s.productVisualReply(w, r, nil, err)
		return
	}
	p, _ := Principal(r)
	out, err := local.ProductVisualReadiness(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	s.productVisualReply(w, r, out, err)
}

// This POST is a logical read, like binding-preview. It uses the original
// source verifier, grants no execution, and remains useful to current viewers
// when the host has no fixed renderer. Ordinary execution POSTs keep their gates.
func (s *Server) productVisualSourcePreview(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil || s.Assets == nil {
		fail(w, r, domain.E("dependency_unavailable", "商品原件读取服务暂不可用"))
		return
	}
	if err := s.textRevisionFreshReply(r); err != nil {
		fail(w, r, err)
		return
	}
	var in domain.ProductVisualSourceSelectionV1
	if err := decode(w, r, &in); err != nil {
		fail(w, r, err)
		return
	}
	p, _ := Principal(r)
	out, err := s.Store.PreviewProductVisualSource(r.Context(), p, chi.URLParam(r, "projectID"), in, s.Assets.VerifyProductVisualAsset)
	s.productVisualReply(w, r, out, err)
}
