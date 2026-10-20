package httpapi

import (
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) registerProjectList(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		r.Get("/projects/page", s.projectListPage)
	})
}
func (s *Server) projectListPage(w http.ResponseWriter, r *http.Request) {
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(r.URL.RawQuery) > 12000 {
		fail(w, r, domain.E("invalid_argument", "项目目录参数编码无效或过长"))
		return
	}
	for key, v := range values {
		if (key != "status" && key != "kind" && key != "q" && key != "sort" && key != "limit" && key != "cursor") || len(v) != 1 || !utf8.ValidString(v[0]) {
			fail(w, r, domain.E("invalid_argument", "项目目录参数未知、重复或不是有效 UTF-8"))
			return
		}
		if (key == "status" || key == "kind" || key == "sort" || key == "limit") && v[0] == "" {
			fail(w, r, domain.E("invalid_argument", "项目目录参数不能为空"))
			return
		}
	}
	q := domain.ProjectListQuery{Status: values.Get("status"), Kind: values.Get("kind"), Q: values.Get("q"), Sort: values.Get("sort"), Limit: 50}
	if values.Has("limit") {
		q.Limit, e = strconv.Atoi(values.Get("limit"))
		if e != nil || q.Limit < 1 || q.Limit > 100 || strconv.Itoa(q.Limit) != values.Get("limit") {
			fail(w, r, domain.E("invalid_argument", "每页项目数量须为 1 至 100 的整数"))
			return
		}
	}
	if len(values.Get("cursor")) > domain.ProjectListMaxCursorBytes {
		fail(w, r, domain.E("invalid_argument", "项目目录游标过长"))
		return
	}
	p, _ := Principal(r)
	result, e := s.Store.ListProjectsPage(r.Context(), p, q, values.Get("cursor"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, http.StatusOK, result)
}
