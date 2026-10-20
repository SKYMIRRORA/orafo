package httpapi

import "orafo/internal/domain"

func registerProjectListOpenAPI(paths, schemas domain.Row) {
	enum := func(v ...string) domain.Row { return domain.Row{"type": "string", "enum": v} }
	query := obj(domain.Row{"status": enum("all", "active", "archived"), "kind": enum("all", "blank", "visual", "narrative", "audio"), "q": domain.Row{"type": "string", "maxLength": 200}, "sort": enum("updated", "name"), "limit": domain.Row{"type": "integer", "minimum": 1, "maximum": 100}}, "status", "kind", "q", "sort", "limit")
	schemas["ProjectListQuery"] = query
	schemas["ProjectListScope"] = obj(domain.Row{"workspaceId": UUIDSchema(), "userId": UUIDSchema()}, "workspaceId", "userId")
	schemas["ProjectPage"] = obj(domain.Row{"scope": ref("ProjectListScope"), "projects": domain.Row{"type": "array", "maxItems": 100, "items": ref("Project")}, "query": ref("ProjectListQuery"), "nextCursor": domain.Row{"type": []string{"string", "null"}, "maxLength": domain.ProjectListMaxCursorBytes}, "hasMore": boolSchema(), "catalogDigest": domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}, "matchedCount": domain.Row{"type": "integer", "minimum": 0}, "checkedAt": domain.Row{"type": "string", "format": "date-time"}}, "scope", "projects", "query", "nextCursor", "hasMore", "catalogDigest", "matchedCount", "checkedAt")
	params := []domain.Row{}
	for _, key := range []string{"status", "kind", "q", "sort", "limit"} {
		s := query["properties"].(domain.Row)[key].(domain.Row)
		params = append(params, domain.Row{"name": key, "in": "query", "schema": s})
	}
	params = append(params, domain.Row{"name": "cursor", "in": "query", "schema": domain.Row{"type": "string", "maxLength": domain.ProjectListMaxCursorBytes}})
	paths["/projects/page"] = domain.Row{"get": domain.Row{
		"summary":     "Read a consistent bounded page of the authenticated workspace project catalog",
		"description": "Defaults: status=all, kind=all, q empty, sort=updated, limit=50. Name q is a trimmed case-insensitive literal substring, max200 code points/800 UTF-8 bytes, without controls. SQL filters before LIMIT. updated sorts updated_at DESC,id DESC; name sorts name COLLATE C ASC,id ASC. Cursor binds account, membership, normalized query and catalog digest with a 15-minute lifetime. Each request streams at most50000 project metadata rows/16MiB under a cooperative5s deadline; inability to fully scan is503, never an empty/partial catalog. All responses are no-store. Old /projects retains its legacy capped response.",
		"parameters":  params,
		"responses":   domain.Row{"200": domain.Row{"description": "At most limit projects, exact matchedCount in the current catalog snapshot; nextCursor null means complete for this query", "content": domain.Row{"application/json": domain.Row{"schema": ref("ProjectPage")}}}, "400": domain.Row{"description": "Invalid/duplicate/unknown query, malformed/noncanonical/expired or wrong-scope cursor"}, "401": domain.Row{"description": "Unauthenticated"}, "403": domain.Row{"description": "Workspace membership revoked"}, "409": domain.Row{"description": "project_list_changed: catalog or membership changed; restart from first page"}, "503": domain.Row{"description": "project_list_unavailable: deadline, database or complete-scan budget unavailable"}},
	}}
}
