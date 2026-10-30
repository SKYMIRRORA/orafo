package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/url"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strconv"
	"strings"
)

func (s *Server) registerAssetTrash(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/assets/trash", s.assetTrashList)
		r.Get("/assets/trash/status", s.assetTrashStatuses)
		r.Get("/assets/trash/requests/{requestID}", s.assetTrashReceipt)
		r.Get("/assets/{assetID}/trash", s.assetTrashState)
		r.Post("/assets/{assetID}/trash", s.assetTrashChange)
	})
}
func (s *Server) assetTrashList(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	query, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		fail(w, r, domain.E("invalid_argument", "回收站分页参数无效"))
		return
	}
	for key, values := range query {
		if (key != "cursor" && key != "limit") || len(values) != 1 {
			fail(w, r, domain.E("invalid_argument", "回收站参数未知或重复"))
			return
		}
	}
	limit := 50
	if query.Has("limit") {
		limit, e = strconv.Atoi(query.Get("limit"))
		if e != nil || limit < 1 || limit > 100 {
			fail(w, r, domain.E("invalid_argument", "回收站每页数量须为1至100"))
			return
		}
	}
	p, _ := Principal(r)
	out, e := s.Store.AssetTrashList(r.Context(), p, query.Get("cursor"), limit)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) assetTrashState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, _ := Principal(r)
	out, e := s.Store.AssetTrashState(r.Context(), p, chi.URLParam(r, "assetID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) assetTrashReceipt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, _ := Principal(r)
	out, e := s.Store.AssetTrashReceipt(r.Context(), p, chi.URLParam(r, "requestID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func (s *Server) assetTrashChange(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var b struct {
		RequestID        string `json:"requestId"`
		ExpectedRevision *int64 `json:"expectedRevision"`
		Action           string `json:"action"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	if b.ExpectedRevision == nil {
		fail(w, r, domain.E("invalid_argument", "请提供原件当前回收站版本"))
		return
	}
	p, _ := Principal(r)
	out, e := s.Store.ChangeAssetTrash(r.Context(), p, chi.URLParam(r, "assetID"), data.AssetTrashInput{RequestID: b.RequestID, ExpectedRevision: *b.ExpectedRevision, Action: b.Action})
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, out)
}
func registerAssetTrashOpenAPI(paths, schemas domain.Row) {
	str := domain.Row{"type": "string"}
	num := domain.Row{"type": "integer", "minimum": 0}
	schemas["AssetTrashState"] = obj(domain.Row{"assetId": str, "trashed": domain.Row{"type": "boolean"}, "revision": num, "updatedAt": domain.Row{"type": []string{"string", "null"}}, "requestId": str}, "assetId", "trashed", "revision", "updatedAt")
	result := domain.Row{"200": domain.Row{"description": "Recoverable archive classification; original bytes, references and quota retained", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"$ref": "#/components/schemas/AssetTrashState"}}}}}
	pathID := []domain.Row{{"name": "assetID", "in": "path", "required": true, "schema": str}}
	paths["/assets/{assetID}/trash"] = domain.Row{"get": domain.Row{"summary": "Read original's recycle-bin classification", "parameters": pathID, "responses": result}, "post": domain.Row{"summary": "Archive or restore a library original by request identity and CAS; no physical deletion, no quota release; current references protected", "parameters": pathID, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"requestId": str, "expectedRevision": num, "action": domain.Row{"type": "string", "enum": []string{"trash", "restore"}}}, "requestId", "expectedRevision", "action")}}}, "responses": result}}
	paths["/assets/trash/requests/{requestID}"] = domain.Row{"get": domain.Row{"summary": "Read own original recycle-bin request receipt without resubmission", "parameters": []domain.Row{{"name": "requestID", "in": "path", "required": true, "schema": str}}, "responses": result}}
	item := obj(domain.Row{"assetId": str, "name": str, "mimeType": str, "size": num, "projectId": str, "projectName": str, "projectStatus": str, "trashed": domain.Row{"type": "boolean", "const": true}, "revision": num, "updatedAt": str}, "assetId", "name", "mimeType", "size", "projectId", "projectName", "projectStatus", "trashed", "revision", "updatedAt")
	schemas["AssetTrashPage"] = obj(domain.Row{"items": domain.Row{"type": "array", "items": item}, "nextCursor": str, "workspaceId": str, "retainsOriginals": domain.Row{"type": "boolean", "const": true}, "releasesQuota": domain.Row{"type": "boolean", "const": false}}, "items", "nextCursor", "workspaceId", "retainsOriginals", "releasesQuota")
	paths["/assets/trash"] = domain.Row{"get": domain.Row{"summary": "Page recoverable archived originals in current workspace, including archived projects; retain quota", "parameters": []domain.Row{{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 100}}, {"name": "cursor", "in": "query", "schema": str}}, "responses": domain.Row{"200": domain.Row{"description": "Archived original page", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"$ref": "#/components/schemas/AssetTrashPage"}}}}}}}
}

func (s *Server) assetTrashStatuses(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(q) != 1 || len(q["ids"]) != 1 {
		fail(w, r, domain.E("invalid_argument", "须提供唯一原件编号批次"))
		return
	}
	p, _ := Principal(r)
	states, e := s.Store.AssetTrashStatuses(r.Context(), p, strings.Split(q.Get("ids"), ","))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"workspaceId": p.WorkspaceID, "states": states})
}
