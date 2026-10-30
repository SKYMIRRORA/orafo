package httpapi

import "net/http"

// The source was captured before chi.RealIP. With no explicit trusted proxy,
// forwarding headers cannot select or rotate the password-attempt bucket.
func (s *Server) claimPasswordNetwork(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "private, no-store")
	if err := s.Store.ClaimPasswordNetworkAttempt(r.Context(), contactPeer(r)); err != nil {
		fail(w, r, err)
		return false
	}
	return true
}
