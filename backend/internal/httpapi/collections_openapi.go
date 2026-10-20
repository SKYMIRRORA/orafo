package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func collectionCommandPayloadSchemas() map[string]domain.Row {
	return map[string]domain.Row{
		"collection.create":  obj(domain.Row{"id": UUIDSchema(), "definition": ref("CollectionDefinition")}, "id", "definition"),
		"collection.save":    obj(domain.Row{"id": UUIDSchema(), "definition": ref("CollectionDefinition")}, "id", "definition"),
		"collection.archive": obj(domain.Row{"id": UUIDSchema(), "archived": domain.Row{"type": "boolean"}}, "id", "archived"),
		"collection.undo":    obj(domain.Row{"commandId": UUIDSchema(), "digest": StringSchema()}, "commandId", "digest"),
		"collection.place":   obj(domain.Row{"id": UUIDSchema(), "digest": StringSchema(), "projectRevision": intSchema(), "entityIds": arr(UUIDSchema()), "confirmed": domain.Row{"type": "boolean", "const": true}}, "id", "digest", "projectRevision", "entityIds", "confirmed"),
	}
}
func registerCollectionOpenAPI(paths, schemas domain.Row) {
	registerAssetCollectionManagementOpenAPI(paths, schemas)
	entityDef := briefTypeSchema(reflect.TypeOf(domain.CollectionDefinition{}))
	entityProps := entityDef["properties"].(domain.Row)
	entityProps["version"] = domain.Row{"type": "integer", "const": 1}
	entityProps["memberKind"] = domain.Row{"type": "string", "const": ""}
	assetDef := briefTypeSchema(reflect.TypeOf(domain.CollectionDefinition{}))
	assetProps := assetDef["properties"].(domain.Row)
	assetProps["version"] = domain.Row{"type": "integer", "const": 2}
	assetProps["memberKind"] = domain.Row{"type": "string", "const": "asset"}
	assetProps["mode"] = domain.Row{"type": "string", "const": "manual"}
	assetProps["match"] = domain.Row{"type": "string", "const": "all"}
	assetProps["rules"] = domain.Row{"type": "array", "items": domain.Row{}, "maxItems": 0}
	assetProps["excludedIds"] = domain.Row{"type": "array", "items": UUIDSchema(), "maxItems": 0}
	assetDef["required"] = append(assetDef["required"].([]string), "memberKind")
	schemas["CollectionDefinition"] = domain.Row{"oneOf": []domain.Row{entityDef, assetDef}}
	schemas["CollectionResolution"] = briefTypeSchema(reflect.TypeOf(domain.CollectionResolution{}))
	for p, summary := range map[string]string{"/projects/{projectID}/collections": "Read project/branch collections including archived definitions and real limits", "/projects/{projectID}/collections/{collectionID}/preview": "Resolve exact saved collection revision in a consistent branch snapshot; no mutations or generation", "/projects/{projectID}/collections/commands/{commandID}": "Read exact original collection command receipt without resubmitting; 404 does not establish absence"} {
		paths[p] = domain.Row{"get": domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Scoped authenticated read"}}}}
	}
	paths["/projects/{projectID}/collections/preview"] = domain.Row{"post": domain.Row{"summary": "Editor-only pure draft filter preview, no object/placement/Take/Run mutations", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"branchId": UUIDSchema(), "id": StringSchema(), "revision": intSchema(), "definition": ref("CollectionDefinition")}, "branchId", "definition")}}}, "responses": domain.Row{"200": domain.Row{"description": "Exact membership, explicit exclusions, missing identities, project revision and review digest"}}}}
}
