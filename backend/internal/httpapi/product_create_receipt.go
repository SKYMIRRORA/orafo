package httpapi

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerProductCreateReceipts(router chi.Router) {
	router.Get("/projects/{projectID}/products/{entityID}/create-commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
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
		out, err := s.Store.ProductCreateCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "entityID"), chi.URLParam(r, "commandID"))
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

func registerProductCreateReceiptOpenAPI(paths, schemas domain.Row) {
	registerProductVisualSourceReceiptOpenAPI(paths, schemas)
	schemas["ProductCreateReceiptV1"] = ref("CommandReceiptV1")
	paths["/projects/{projectID}/products/{entityID}/create-commands/{commandID}"] = domain.Row{"get": domain.Row{
		"summary":    "Read original same-actor explicit product entity.create; no execution or legacy backfill; absence remains unknown",
		"parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "entityID", "in": "path", "required": true, "schema": UUIDSchema()}},
		"responses":  domain.Row{"200": domain.Row{"description": "Complete original product creation receipt, including after later editing or deletion", "content": domain.Row{"application/json": domain.Row{"schema": ref("ProductCreateReceiptV1")}}}, "409": domain.Row{"description": "Original identity belongs to another actor, scope, entity or operation"}, "503": domain.Row{"description": "Temporary or unverifiable original receipt; retain original identity"}},
	}}
}
