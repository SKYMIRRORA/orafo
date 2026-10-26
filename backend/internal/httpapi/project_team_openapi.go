package httpapi

import (
	"reflect"

	"orafo/internal/domain"
	"orafo/internal/harness"
)

func registerProjectTeamOpenAPI(paths, schemas domain.Row) {
	b := runtimeCoreTypes{schemas}
	for name, v := range map[string]any{
		"ProjectTeamSnapshot": domain.TeamSnapshot{}, "ProjectTeamCommand": domain.TeamCommand{},
		"ProjectTeamReceipt": domain.TeamReceipt{}, "ProjectTeamExecutionList": harness.ProjectCollaborationPlanList{},
	} {
		schemas[name] = b.object(reflect.TypeOf(v), name == "ProjectTeamCommand")
	}
	cmd := schemas["ProjectTeamCommand"].(domain.Row)
	cmd["required"] = []string{"commandId", "branchId", "action", "expectedRevision"}
	props := cmd["properties"].(domain.Row)
	props["commandId"], props["branchId"], props["itemId"] = UUIDSchema(), UUIDSchema(), UUIDSchema()
	props["action"] = domain.Row{"type": "string", "enum": []string{"create", "accept", "decline", "reassign", "submit", "decide", "cancel", "bindExecution"}}
	props["expectedRevision"] = domain.Row{"type": "integer", "minimum": 0, "maximum": 9007199254740991}
	props["completion"] = domain.Row{"type": "string", "enum": []string{"reviewed", "used"}}
	props["decision"] = domain.Row{"type": "string", "enum": []string{"approved", "changes_requested"}}
	branch := []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	response := func(name string) domain.Row {
		return domain.Row{"200": domain.Row{"description": "Scoped actual state or immutable original receipt", "content": domain.Row{"application/json": domain.Row{"schema": ref(name)}}}, "400": domain.Row{"description": "Invalid input or unsupported action"}, "401": domain.Row{"description": "Session required"}, "403": domain.Row{"description": "Current member or operation permission denied"}, "404": domain.Row{"description": "Object or original receipt not confirmed; never resubmit automatically"}, "409": domain.Row{"description": "Current object, assignment or command identity conflict"}}
	}
	paths["/projects/{projectID}/team"] = domain.Row{"get": domain.Row{
		"summary":    "Read project team responsibilities, fixed submissions and safe execution metadata; workspace sharing is explicit, private conversations are excluded",
		"parameters": branch, "responses": response("ProjectTeamSnapshot"),
	}}
	paths["/projects/{projectID}/team/commands"] = domain.Row{"post": domain.Row{
		"summary":     "Create, receive, reassign, submit, review or bind an original task with current permissions, CAS and durable command identity; dispatches no model and adopts no candidate",
		"requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("ProjectTeamCommand")}}},
		"responses":   response("ProjectTeamReceipt"),
	}}
	paths["/projects/{projectID}/team/commands/{commandID}"] = domain.Row{"get": domain.Row{
		"summary":    "Recover the exact original actor-scoped team command receipt; a missing receipt remains unknown and does not write",
		"parameters": branch, "responses": response("ProjectTeamReceipt"),
	}}
	paths["/projects/{projectID}/team/executions"] = domain.Row{"get": domain.Row{
		"summary":    "List only the current author's original Production plan/task/generation metadata for an explicit binding; no prompts, private artifacts or provider tickets",
		"parameters": branch, "responses": response("ProjectTeamExecutionList"),
	}}
}
