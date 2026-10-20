package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerProgramPreviewOpenAPI(paths, schemas domain.Row) {
	schema := briefTypeSchema(reflect.TypeOf(domain.ProgramPreviewResponse{}))
	p := schema["properties"].(domain.Row)
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	p["kind"] = domain.Row{"type": "string", "const": domain.ProgramPreviewKind}
	p["rendition"] = domain.Row{"type": "string", "const": domain.ProgramPreviewRendition}
	p["status"] = domain.Row{"type": "string", "enum": []string{"preparing", "ready", "failed", "cancelled"}}
	schemas["ProgramPreviewResponse"] = schema
	response := func() domain.Row {
		return domain.Row{"description": "Exact authorized program interest; private no-store; no domain writes", "content": domain.Row{"application/json": domain.Row{"schema": ref("ProgramPreviewResponse")}}}
	}
	errors := func() domain.Row {
		return domain.Row{
			"400": domain.Row{"description": "Unknown/duplicate/invalid body or query"}, "401": domain.Row{"description": "Unauthenticated"}, "403": domain.Row{"description": "Permission or CSRF rejected"}, "404": domain.Row{"description": "Scope/interest missing or expired; GET never prepares"}, "409": domain.Row{"description": "Plan changed, request reused with another plan or file not ready"}, "413": domain.Row{"description": "Complete output/source budget exceeded; no partial output"}, "422": domain.Row{"description": "Unsupported exact plan feature"}, "429": domain.Row{"description": "Shared audio+program computation capacity exhausted"}, "503": domain.Row{"description": "Source/renderer/cache unavailable"}}
	}
	branch := domain.Row{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}
	base := "/projects/{projectID}/render-preview/program"
	rs := errors()
	rs["200"] = response()
	rs["202"] = response()
	paths[base+"/prepare"] = domain.Row{"post": domain.Row{"summary": "Explicit transient same-plan complete MP4 preview; fixed original rendition; not a domain Run/export", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"branchId": UUIDSchema(), "planDigest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "requestId": UUIDSchema()}, "branchId", "planDigest", "requestId")}}}, "responses": rs}}
	for _, id := range []string{"ticketID", "requestID"} {
		suffix := "/tickets/{ticketID}"
		if id == "requestID" {
			suffix = "/requests/{requestID}"
		}
		params := []domain.Row{branch, {"name": id, "in": "path", "required": true, "schema": UUIDSchema()}}
		rs = errors()
		rs["200"] = response()
		paths[base+suffix] = domain.Row{"get": domain.Row{"summary": "Read original program interest only; never prepare/rebind", "parameters": params, "responses": rs}, "delete": domain.Row{"summary": "Cancel only this actor's program interest; final interest aborts unfinished calculation", "parameters": params, "responses": rs}}
	}
	rs = errors()
	for _, status := range []string{"200", "206"} {
		rs[status] = domain.Row{"description": "Complete exact-plan H264/AAC MP4; Range rechecks scope/permission/expiry/integrity", "content": domain.Row{"video/mp4": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}
	}
	rs["304"] = domain.Row{"description": "Unchanged verified file; authorization and plan checks still performed; no body"}
	rs["416"] = domain.Row{"description": "Requested byte range unsatisfiable after authorization; no MP4 bytes"}
	paths[base+"/tickets/{ticketID}/file"] = domain.Row{"get": domain.Row{"summary": "Private current authorized complete program bytes", "parameters": []domain.Row{branch, {"name": "ticketID", "in": "path", "required": true, "schema": UUIDSchema()}}, "responses": rs}}
}
