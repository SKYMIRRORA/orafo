package httpapi

import (
	"net/http"
	"time"

	"orafo/internal/data"
)

// The operator must set ORAFO_COOKIE_SECURE=true when TLS terminates at a
// reverse proxy. Do not infer transport security from client-controlled
// Forwarded / X-Forwarded-Proto headers (there is no trusted-proxy gate).
// Direct TLS always requires Secure, including in the local compatibility mode.
func (s *Server) sessionCookie(r *http.Request, token string) *http.Cookie {
	return &http.Cookie{
		Name:     "orafo_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.SecureSessionCookies || r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(data.SessionLifetime / time.Second),
	}
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, s.sessionCookie(r, token))
}

func (s *Server) clearCookie(w http.ResponseWriter, r *http.Request) {
	cookie := s.sessionCookie(r, "")
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
}
