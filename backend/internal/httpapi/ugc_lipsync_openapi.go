package httpapi

import (
	"reflect"

	"orafo/internal/domain"
	"orafo/internal/media"
)

func registerUgcLipsyncOpenAPI(paths, schemas domain.Row) {
	operation := func(summary string, request, response domain.Row) domain.Row {
		op := domain.Row{"summary": summary, "responses": domain.Row{
			"200": domain.Row{"description": "Original authenticated local operation receipt", "content": domain.Row{"application/json": domain.Row{"schema": response}}},
			"400": domain.Row{"description": "Invalid or unsupported source; no execution"},
			"401": domain.Row{"description": "Authentication required"},
			"403": domain.Row{"description": "Current source/edit permission, fresh session or CSRF denied"},
			"404": domain.Row{"description": "Original operation not found; GET does not resume writes"},
			"409": domain.Row{"description": "Original identity, digest or source conflict"},
		}}
		if request != nil {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": request}}}
		}
		return op
	}
	id := UUIDSchema()
	schemas["UgcLipsyncPrepare"] = briefTypeSchema(reflect.TypeOf(media.UgcLipsyncPrepare{}))
	schemas["UgcLipsyncOperation"] = briefTypeSchema(reflect.TypeOf(media.UgcLipsyncOperation{}))
	schemas["UgcLipsyncCapability"] = briefTypeSchema(reflect.TypeOf(media.UgcLipsyncCapability{}))
	properties := schemas["UgcLipsyncOperation"].(domain.Row)["properties"].(domain.Row)
	properties["state"] = domain.Row{"type": "string", "enum": []string{"prepared", "running", "unknown", "succeeded", "failed", "cancelled"}}
	paths["/ugc-lipsync/capabilities"] = domain.Row{"get": operation("Read authenticated actual local neural lip-sync readiness; missing models or failed inference probe is unavailable", nil, ref("UgcLipsyncCapability"))}
	parameters := []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": id}}
	base := "/projects/{projectID}/ugc-lipsync"
	prepare := operation("Check and freeze two real video/audio originals; does not run lip-sync", ref("UgcLipsyncPrepare"), ref("UgcLipsyncOperation"))
	prepare["parameters"] = parameters
	prepare["description"] = "Current owner/editor, project/branch/source authorization and cookie CSRF/fresh session required. Both distinct assets must have one original Take in the same project and branch. Freeze original identities, SHA, probe facts and engine profile. First CPU profile: 10s,720p input pixels,integer fps<=30,300 frames; audio/video duration difference<=100ms. Missing model/runtime fails closed; no audio-mux substitute."
	paths[base+"/prepare"] = domain.Row{"post": prepare}
	parameters = append(append([]domain.Row{}, parameters...), domain.Row{"name": "operationID", "in": "path", "required": true, "schema": id})
	read := operation("Read exact actor-owned original lip-sync operation; never dispatch or create a new identity", nil, ref("UgcLipsyncOperation"))
	read["parameters"] = append(append([]domain.Row{}, parameters...), domain.Row{"name": "branchId", "in": "query", "required": true, "schema": id})
	paths[base+"/{operationID}"] = domain.Row{"get": read}
	for _, action := range []string{"execute", "cancel"} {
		body := obj(domain.Row{"branchId": id}, "branchId")
		if action == "execute" {
			body = obj(domain.Row{"branchId": id, "expectedDigest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}}, "branchId", "expectedDigest")
		}
		op := operation("Explicitly "+action+" original lip-sync operation", body, ref("UgcLipsyncOperation"))
		op["parameters"] = parameters
		op["description"] = "Recheck current editing permission, both frozen originals and engine. Execute requires the reviewed digest and one durable dispatch claim. Unknown writes are recovered by GET original identity. Real MP4 output is decoded and probed before registering a new unselected candidate; never adopts, replaces original media or changes timeline. No caller-supplied URL, path, script or model."
		paths[base+"/{operationID}/"+action] = domain.Row{"post": op}
	}
}
