package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

func (s *Server) registerPaperEdits(r chi.Router) {
	r.Get("/projects/{projectID}/paper-edits", s.paperEdits)
	r.Post("/projects/{projectID}/paper-edits/{proposalID}/preview", s.previewPaperEdit)
}
func (s *Server) paperEdits(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.PaperEdits(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), r.URL.Query().Get("transcriptId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) previewPaperEdit(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var input struct {
		BranchID string `json:"branchId"`
	}
	if e := decode(w, r, &input); e != nil {
		fail(w, r, e)
		return
	}
	if !domain.ValidID(input.BranchID) {
		fail(w, r, domain.E("invalid_argument", "需要目标分支"))
		return
	}
	v, e := s.Store.PreviewPaperEdit(r.Context(), p, chi.URLParam(r, "projectID"), input.BranchID, chi.URLParam(r, "proposalID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	source := v["source"].(domain.TranscriptSource)
	file, e := s.Assets.Resolve(r.Context(), p, source.AssetID)
	if e != nil {
		err := domain.E("source_unavailable", "无法访问提案固定源文件，请定位原件补齐后再预览")
		err.Details = domain.Row{"assetId": source.AssetID, "entityId": source.EntityID}
		fail(w, r, err)
		return
	}
	hash, _, e := objectstore.HashFile(file)
	if e != nil || hash != source.SHA256 {
		fail(w, r, domain.E("checksum_mismatch", "固定来源文件完整性校验失败，旧提案未应用"))
		return
	}
	respond(w, 200, v)
}
