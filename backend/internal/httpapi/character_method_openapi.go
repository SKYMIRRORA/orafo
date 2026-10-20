package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerCharacterMethodSourcesOpenAPI(paths, schemas domain.Row) {
	schemas["CharacterMethodSourceRequestV1"] = briefTypeSchema(reflect.TypeOf(domain.CharacterMethodSourceRequestV1{}))
	schemas["CharacterMethodSourcePreviewV1"] = briefTypeSchema(reflect.TypeOf(domain.CharacterMethodSourcePreviewV1{}))
	paths["/projects/{projectID}/character-methods/source-preview"] = domain.Row{"post": domain.Row{"summary": "Read-only exact character identity/reference source preview; verifies original image bytes and current access; never confirms identity or submits generation", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("CharacterMethodSourceRequestV1")}}}, "responses": domain.Row{"200": domain.Row{"description": "Current scoped original source and exact byte checks", "content": domain.Row{"application/json": domain.Row{"schema": ref("CharacterMethodSourcePreviewV1")}}}}}}
}
