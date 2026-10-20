package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func brandCommandPayloadSchemas() map[string]domain.Row {
	id, str := UUIDSchema(), StringSchema()
	body := briefTypeSchema(reflect.TypeOf(domain.BrandDocument{}))
	return map[string]domain.Row{
		"brandKit.create":  obj(domain.Row{"id": id, "name": str, "document": body}, "id", "name", "document"),
		"brandKit.save":    obj(domain.Row{"id": id, "name": str, "document": body}, "id", "name", "document"),
		"brandKit.publish": obj(domain.Row{"id": id, "revisionId": id, "bodyHash": str, "note": str}, "id", "revisionId", "bodyHash", "note"),
		"brandKit.archive": obj(domain.Row{"id": id, "archived": boolSchema()}, "id", "archived"),
		"brandKit.pin":     obj(domain.Row{"id": id, "kitId": id, "revisionId": id, "impactDigest": str}, "id", "kitId", "revisionId", "impactDigest"),
		"brandKit.place":   obj(domain.Row{"pinId": id, "revisionId": id, "variantId": id, "entityId": id, "layerId": id, "x": numberSchema(), "y": numberSchema(), "width": numberSchema()}, "pinId", "revisionId", "variantId", "entityId", "layerId", "x", "y", "width"),
	}
}
func registerBrandOpenAPI(paths, schemas domain.Row) {
	for suffix, description := range map[string]string{"": "Workspace member-scoped brand directory and real upload/font capabilities", "/impact": "Read explicit project upgrade impact and version digest", "/commands/{commandID}": "GET-only same-command receipt; 404 is not proof of non-delivery"} {
		paths["/projects/{projectID}/brand-kits"+suffix] = domain.Row{"get": domain.Row{"summary": description, "responses": domain.Row{"200": domain.Row{"description": "Authorized scoped state"}}}}
	}
	paths["/projects/{projectID}/brand-kits/commands"] = domain.Row{"post": domain.Row{"summary": "Verify original asset bytes and execute exact brand command with CAS; generic writes cannot bypass source proof", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("Command")}}}, "responses": domain.Row{"200": domain.Row{"description": "Committed or replayed exact command receipt"}}}}
	schemas["BrandDocument"] = briefTypeSchema(reflect.TypeOf(domain.BrandDocument{}))
	schemas["BrandPin"] = briefTypeSchema(reflect.TypeOf(domain.BrandPin{}))
	schemas["BrandLayerRef"] = briefTypeSchema(reflect.TypeOf(domain.BrandLayerRef{}))
}
