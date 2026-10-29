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

func (s *Server) clipAudioDetachContext(ctx context.Context, c domain.Command) context.Context {
	if c.Type != "clip.audio.detach" {
		return ctx
	}
	return data.WithClipAudioDetachProbe(ctx, data.ClipAudioDetachProbe(s.Media.ProbeClipAudioDetach))
}
func (s *Server) clipAudioDetachCheck(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, done := context.WithTimeout(r.Context(), 25*time.Second)
	defer done()
	ctx = data.WithClipAudioDetachProbe(ctx, data.ClipAudioDetachProbe(s.Media.ProbeClipAudioDetach))
	v, e := s.Store.ClipAudioDetachCheck(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "usageID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	// HTTP authentication is rechecked after the potentially slow source probe.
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
func (s *Server) clipAudioDetachCommandReceipt(w http.ResponseWriter, r *http.Request) {
	q, e := renderQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	ctx, done := context.WithTimeout(r.Context(), 5*time.Second)
	defer done()
	v, e := s.Store.ClipAudioDetachCommandReceipt(ctx, p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "usageID"), chi.URLParam(r, "commandID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, v)
}
