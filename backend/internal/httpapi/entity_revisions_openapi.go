package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func registerEntityRevisionsOpenAPI(paths, schemas domain.Row) {
	schemas["EntityRevisionView"] = briefTypeSchema(reflect.TypeOf(data.EntityRevisionView{}))
	schemas["EntityRevisionMeta"] = briefTypeSchema(reflect.TypeOf(data.EntityRevisionMeta{}))
	if props, ok := schemas["EntityRevisionView"].(domain.Row)["properties"].(domain.Row); ok {
		props["snapshot"] = domain.Row{
			"description": "Original entity after-image from entity_revisions; JSON null when the revision recorded a delete",
			"nullable":    true,
		}
	}
	schemas["EntityRevisionListV1"] = obj(domain.Row{
		"revisions": domain.Row{"type": "array", "items": ref("EntityRevisionMeta")},
	}, "revisions")

	branchParam := domain.Row{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}
	paths["/projects/{projectID}/entities/{entityID}/revisions"] = domain.Row{"get": domain.Row{
		"summary":     "List immutable creative-entity revision metadata for revisit pickers",
		"description": "Read-only, private no-store. Requires workspace membership and a branch that currently hosts the entity (or hosted a retained snapshot). Does not return snapshot bodies; use the revision GET for content. Does not restore or mutate head state.",
		"parameters":  []domain.Row{branchParam},
		"responses": domain.Row{
			"200": domain.Row{"description": "Revision metadata newest-first", "content": domain.Row{"application/json": domain.Row{"schema": ref("EntityRevisionListV1")}}},
			"404": domain.Row{"description": "Project, branch, or entity history unavailable"},
		},
	}}
	paths["/projects/{projectID}/entities/{entityID}/revisions/{revision}"] = domain.Row{"get": domain.Row{
		"summary":     "Read one immutable creative-entity revision snapshot",
		"description": "Read-only revisit of entity_revisions rows written by entity.update and related commands. Snapshot may be JSON null for delete revisions. Cache-Control private no-store. Does not restore the head.",
		"parameters":  []domain.Row{branchParam},
		"responses": domain.Row{
			"200": domain.Row{"description": "Immutable revision including original snapshot bytes", "content": domain.Row{"application/json": domain.Row{"schema": ref("EntityRevisionView")}}},
			"404": domain.Row{"description": "Revision not found or not on this branch"},
		},
	}}
}
