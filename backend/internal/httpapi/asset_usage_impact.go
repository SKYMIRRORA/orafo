package httpapi

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) registerAssetUsageImpact(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		r.Get("/assets/{assetID}/usage-impact", s.assetUsageImpact)
	})
}

func (s *Server) assetUsageImpact(w http.ResponseWriter, r *http.Request) {
	v, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		fail(w, r, domain.E("invalid_argument", "使用清单参数编码无效"))
		return
	}
	for key, values := range v {
		if (key != "scope" && key != "limit" && key != "cursor") || len(values) != 1 {
			fail(w, r, domain.E("invalid_argument", "使用清单参数未知或重复"))
			return
		}
	}
	if v.Get("scope") != "workspace" || !domain.ValidID(chi.URLParam(r, "assetID")) || len(v.Get("cursor")) > 8192 {
		fail(w, r, domain.E("invalid_argument", "请选择有效原件与工作区范围"))
		return
	}
	limit := 50
	if v.Has("limit") {
		limit, err = strconv.Atoi(v.Get("limit"))
		if err != nil || limit < 1 || limit > domain.CurrentAssetUsageImpactLimits().Page {
			fail(w, r, domain.E("invalid_argument", "每页使用条目数量须为1至100"))
			return
		}
	}
	p, _ := Principal(r)
	result, err := s.Store.AssetUsageImpact(r.Context(), p, chi.URLParam(r, "assetID"), limit, v.Get("cursor"))
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, http.StatusOK, result)
}
