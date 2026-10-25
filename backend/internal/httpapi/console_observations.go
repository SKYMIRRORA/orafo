package httpapi

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerConsoleObservations(r chi.Router) {
	r.Get("/developer/console/observations", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ss, ok := Session(r)
		if !ok || !ss.Developer || ss.Principal.TokenScope != "" {
			fail(w, r, domain.E("forbidden", "参数台观测仅向当前开发者浏览器会话开放"))
			return
		}
		if len(r.URL.Query()) != 0 {
			fail(w, r, domain.E("invalid_argument", "参数台只读取当前账号范围"))
			return
		}
		out, err := s.Store.ConsoleObservations(r.Context(), ss.Principal)
		if err != nil {
			var de *domain.Error
			if errors.As(err, &de) && de.Code == "forbidden" {
				fail(w, r, err)
			} else {
				fail(w, r, domain.E("dependency_unavailable", "观测源暂不可读，本次状态未知"))
			}
			return
		}
		respond(w, 200, out)
	})
}
