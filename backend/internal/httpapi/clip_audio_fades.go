package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"time"
)

// A server-owned capability, not a caller-provided proof. RequiredEditLeases
// dry-runs the same command, including replacements of an enveloped usage.
func (s *Server) clipAudioFadesContext(ctx context.Context) context.Context {
	return data.WithClipAudioFadesProbe(ctx, data.ClipAudioFadesProbe(s.Media.ProbeClipAudioFades))
}
func (s *Server) clipAudioFadesCheck(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	v, e := s.Store.ClipAudioFadesCheck(s.clipAudioFadesContext(ctx), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "usageID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	session, ok := Session(r)
	if !ok {
		fail(w, r, domain.E("authentication_required", "未登录或会话已过期"))
		return
	}
	fresh, e := s.Store.Authenticate(ctx, session.Token, strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "))
	if e != nil {
		fail(w, r, e)
		return
	}
	if fresh.Principal.UserID != p.UserID || fresh.Principal.WorkspaceID != p.WorkspaceID {
		fail(w, r, domain.E("unauthenticated", "登录账户已变化，请重新检查"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, v)
}
func (s *Server) clipAudioFadesCommandReceipt(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	v, e := s.Store.ClipAudioFadesCommandReceipt(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "usageID"), chi.URLParam(r, "commandID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, v)
}
