package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func entityDetailPayloadSchemas() map[string]domain.Row {
	id := UUIDSchema()
	pin := briefTypeSchema(reflect.TypeOf(domain.DetailPin{}))
	body := briefTypeSchema(reflect.TypeOf(domain.DetailBody{}))
	return map[string]domain.Row{
		"entityDetails.save":           obj(domain.Row{"id": id, "entityId": id, "kind": domain.Row{"type": "string", "enum": []string{"identity", "costume", "expression", "pose", "productVariant", "environment"}}, "body": body}, "id", "entityId", "kind", "body"),
		"entityDetails.confirm":        obj(domain.Row{"id": id, "versionId": id, "reason": StringSchema()}, "id", "versionId"),
		"entityDetails.withdraw":       obj(domain.Row{"id": id, "versionId": id, "reason": StringSchema()}, "id", "versionId", "reason"),
		"entityDetails.bindings.apply": obj(domain.Row{"entityId": id, "bindingIds": arr(id), "detailPin": pin, "previewDigest": StringSchema()}, "entityId", "bindingIds", "detailPin", "previewDigest"),
	}
}
func registerEntityDetailsOpenAPI(paths, schemas domain.Row) {
	schemas["DetailBody"] = briefTypeSchema(reflect.TypeOf(domain.DetailBody{}))
	schemas["DetailPin"] = briefTypeSchema(reflect.TypeOf(domain.DetailPin{}))
	response := domain.Row{"200": domain.Row{"description": "Authorized current branch data; confirmations are separate from Take adoption", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"type": "object", "additionalProperties": true}}}}}
	parameters := []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/entity-details/{entityID}"] = domain.Row{"get": domain.Row{"summary": "Read independent identity and state versions, evidence, locks and actual bindings", "parameters": parameters, "responses": response}}
	paths["/projects/{projectID}/entity-details/{entityID}/binding-preview"] = domain.Row{"post": domain.Row{"summary": "Read-only exact binding upgrade preview with source and protection digest", "parameters": parameters, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"bindingIds": arr(UUIDSchema()), "detailPin": ref("DetailPin")}, "bindingIds", "detailPin")}}}, "responses": response}}
	paths["/projects/{projectID}/entity-detail-commands/{commandID}"] = domain.Row{"get": domain.Row{"summary": "SELECT-only receipt; 404 never means safe automatic retry", "parameters": parameters, "responses": response}}
}
