package httpapi

import (
	"context"
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/url"
	"orafo/internal/domain"
	"strconv"
	"time"
)

func assetUseReadError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return domain.E("asset_use_unavailable", "读取使用记录的时间预算已耗尽，请稍后按原身份重新读取")
	}
	return err
}

func (s *Server) registerAssetUseRecords(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Use(s.authenticate)
		base := "/projects/{projectID}/assets/{assetID}/use-record"
		r.Get(base, s.getAssetUseRecord)
		r.Get(base+"/history", s.getAssetUseHistory)
		r.Get(base+"/commands/{commandID}", s.getAssetUseReceipt)
		r.Post(base+"/commands", s.saveAssetUseRecord)
	})
}
func assetUseQuery(r *http.Request, history bool) (string, string, int, error) {
	v, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return "", "", 0, domain.E("invalid_argument", "使用记录查询参数编码无效")
	}
	for k, a := range v {
		if len(a) != 1 || (k != "branchId" && !(history && (k == "limit" || k == "cursor"))) {
			return "", "", 0, domain.E("invalid_argument", "使用记录查询参数未知或重复")
		}
	}
	if !domain.ValidID(v.Get("branchId")) || len(v.Get("cursor")) > 1024 {
		return "", "", 0, domain.E("invalid_argument", "当前方案或历史游标无效")
	}
	limit := 20
	if v.Has("limit") {
		limit, e = strconv.Atoi(v.Get("limit"))
		if e != nil || limit < 1 || limit > 50 {
			return "", "", 0, domain.E("invalid_argument", "历史每页数量应为 1–50")
		}
	}
	return v.Get("branchId"), v.Get("cursor"), limit, nil
}
func (s *Server) getAssetUseRecord(w http.ResponseWriter, r *http.Request) {
	branch, _, _, e := assetUseQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	p, _ := Principal(r)
	v, e := s.Store.AssetUseRecord(ctx, p, chi.URLParam(r, "projectID"), branch, chi.URLParam(r, "assetID"))
	if e != nil {
		fail(w, r, assetUseReadError(e))
		return
	}
	respond(w, 200, domain.Row{"record": v, "limits": domain.Row{"proofs": 10, "sourceAudit": 50, "valuesBytes": 64 << 10, "recordBytes": 128 << 10, "batchBytes": domain.AssetUseMaxBatchBytes, "historyPage": 50, "sourceName": 300, "creator": 300, "notes": 4000, "url": 2048, "reason": 1000}})
}
func (s *Server) getAssetUseHistory(w http.ResponseWriter, r *http.Request) {
	branch, cursor, limit, e := assetUseQuery(r, true)
	if e != nil {
		fail(w, r, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	p, _ := Principal(r)
	v, e := s.Store.AssetUseHistory(ctx, p, chi.URLParam(r, "projectID"), branch, chi.URLParam(r, "assetID"), cursor, limit)
	if e != nil {
		fail(w, r, assetUseReadError(e))
		return
	}
	respond(w, 200, v)
}
func (s *Server) getAssetUseReceipt(w http.ResponseWriter, r *http.Request) {
	branch, _, _, e := assetUseQuery(r, false)
	if e != nil {
		fail(w, r, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	p, _ := Principal(r)
	v, e := s.Store.AssetUseReceipt(ctx, p, chi.URLParam(r, "projectID"), branch, chi.URLParam(r, "assetID"), chi.URLParam(r, "commandID"))
	if e != nil {
		fail(w, r, assetUseReadError(e))
		return
	}
	respond(w, 200, v)
}
func (s *Server) saveAssetUseRecord(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "提交范围只取原命令，不接受额外查询参数"))
		return
	}
	var c domain.Command
	if e := decode(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	var payload domain.Row
	if e := domain.StrictAssetUseJSON(c.Payload, &payload); e != nil {
		fail(w, r, e)
		return
	}
	if c.Type != "assetUse.save" || c.ProjectID != chi.URLParam(r, "projectID") || domain.String(payload, "assetId") != chi.URLParam(r, "assetID") {
		fail(w, r, domain.E("scope_mismatch", "此入口仅提交当前原件的使用记录"))
		return
	}
	p, _ := Principal(r)
	v, e := s.Store.Execute(r.Context(), p, c)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
