package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) personalAgentCommand(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	ss, ok := Session(r)
	if !ok {
		fail(w, r, domain.E("unauthenticated", "请先登录后读取原个人资料操作"))
		return
	}
	if ss.Principal.TokenScope != "" || strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		fail(w, r, domain.E("forbidden", "个人资料操作仅供当前浏览器登录会话读取"))
		return
	}
	cookie, err := r.Cookie("orafo_session")
	if err != nil || cookie.Value == "" || cookie.Value != ss.Token {
		fail(w, r, domain.E("unauthenticated", "请使用当前浏览器登录会话读取"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	command, err := s.Store.PersonalAgentCommand(ctx, ss.Principal, chi.URLParam(r, "messageId"))
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, http.StatusOK, command)
}
