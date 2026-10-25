package httpapi

import (
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerCommandReceipts(router chi.Router) {
	s.registerProductCreateReceipts(router)
	s.registerProductVisualSourceReceipts(router)
	router.Get("/projects/{projectID}/commands/{commandID}/receipt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		q, err := renderQuery(r, false)
		if err != nil {
			failCommandReceipt(w, r, err)
			return
		}
		if r.Body != nil {
			raw, e := io.ReadAll(io.LimitReader(r.Body, 1))
			if e != nil || len(raw) != 0 {
				failCommandReceipt(w, r, domain.E("invalid_argument", "回执查询不接受请求体"))
				return
			}
		}
		p, _ := Principal(r)
		out, err := s.Store.CommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "commandID"))
		if err != nil {
			failCommandReceipt(w, r, err)
			return
		}
		raw, err := json.Marshal(out)
		if err != nil || len(raw) > 8<<20 {
			failCommandReceipt(w, r, domain.E("command_receipt_unavailable", "完整回执暂不可读"))
			return
		}
		if err = s.textRevisionFreshReply(r); err != nil {
			failCommandReceipt(w, r, err)
			return
		}
		if err = s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); err != nil {
			failCommandReceipt(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(append(raw, '\n'))
	})
}

func failCommandReceipt(w http.ResponseWriter, r *http.Request, err error) {
	var de *domain.Error
	if !errors.As(err, &de) {
		err = domain.E("command_receipt_unavailable", "原回执或当前权限暂不可核验；保留原身份稍后查询")
	}
	fail(w, r, err)
}
