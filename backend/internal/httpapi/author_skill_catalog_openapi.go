package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerAuthorSkillCatalogOpenAPI(paths, schemas domain.Row) {
	schemas["AuthorSkillCatalogPage"] = methodTypeSchema(reflect.TypeOf(harness.AuthorSkillCatalogPage{}))
	schemas["AuthorSkillVersion"] = methodTypeSchema(reflect.TypeOf(harness.Skill{}))
	for _, item := range [][2]string{{"catalog", "AuthorSkillCatalogPage"}, {"version", "AuthorSkillVersion"}} {
		parameters := []domain.Row{{"in": "query", "name": "projectId", "required": true, "schema": UUIDSchema()}}
		for _, name := range []string{"skillId", "version", "cursor", "q"} {
			if item[0] == "version" && name != "skillId" && name != "version" || item[0] == "catalog" && name == "version" {
				continue
			}
			parameters = append(parameters, domain.Row{"in": "query", "name": name, "required": item[0] == "version", "schema": StringSchema()})
		}
		if item[0] == "catalog" {
			parameters = append(parameters, domain.Row{"in": "query", "name": "limit", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50, "default": 30}})
		}
		paths["/runtime/skills/"+item[0]] = domain.Row{"get": domain.Row{"summary": "Read the authorized author catalog or exact saved version, including drafts/revoked; no publishing or Run eligibility is granted", "parameters": parameters, "responses": domain.Row{"200": domain.Row{"description": "Stable identity/version pages, or the exact requested version. Follow nextCursor; lexical order does not imply latest.", "content": domain.Row{"application/json": domain.Row{"schema": ref(item[1])}}}, "400": domain.Row{"description": "Invalid bounded query or cursor scope"}, "401": domain.Row{"description": "Session expired"}, "403": domain.Row{"description": "Project access revoked"}, "404": domain.Row{"description": "Exact saved version is absent; no fallback to another version"}}}}
	}
}
