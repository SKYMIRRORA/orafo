package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerRenderPlanOpenAPI(paths, schemas domain.Row) {
	schemas["RenderPlan"] = briefTypeSchema(reflect.TypeOf(domain.RenderPlan{}))
	schemas["RenderPlanResponse"] = briefTypeSchema(reflect.TypeOf(domain.RenderPlanResponse{}))
	schemas["AudioPreviewResponse"] = briefTypeSchema(reflect.TypeOf(domain.AudioPreviewResponse{}))
	response := func(v domain.Row) domain.Row {
		return domain.Row{"description": "Current authorized exact scope; private no-store; no domain writes", "content": domain.Row{"application/json": domain.Row{"schema": v}}}
	}
	errors := func() domain.Row {
		return domain.Row{"400": domain.Row{"description": "Invalid/duplicate fields"}, "401": domain.Row{"description": "Unauthenticated"}, "403": domain.Row{"description": "Access revoked"}, "404": domain.Row{"description": "Scope/ticket absent or expired; GET never recreates"}, "409": domain.Row{"description": "Current plan changed, request identity reused or proxy not ready"}, "413": domain.Row{"description": "Complete plan or proxy budget exceeded; no partial result"}, "422": domain.Row{"description": "Unsupported source or plan feature"}, "429": domain.Row{"description": "Bounded preparation capacity exhausted"}, "503": domain.Row{"description": "Actual source, renderer or storage unavailable"}}
	}
	branch := domain.Row{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}
	params := []domain.Row{branch, {"name": "mode", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"final", "animatic"}, "default": "final"}}}
	for _, k := range []string{"width", "height", "projectRevision", "branchHeadRevision", "timelineRevision"} {
		params = append(params, domain.Row{"name": k, "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1}})
	}
	rs := errors()
	rs["200"] = response(ref("RenderPlanResponse"))
	paths["/projects/{projectID}/render-plan"] = domain.Row{"get": domain.Row{"summary": "Compile read-only v2 plan from fixed exact snapshot and verified actual originals; no audio preparation", "parameters": params, "responses": rs}}
	base := "/projects/{projectID}/render-preview/audio"
	rs = errors()
	rs["200"] = response(ref("AudioPreviewResponse"))
	rs["202"] = response(ref("AudioPreviewResponse"))
	paths[base+"/prepare"] = domain.Row{"post": domain.Row{"summary": "Explicit Play interest; actor/workspace/project/branch/requestId idempotent, transient cache only", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"branchId": UUIDSchema(), "planDigest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "requestId": UUIDSchema()}, "branchId", "planDigest", "requestId")}}}, "responses": rs}}
	for _, suffix := range []string{"/tickets/{ticketID}", "/requests/{requestID}"} {
		rs = errors()
		rs["200"] = response(ref("AudioPreviewResponse"))
		paths[base+suffix] = domain.Row{"get": domain.Row{"summary": "Read original interest only; never calculate or retry", "parameters": []domain.Row{branch}, "responses": rs}, "delete": domain.Row{"summary": "Cancel only this authenticated caller's interest; final interest stops unfinished calculation", "parameters": []domain.Row{branch}, "responses": rs}}
	}
	rs = errors()
	for _, status := range []string{"200", "206"} {
		rs[status] = domain.Row{"description": "Verified same-plan AAC192k/48k/stereo; Range and conditions recheck permission, current scope, expiry and full SHA", "content": domain.Row{"audio/mp4": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}
	}
	paths[base+"/tickets/{ticketID}/file"] = domain.Row{"get": domain.Row{"summary": "Private checked programme audio bytes", "parameters": []domain.Row{branch}, "responses": rs}}
	// Old clients can omit schemaVersion/digest, but every newly accepted job is v2.
	request := obj(domain.Row{"id": UUIDSchema(), "schemaVersion": domain.Row{"type": "integer", "const": 2}, "branchId": UUIDSchema(), "mode": domain.Row{"type": "string", "enum": []string{"final", "animatic"}}, "width": intSchema(), "height": intSchema(), "expectedPlanDigest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}})
	rs = errors()
	rs["202"] = response(obj(domain.Row{"id": UUIDSchema(), "status": StringSchema(), "branchId": UUIDSchema(), "snapshotRevision": intSchema(), "planDigest": StringSchema(), "statusUrl": StringSchema()}, "id", "status", "branchId", "snapshotRevision", "statusUrl"))
	paths["/projects/{projectID}/render"] = domain.Row{"post": domain.Row{"summary": "Accept immutable v2 render plan after actual source validation and final transactional CAS; old jobs keep legacy workflow", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": request}}}, "responses": rs}}
}
