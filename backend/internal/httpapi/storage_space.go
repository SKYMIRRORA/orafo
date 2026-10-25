package httpapi

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerStorageSpace(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/storage/files", s.storageFiles)
	})
}
func storageFileInput(raw string) (data.StorageFilesInput, error) {
	v, e := url.ParseQuery(raw)
	if e != nil {
		return data.StorageFilesInput{}, domain.E("invalid_argument", "存储列表参数编码无效")
	}
	for k, vs := range v {
		if !map[string]bool{"limit": true, "cursor": true, "media": true, "query": true, "order": true}[k] || len(vs) != 1 {
			return data.StorageFilesInput{}, domain.E("invalid_argument", "存储列表参数未知或重复")
		}
	}
	in := data.StorageFilesInput{Limit: 50, Cursor: v.Get("cursor"), Media: v.Get("media"), Query: v.Get("query"), Order: v.Get("order")}
	if v.Has("limit") {
		in.Limit, e = strconv.Atoi(v.Get("limit"))
		if e != nil || in.Limit < 1 || in.Limit > 100 {
			return in, domain.E("invalid_argument", "存储列表每页数量须为1至100")
		}
	}
	return in, nil
}
func (s *Server) storageFiles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	in, e := storageFileInput(r.URL.RawQuery)
	if e != nil {
		fail(w, r, e)
		return
	}
	p, _ := Principal(r)
	v, e := s.Store.StorageFiles(r.Context(), p, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}

func registerStorageSpaceOpenAPI(paths, schemas domain.Row) {
	str := domain.Row{"type": "string"}
	num := domain.Row{"type": "integer", "minimum": 0}
	boolSchema := domain.Row{"type": "boolean"}
	file := obj(domain.Row{"id": str, "name": str, "mimeType": str, "size": num, "createdAt": str, "projectId": str, "projectName": str, "projectStatus": str}, "id", "name", "mimeType", "size", "createdAt", "projectId", "projectName", "projectStatus")
	result := obj(domain.Row{"items": domain.Row{"type": "array", "items": file}, "nextCursor": str, "scope": obj(domain.Row{"workspaceId": str, "includesArchived": boolSchema, "kind": str}, "workspaceId", "includesArchived", "kind"), "summary": obj(domain.Row{"usedBytes": num, "reservedBytes": num, "limitBytes": num, "fileCount": num, "asOf": str}, "usedBytes", "reservedBytes", "limitBytes", "fileCount", "asOf"), "filtered": obj(domain.Row{"count": num, "bytes": num}, "count", "bytes"), "coverage": obj(domain.Row{"complete": boolSchema, "pageSnapshotOnly": boolSchema}, "complete", "pageSnapshotOnly")}, "items", "nextCursor", "scope", "summary", "filtered", "coverage")
	schemas["StorageFiles"] = result
	properties := result["properties"].(domain.Row)
	properties["archiveImports"] = arr(ref("ArchiveImportPending"))
	properties["archiveImportsCoverage"] = domain.Row{"type": "string", "const": "current_author_latest_50", "description": "Only this author's most recent 50 unresolved operations, not a complete operation history"}
	properties["summary"].(domain.Row)["properties"].(domain.Row)["archiveReservedBytes"] = num
	paths["/storage/files"] = domain.Row{"get": domain.Row{"summary": "Read registered workspace original file bytes, including archived projects; read-only membership-authorized snapshot, no physical disk or unused inference", "parameters": []domain.Row{{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 100, "default": 50}}, {"name": "cursor", "in": "query", "schema": str}, {"name": "query", "in": "query", "schema": domain.Row{"type": "string", "maxLength": 256}}, {"name": "media", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"all", "image", "video", "audio", "text", "other"}}}, {"name": "order", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"size", "newest", "name"}}}}, "responses": domain.Row{"200": domain.Row{"description": "Workspace registered file page with same-snapshot totals", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"$ref": "#/components/schemas/StorageFiles"}}}}}}}
}
