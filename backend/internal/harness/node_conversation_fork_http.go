package harness

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (s *Service) forkNodeConversation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var in nodeForkPut
	if err := nodeDecode(w, r, &in, []string{"id", "requestId", "throughTurnId", "expectedSourceDigest"}); err != nil {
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
	sourceID := chi.URLParam(r, "threadID")
	// Discover project for access() without hiding AUTH_REVOKED behind 404.
	c, err := loadNodeConversation(r.Context(), s.Repo.Pool, owner, sourceID, false)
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
	conversation, fork, created, err := s.Repo.ForkNodeConversation(r.Context(), owner, sourceID, in)
	if err != nil {
		writeError(w, err)
		return
	}
	status := 200
	if created {
		status = 201
	}
	// Honesty: sync fork applied; DeletionMarker cron / full-chain residual.
	writeJSON(w, status, map[string]any{
		"conversation": conversation,
		"fork":         fork,
		"honesty":      NodeForkHonestyEnvelope("applied"),
	})
}
