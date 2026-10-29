package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/assets"
	"orafo/internal/domain"
)

type archivePublisher map[string]*assets.StagedArchive

func (p archivePublisher) Inspect(ctx context.Context, id string) (bool, error) {
	if p[id] == nil {
		return false, domain.E("invalid_archive", "素材身份缺失")
	}
	return p[id].Inspect(ctx)
}
func (p archivePublisher) Publish(ctx context.Context, id string) error {
	if p[id] == nil {
		return domain.E("invalid_archive", "素材身份缺失")
	}
	return p[id].Publish(ctx)
}
func (s *Server) archiveImportOperation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, _ := Principal(r)
	result, err := s.Store.ArchiveImportOperation(r.Context(), p, chi.URLParam(r, "operationID"))
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, result)
}
