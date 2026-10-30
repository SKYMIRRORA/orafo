package harness

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (s *Service) deleteNodeConversation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var in struct {
		ExpectedRevision int64 `json:"expectedRevision"`
	}
	if err := nodeDecode(w, r, &in, []string{"expectedRevision"}); err != nil {
		writeError(w, err)
		return
	}
	owner, err := s.nodeOwner(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err = nodeOwnerReadAuthority(r.Context(), s.Repo.Pool, owner); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "threadID")
	// Discover project for access() without hiding AUTH_REVOKED behind 404.
	c, err := loadNodeConversation(r.Context(), s.Repo.Pool, owner, id, false)
	if err != nil {
		if authErr := nodeOwnerReadAuthority(r.Context(), s.Repo.Pool, owner); authErr != nil {
			writeError(w, authErr)
			return
		}
		writeError(w, err)
		return
	}
	if _, _, err = s.access(r, c.ProjectID); err != nil {
		writeError(w, err)
		return
	}
	out, err := s.Repo.DeleteNodeConversation(r.Context(), owner, id, in.ExpectedRevision)
	if err != nil {
		writeError(w, err)
		return
	}
	// Honesty: sync tombstone applied; DeletionMarker cron / full-chain residual.
	writeJSON(w, 200, map[string]any{
		"deletion": out,
		"honesty":  NodeDeletionHonestyEnvelope("applied"),
	})
}
