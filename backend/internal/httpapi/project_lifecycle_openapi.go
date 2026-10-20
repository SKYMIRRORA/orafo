package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func lifecycleCommandPayloadSchemas() map[string]domain.Row {
	id, str := UUIDSchema(), StringSchema()
	reason := domain.Row{"type": "string", "minLength": 1, "maxLength": 2000}
	info := briefTypeSchema(reflect.TypeOf(domain.ProvisionInformation{}))
	out := map[string]domain.Row{
		"project.lifecycle.arrange":          obj(domain.Row{"leadUserId": str, "dueDate": str, "reason": reason}, "reason"),
		"project.lifecycle.trackBranch":      obj(domain.Row{"branchId": id, "targetBasisDigest": str, "confirmed": boolSchema(), "reason": reason}, "branchId", "targetBasisDigest", "confirmed", "reason"),
		"project.lifecycle.provide":          obj(domain.Row{"baseDigest": str, "deliveryRevisionId": id, "manifestSha256": str, "information": info}, "baseDigest", "deliveryRevisionId", "manifestSha256", "information"),
		"project.lifecycle.correctProvision": obj(domain.Row{"eventId": id, "mode": domain.Row{"type": "string", "enum": []string{"correct", "void"}}, "information": info, "reason": reason}, "eventId", "mode", "reason"),
	}
	for _, action := range []string{"begin", "pause", "resume", "reopen"} {
		out["project.lifecycle."+action] = obj(domain.Row{"reason": reason}, "reason")
	}
	return out
}
func registerLifecycleOpenAPI(paths, schemas domain.Row) {
	schemas["ProjectLifecycleSummary"] = obj(domain.Row{"projectId": UUIDSchema(), "projectRevision": domain.Row{"type": "integer"}, "phase": ref("ProjectPhase"), "lead": obj(domain.Row{"id": StringSchema(), "name": StringSchema(), "available": boolSchema()}, "name", "available"), "branch": obj(domain.Row{"id": UUIDSchema(), "name": StringSchema()}, "id", "name"), "dueDate": StringSchema(), "pausedAt": StringSchema(), "checkedAt": domain.Row{"type": "string", "format": "date-time"}}, "projectId", "projectRevision", "phase", "lead", "branch", "dueDate", "pausedAt", "checkedAt")
	schemas["ProjectLifecycleSummaryBatch"] = obj(domain.Row{"items": domain.Row{"type": "array", "maxItems": 12, "items": ref("ProjectLifecycleSummary")}, "issues": domain.Row{"type": "array", "maxItems": 12, "items": obj(domain.Row{"projectId": UUIDSchema(), "code": domain.Row{"type": "string", "enum": []string{"not_found", "summary_unavailable"}}, "message": StringSchema()}, "projectId", "code", "message")}}, "items", "issues")
	paths["/project-lifecycle-summaries"] = domain.Row{"get": domain.Row{"summary": "Read 1–12 scoped tracked-branch lifecycle summaries with per-item issues and actual checkedAt; unknown summaries are not matching-filter failures", "parameters": []domain.Row{{"name": "ids", "in": "query", "required": true, "schema": StringSchema(), "description": "Comma-separated distinct project UUIDs; maximum 12"}}, "responses": domain.Row{"200": domain.Row{"description": "items contain only project identity/revision, phase, lead, dueDate, pausedAt, branch and checkedAt; issues contain projectId/code/message"}, "400": domain.Row{"description": "Invalid or excessive requested identities"}}}}
	paths["/project-lifecycle-summaries"].(domain.Row)["get"].(domain.Row)["responses"].(domain.Row)["200"].(domain.Row)["content"] = domain.Row{"application/json": domain.Row{"schema": ref("ProjectLifecycleSummaryBatch")}}
	schemas["ProjectLifecycle"] = briefTypeSchema(reflect.TypeOf(domain.ProjectLifecycle{}))
	schemas["ProjectPhase"] = briefTypeSchema(reflect.TypeOf(domain.ProjectPhase{}))
	schemas["ProvisionInformation"] = briefTypeSchema(reflect.TypeOf(domain.ProvisionInformation{}))
	paths["/projects/{projectID}/overview"] = domain.Row{"get": domain.Row{"summary": "Read scoped project lifecycle, actual requirements, fixed review/package evidence and append-only provision history; previewBranchId never changes tracked branch", "responses": domain.Row{"200": domain.Row{"description": "Consistent actual project overview"}}}}
	paths["/projects/{projectID}/lifecycle/commands/{commandID}"] = domain.Row{"get": domain.Row{"summary": "Read the exact committed lifecycle receipt only; 404 remains unknown and never executes", "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Command identity, actor and saved receipt"}, "404": domain.Row{"description": "Original result not confirmed; no write"}}}}
	paths["/projects/{projectID}/lifecycle/provide"] = domain.Row{"post": domain.Row{"summary": "Record explicit human provision after physical SHA verification and transactional permissions/CAS; sends nothing and does not assert recipient acceptance", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("Command")}}}, "responses": domain.Row{"200": domain.Row{"description": "Immutable provision event and exact receipt"}, "409": domain.Row{"description": "Changed work basis or revision"}, "422": domain.Row{"description": "Fixed package absent or file integrity unavailable"}}}}
}
