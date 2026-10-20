package httpapi

import "orafo/internal/domain"

func registerProjectCreationOpenAPI(paths, schemas domain.Row) {
	response := func(schema domain.Row) domain.Row {
		return domain.Row{"description": "Success", "content": domain.Row{"application/json": domain.Row{"schema": schema}}}
	}
	operation := func(summary string, request, result domain.Row) domain.Row {
		o := domain.Row{"summary": summary, "responses": domain.Row{"200": response(result), "default": domain.Row{"description": "Structured error", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}}}
		if request != nil {
			o["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": request}}}
		}
		return o
	}
	key := domain.Row{"type": "string", "minLength": 1, "maxLength": 128, "pattern": "^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$", "description": "Case-sensitive stable operation identity within the authenticated actor/workspace. New clients use UUIDs; legacy ASCII keys remain supported."}
	request := obj(domain.Row{
		"name":        domain.Row{"type": "string", "minLength": 1, "maxLength": 300, "description": "Trimmed before hashing; 1–300 UTF-8 bytes, no NUL."},
		"kind":        domain.Row{"type": "string", "enum": []string{"blank", "visual", "narrative", "audio"}},
		"description": domain.Row{"type": "string", "maxLength": 16000, "description": "At most 16000 UTF-8 bytes, no NUL; whitespace preserved."},
	}, "name", "kind", "description")
	schemas["ProjectCreationRequest"] = request
	inputDescription := domain.Row{}
	for k, v := range request["properties"].(domain.Row)["description"].(domain.Row) {
		inputDescription[k] = v
	}
	// Recovery also covers commands committed before the new input-size limit.
	request["properties"].(domain.Row)["description"] = domain.Row{"type": "string", "description": "Original saved description; historical receipts are not subject to the current creation input-size limit."}
	input := obj(domain.Row{"name": request["properties"].(domain.Row)["name"], "kind": request["properties"].(domain.Row)["kind"], "description": inputDescription, "actorId": UUIDSchema(), "workspaceId": UUIDSchema()}, "name", "kind")
	input["dependentRequired"] = domain.Row{"actorId": []string{"workspaceId"}, "workspaceId": []string{"actorId"}}
	input["description"] = "Maximum raw body 128 KiB. New clients must include actorId/workspaceId; both must match authentication. Omission of both is legacy compatibility. No query parameters."
	post := operation("Atomically create a project or return the original project for the same actor/workspace operation and canonical payload", input, ref("Project"))
	post["parameters"] = []domain.Row{{"name": "Idempotency-Key", "in": "header", "required": false, "schema": key, "description": "Required for recoverable clients. Omission generates a new operation for legacy clients. Different payload for a committed key returns 409."}}
	post["responses"].(domain.Row)["201"] = response(ref("Project"))
	delete(post["responses"].(domain.Row), "200")
	paths["/projects"].(domain.Row)["post"] = post
	schemas["ProjectCreationReceipt"] = obj(domain.Row{
		"schemaVersion": domain.Row{"type": "integer", "const": 1}, "type": domain.Row{"type": "string", "const": "project.create"},
		"operationId": key, "workspaceId": UUIDSchema(), "actorId": UUIDSchema(), "commandId": UUIDSchema(), "projectId": UUIDSchema(),
		"request": ref("ProjectCreationRequest"), "project": ref("Project"),
	}, "schemaVersion", "type", "operationId", "workspaceId", "actorId", "commandId", "projectId", "request", "project")
	get := operation("Read an immutable original creation receipt for the authenticated actor/workspace; active read-only members can recover. 404 does not prove there is no in-flight create. Never cached. No query parameters.", nil, ref("ProjectCreationReceipt"))
	get["parameters"] = []domain.Row{{"name": "operationId", "in": "path", "required": true, "schema": key}}
	paths["/project-creation-requests/{operationId}"] = domain.Row{"get": get}
}
