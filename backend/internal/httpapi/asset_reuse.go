package httpapi

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerAssetReuse(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Post("/assets/{assetID}/reuse", s.reuseAsset)
		r.Get("/asset-reuses/{requestID}", s.assetReuseReceipt)
	})
}
func (s *Server) assetReuseReceipt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "原复用回执不接受额外查询参数"))
		return
	}
	p, _ := Principal(r)
	out, e := s.Store.AssetReuseReceipt(r.Context(), p, chi.URLParam(r, "requestID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) reuseAsset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" {
		fail(w, r, domain.E("invalid_argument", "复用操作不接受额外查询参数"))
		return
	}
	p, _ := Principal(r)
	if !data.CanEdit(p) {
		fail(w, r, domain.E("forbidden", "需要目标工程的编辑权限"))
		return
	}
	var in data.AssetReuseInput
	if e := decode(w, r, &in); e != nil {
		fail(w, r, e)
		return
	}
	source := chi.URLParam(r, "assetID")
	if e := data.AssetReuseValidate(in, source); e != nil {
		fail(w, r, e)
		return
	}
	if old, e := s.Store.AssetReuseReceipt(r.Context(), p, in.RequestID); e == nil {
		if e = data.MatchAssetReuseReceipt(old, source, in); e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, old)
		return
	} else {
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "not_found" {
			fail(w, r, e)
			return
		}
	}
	pin, e := s.Store.AssetReuseSource(r.Context(), p, source)
	if e != nil {
		fail(w, r, e)
		return
	}
	if s.Assets == nil {
		fail(w, r, domain.E("storage_unavailable", "原件存储当前不可用"))
		return
	}
	if _, e = s.Assets.Resolve(r.Context(), p, source); e != nil {
		fail(w, r, e)
		return
	}
	out, e := s.Store.ReuseAsset(r.Context(), p, pin, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func registerAssetReuseOpenAPI(paths, schemas domain.Row) {
	str := domain.Row{"type": "string", "format": "uuid"}
	schemas["AssetReuseInput"] = obj(domain.Row{"requestId": str, "targetProjectId": str, "targetBranchId": str}, "requestId", "targetProjectId", "targetBranchId")
	props := domain.Row{}
	for _, key := range []string{"requestId", "sourceAssetId", "sourceProjectId", "targetProjectId", "targetBranchId", "assetId", "takeId", "entityId"} {
		props[key] = str
	}
	props["registeredBytes"] = domain.Row{"type": "integer", "minimum": 1}
	props["state"] = domain.Row{"type": "string", "enum": []string{"applied"}}
	props["createdAt"] = domain.Row{"type": "string", "format": "date-time"}
	schemas["AssetReuseReceipt"] = obj(props, "requestId", "sourceAssetId", "sourceProjectId", "targetProjectId", "targetBranchId", "assetId", "takeId", "entityId", "registeredBytes", "state", "createdAt")
	response := domain.Row{"200": domain.Row{"description": "Original durable receipt; target reference and candidate remain unadopted, one full registered size is charged to storage quota, no model calls", "content": domain.Row{"application/json": domain.Row{"schema": ref("AssetReuseReceipt")}}}, "400": domain.Row{"description": "Invalid identity or source unverifiable"}, "401": domain.Row{"description": "Unauthenticated"}, "403": domain.Row{"description": "Read-only, revoked membership or CSRF rejected"}, "404": domain.Row{"description": "Private source/receipt missing, or physical bytes missing"}, "409": domain.Row{"description": "Request reused with different source/target or target archived"}}
	paths["/assets/{assetID}/reuse"] = domain.Row{"post": domain.Row{"summary": "Explicit same-workspace cross-project original reuse; SHA verified source, active writable target, unchanged source, new unadopted reference and candidate; retained original request ID", "parameters": []domain.Row{{"name": "assetID", "in": "path", "required": true, "schema": str}}, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("AssetReuseInput")}}}, "responses": response}}
	paths["/asset-reuses/{requestID}"] = domain.Row{"get": domain.Row{"summary": "Read only the current original author's same-workspace reuse receipt; never creates or repeats a reuse", "parameters": []domain.Row{{"name": "requestID", "in": "path", "required": true, "schema": str}}, "responses": response}}
}
