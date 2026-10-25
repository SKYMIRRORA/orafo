package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) registerProductVisualSourceReceipts(r chi.Router) {
	r.Get("/projects/{projectID}/products/{entityID}/detail-commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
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
		out, err := s.Store.ProductDetailCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "entityID"), chi.URLParam(r, "commandID"))
		if err != nil {
			failCommandReceipt(w, r, err)
			return
		}
		raw, err := json.Marshal(out)
		if err != nil || len(raw) > 8<<20 {
			failCommandReceipt(w, r, domain.E("command_receipt_unavailable", "完整原资料回执暂不可核对"))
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

func registerProductVisualSourceReceiptOpenAPI(paths, schemas domain.Row) {
	paths["/projects/{projectID}/products/{entityID}/detail-commands/{commandID}"] = domain.Row{"get": domain.Row{
		"summary":    "Read the same actor's complete original product entityDetails.save/confirm; no execution, legacy backfill or inference from current facts",
		"parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "entityID", "in": "path", "required": true, "schema": UUIDSchema()}},
		"responses":  domain.Row{"200": domain.Row{"description": "Original canonical request, result and event proof; absence remains unknown", "content": domain.Row{"application/json": domain.Row{"schema": ref("CommandReceiptV1")}}}, "409": domain.Row{"description": "Identity belongs to another actor, product, scope or operation"}, "503": domain.Row{"description": "Unverifiable receipt; retain original ID"}},
	}}
}
