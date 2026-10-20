package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func assetOrganizationPayloadSchemas() map[string]domain.Row {
	return map[string]domain.Row{
		"assetMetadata.organize": obj(domain.Row{"assetIds": assetScopeSchema(), "rules": assetRulesSchema(), "digest": StringSchema()}, "assetIds", "rules", "digest"),
		"assetMetadata.undo":     obj(domain.Row{"batchCommandId": UUIDSchema(), "digest": StringSchema()}, "batchCommandId", "digest"),
	}
}
func assetScopeSchema() domain.Row {
	return domain.Row{"type": "array", "items": UUIDSchema(), "minItems": 1, "maxItems": domain.AssetOrganizationLimit, "uniqueItems": true}
}
func assetRulesSchema() domain.Row {
	enum := func(v ...string) domain.Row { return domain.Row{"type": "string", "enum": v} }
	tags := domain.Row{"type": "array", "items": domain.Row{"type": "string", "minLength": 1, "maxLength": 80}, "maxItems": 50, "uniqueItems": true}
	return obj(domain.Row{
		"name":       obj(domain.Row{"mode": enum("keep", "prefix", "suffix", "number"), "text": domain.Row{"type": "string", "maxLength": 300}, "start": domain.Row{"type": "integer", "minimum": 0, "maximum": 999999999}, "digits": domain.Row{"type": "integer", "minimum": 1, "maximum": 9}}, "mode", "text", "start", "digits"),
		"tags":       obj(domain.Row{"mode": enum("keep", "add", "remove", "replace"), "values": tags}, "mode", "values"),
		"purpose":    obj(domain.Row{"mode": enum("keep", "set", "clear"), "value": domain.Row{"type": "string", "maxLength": 500}}, "mode", "value"),
		"collection": obj(domain.Row{"mode": enum("keep", "add", "remove"), "id": StringSchema()}, "mode", "id"),
	}, "name", "tags", "purpose", "collection")
}
func registerAssetOrganizationOpenAPI(paths, schemas domain.Row) {
	schemas["AssetOrganizationRules"] = assetRulesSchema()
	schemas["AssetOrganizationPreview"] = briefTypeSchema(reflect.TypeOf(domain.AssetOrganizationPreview{}))
	schemas["AssetOrganizationUndoPreview"] = briefTypeSchema(reflect.TypeOf(domain.AssetOrganizationUndoPreview{}))
	metadata := obj(domain.Row{"id": UUIDSchema(), "workspaceId": UUIDSchema(), "projectId": UUIDSchema(), "assetId": UUIDSchema(), "displayName": StringSchema(), "tags": arr(StringSchema()), "purpose": StringSchema(), "revision": intSchema(), "fieldWrites": domain.Row{"type": "object", "additionalProperties": obj(domain.Row{"revision": intSchema(), "commandId": UUIDSchema()}, "revision", "commandId")}, "createdAt": StringSchema(), "updatedAt": StringSchema()}, "id", "workspaceId", "projectId", "assetId", "displayName", "tags", "purpose", "revision", "fieldWrites", "createdAt", "updatedAt")
	schemas["AssetMetadata"] = metadata
	batch := obj(domain.Row{"commandId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "actorId": UUIDSchema(), "assetIds": assetScopeSchema(), "createdAt": StringSchema(), "undoneBy": nullable(UUIDSchema()), "preview": ref("AssetOrganizationPreview")}, "commandId", "projectId", "branchId", "actorId", "assetIds", "createdAt", "undoneBy", "preview")
	response := func(schema domain.Row) domain.Row {
		return domain.Row{"description": "Scoped authenticated result", "content": domain.Row{"application/json": domain.Row{"schema": schema}}}
	}
	outputs := map[string]domain.Row{
		"/projects/{projectID}/asset-metadata":                          obj(domain.Row{"items": arr(metadata), "limits": domain.Row{"type": "object", "additionalProperties": intSchema()}}, "items", "limits"),
		"/projects/{projectID}/asset-organization/batches":              obj(domain.Row{"items": arr(batch), "nextCursor": nullable(StringSchema())}, "items", "nextCursor"),
		"/projects/{projectID}/asset-organization/commands/{commandID}": obj(domain.Row{"commandId": UUIDSchema(), "type": domain.Row{"type": "string", "enum": []string{"assetMetadata.organize", "assetMetadata.undo"}}, "actorId": UUIDSchema(), "branchId": UUIDSchema(), "result": ref("CommandResult")}, "commandId", "type", "actorId", "branchId", "result"),
	}
	for p, summary := range map[string]string{
		"/projects/{projectID}/asset-metadata":                          "Read project-shared mutable metadata without changing immutable originals",
		"/projects/{projectID}/asset-organization/batches":              "Read durable organization history across branches using opaque cursor",
		"/projects/{projectID}/asset-organization/commands/{commandID}": "Read the actor's original receipt; 404 never authorizes a new submission",
	} {
		paths[p] = domain.Row{"get": domain.Row{"summary": summary, "responses": domain.Row{"200": response(outputs[p])}}}
	}
	paths["/projects/{projectID}/asset-organization/batches"].(domain.Row)["get"].(domain.Row)["parameters"] = []domain.Row{{"name": "cursor", "in": "query", "schema": StringSchema()}}
	for p, input := range map[string]domain.Row{
		"/projects/{projectID}/asset-organization/preview":                          briefTypeSchema(reflect.TypeOf(domain.AssetOrganizationInput{})),
		"/projects/{projectID}/asset-organization/batches/{commandID}/undo-preview": obj(domain.Row{"branchId": UUIDSchema()}, "branchId"),
	} {
		output := ref("AssetOrganizationPreview")
		if p == "/projects/{projectID}/asset-organization/batches/{commandID}/undo-preview" {
			output = ref("AssetOrganizationUndoPreview")
		}
		paths[p] = domain.Row{"post": domain.Row{"summary": "Pure consistent preview; no domain writes", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": input}}}, "responses": domain.Row{"200": response(output)}}}
	}
}
