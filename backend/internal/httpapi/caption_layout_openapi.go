package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
)

func registerCaptionLayoutOpenAPI(paths, schemas domain.Row) {
	schemas["CaptionStyle"] = briefTypeSchema(reflect.TypeOf(domain.CaptionStyle{}))
	schemas["CaptionLayout"] = briefTypeSchema(reflect.TypeOf(media.CaptionLayout{}))
	for p, summary := range map[string]string{"/projects/{projectID}/captions/capabilities": "Read actual fixed font identities, character limit and default normalized style", "/projects/{projectID}/captions/{captionID}/layout-preview": "Read-only actual FFmpeg transparent glyph preview at exact saved caption revision, branch and output size; no Asset/Take/command writes", "/projects/{projectID}/captions/commands/{commandID}": "Read original caption command receipt without executing; 404 does not establish request absence"} {
		paths[p] = domain.Row{"get": domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Scoped authenticated read result"}}}}
	}
	paths["/projects/{projectID}/captions/layout-preview"] = domain.Row{"post": domain.Row{"summary": "Editor-only disposable draft glyph computation; no Asset/Take/command writes; selected fixed-font glyph failure never falls back", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"text": StringSchema(), "startTick": intSchema(), "endTick": intSchema(), "style": domain.Row{"anyOf": []domain.Row{ref("CaptionStyle"), {"type": "null"}}}, "width": intSchema(), "height": intSchema()}, "text", "startTick", "endTick", "width", "height")}}}, "responses": domain.Row{"200": domain.Row{"description": "Transparent PNG, actual bounds including outline, frozen input hash and warnings", "content": domain.Row{"application/json": domain.Row{"schema": ref("CaptionLayout")}}}}}}
}
