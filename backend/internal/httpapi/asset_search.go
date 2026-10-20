package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"orafo/internal/assetsearch"
	"orafo/internal/domain"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func (s *Server) registerAssetSearch(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		r.Get("/projects/{projectID}/asset-search", s.assetSearch)
		r.Get("/projects/{projectID}/asset-search/evidence/{evidenceKey}", s.assetSearchEvidence)
	})
}

func searchParams(r *http.Request, allowed ...string) (url.Values, error) {
	v, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return nil, domain.E("invalid_argument", "检索参数编码无效")
	}
	for k, values := range v {
		ok := false
		for _, key := range allowed {
			if key == k {
				ok = true
				break
			}
		}
		if !ok || len(values) != 1 {
			return nil, domain.E("invalid_argument", "检索参数未知或重复")
		}
	}
	if !domain.ValidID(v.Get("branchId")) {
		return nil, domain.E("invalid_argument", "请选择有效方案")
	}
	return v, nil
}

func searchFail(w http.ResponseWriter, r *http.Request, e error) {
	if errors.Is(e, context.DeadlineExceeded) {
		e = domain.E("search_source_unavailable", "本次读取超时，请重新搜索")
	}
	fail(w, r, e)
}

func (s *Server) assetSearch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	v, e := searchParams(r, "branchId", "q", "media", "source", "limit", "cursor")
	if e != nil {
		fail(w, r, e)
		return
	}
	limit := 20
	if v.Has("limit") {
		limit, e = strconv.Atoi(v.Get("limit"))
		if e != nil || limit < 1 || limit > domain.CurrentAssetSearchLimits().Page {
			fail(w, r, domain.E("invalid_argument", "每页依据数量须为1至50"))
			return
		}
	}
	p, _ := Principal(r)
	service := assetsearch.Service{Store: s.Store, Assets: s.Assets}
	result, e := service.Query(r.Context(), p, chi.URLParam(r, "projectID"), v.Get("branchId"), domain.AssetSearchQuery{Q: v.Get("q"), Media: v.Get("media"), Source: v.Get("source")}, limit, v.Get("cursor"))
	if e != nil {
		searchFail(w, r, e)
		return
	}
	respond(w, http.StatusOK, result)
}

func (s *Server) assetSearchEvidence(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	v, e := searchParams(r, "branchId")
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	service := assetsearch.Service{Store: s.Store, Assets: s.Assets}
	result, e := service.Evidence(r.Context(), p, chi.URLParam(r, "projectID"), v.Get("branchId"), chi.URLParam(r, "evidenceKey"))
	if e != nil {
		searchFail(w, r, e)
		return
	}
	respond(w, http.StatusOK, result)
}
