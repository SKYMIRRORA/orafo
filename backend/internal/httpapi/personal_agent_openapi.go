package httpapi

import "orafo/internal/domain"

func registerPersonalAgentOpenAPI(paths, schemas domain.Row) {
	text := func(max int) domain.Row { return domain.Row{"type": "string", "maxLength": max} }
	list := func(item domain.Row, max int) domain.Row {
		return domain.Row{"type": "array", "items": item, "maxItems": max}
	}
	stamp := domain.Row{"type": "string", "format": "date-time", "maxLength": 40}
	schemas["PersonalAgentProfile"] = obj(domain.Row{"name": domain.Row{"type": "string", "minLength": 1, "maxLength": 40}, "instructions": text(2000)}, "name", "instructions")
	schemas["PersonalAgentMemory"] = obj(domain.Row{"id": UUIDSchema(), "text": domain.Row{"type": "string", "minLength": 1, "maxLength": 500}, "createdAt": stamp}, "id", "text", "createdAt")
	schemas["PersonalAgentTask"] = obj(domain.Row{
		"id": UUIDSchema(), "instruction": domain.Row{"type": "string", "minLength": 1, "maxLength": 4000},
		"projectId": UUIDSchema(), "projectTitle": text(200),
		"state":  domain.Row{"type": "string", "enum": []string{"running", "needs_attention", "completed", "stopped", "unknown"}},
		"runIds": list(UUIDSchema(), 12), "receipts": list(domain.Row{"type": "string", "minLength": 1, "maxLength": 500}, 12),
		"reply": text(4000), "createdAt": stamp, "updatedAt": stamp,
	}, "id", "instruction", "state", "runIds", "receipts", "reply", "createdAt", "updatedAt")
	schemas["PersonalAgentState"] = obj(domain.Row{
		"revision": domain.Row{"type": "integer", "format": "int64", "minimum": 0, "maximum": 9007199254740990},
		"profile":  ref("PersonalAgentProfile"), "memories": list(ref("PersonalAgentMemory"), 256), "tasks": list(ref("PersonalAgentTask"), 24),
	}, "revision", "profile", "memories", "tasks")
	content := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	responses := func() domain.Row {
		return domain.Row{"200": domain.Row{"description": "Personal state for the current user and workspace only", "content": content(ref("PersonalAgentState"))}, "default": domain.Row{"description": "Structured error", "content": content(ref("Error"))}}
	}
	putResponses := responses()
	putResponses["409"] = domain.Row{"description": "Expected revision is stale; re-read current state before saving", "content": content(ref("Error"))}
	paths["/personal-agent"] = domain.Row{
		"get": domain.Row{"summary": "Read current user's personal agent in this workspace; default revision 0, name 小拍 and empty arrays", "responses": responses()},
		"put": domain.Row{"deprecated": true, "summary": "Legacy replacement is read-only and rejects writes; use semantic profile/memory endpoints. Runtime tasks cannot be authored by clients.", "requestBody": domain.Row{"required": true, "content": content(ref("PersonalAgentState"))}, "responses": domain.Row{"403": domain.Row{"description": "Legacy personal state is read-only", "content": content(ref("Error"))}}},
	}
	registerPersonalSemanticOpenAPI(paths, schemas)
}

func registerPersonalSemanticOpenAPI(paths, schemas domain.Row) {
	revision := domain.Row{"type": "integer", "minimum": 0, "maximum": 9007199254740990}
	text := func(max int) domain.Row { return domain.Row{"type": "string", "maxLength": max} }
	stamp := domain.Row{"type": "string", "format": "date-time"}
	schemas["PersonalProfile"] = obj(domain.Row{"revision": revision, "name": text(40), "instructions": text(2000)}, "revision", "name", "instructions")
	schemas["PersonalMemory"] = obj(domain.Row{"id": UUIDSchema(), "messageId": UUIDSchema(), "text": text(500), "projectId": UUIDSchema(), "revision": revision, "status": domain.Row{"type": "string", "enum": []string{"active", "inactive", "deleted"}}, "createdAt": stamp, "updatedAt": stamp, "supersedesId": UUIDSchema()}, "id", "messageId", "text", "revision", "status", "createdAt", "updatedAt")
	schemas["PersonalMemories"] = obj(domain.Row{"memories": domain.Row{"type": "array", "items": ref("PersonalMemory"), "maxItems": 256}}, "memories")
	schemas["CreatePersonalMemory"] = obj(domain.Row{"id": UUIDSchema(), "messageId": UUIDSchema(), "text": domain.Row{"type": "string", "minLength": 1, "maxLength": 500}, "projectId": UUIDSchema(), "supersedesId": UUIDSchema(), "supersedesRevision": revision}, "id", "messageId", "text")
	schemas["PatchPersonalMemory"] = obj(domain.Row{"messageId": UUIDSchema(), "expectedRevision": revision, "text": domain.Row{"type": "string", "minLength": 1, "maxLength": 500}, "status": domain.Row{"type": "string", "enum": []string{"active", "inactive"}}}, "messageId", "expectedRevision")
	schemas["DeletePersonalMemory"] = obj(domain.Row{"messageId": UUIDSchema(), "expectedRevision": revision}, "messageId", "expectedRevision")
	schemas["PatchPersonalProfile"] = obj(domain.Row{"messageId": UUIDSchema(), "expectedRevision": revision, "name": domain.Row{"type": "string", "minLength": 1, "maxLength": 40}, "instructions": text(2000)}, "messageId", "expectedRevision", "name", "instructions")
	schemas["PersonalAgentCommand"] = obj(domain.Row{
		"schemaVersion": domain.Row{"type": "integer", "const": 1}, "workspaceId": UUIDSchema(), "actorId": UUIDSchema(), "messageId": UUIDSchema(),
		"kind": domain.Row{"type": "string", "enum": []string{"profile", "memory.create", "memory.patch", "memory.delete"}}, "targetId": UUIDSchema(),
		"requestDigest": domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$", "minLength": 64, "maxLength": 64}, "appliedAt": stamp,
	}, "schemaVersion", "workspaceId", "actorId", "messageId", "kind", "requestDigest", "appliedAt")
	content := func(name string) domain.Row { return domain.Row{"application/json": domain.Row{"schema": ref(name)}} }
	operation := func(summary, output, input string, created bool) domain.Row {
		code := "200"
		if created {
			code = "201"
		}
		out := domain.Row{"summary": summary, "responses": domain.Row{code: domain.Row{"description": "Owner-private current resource; mutation replay never returns erased content", "content": content(output)}, "default": domain.Row{"description": "Structured error", "content": content("Error")}}}
		if input != "" {
			out["requestBody"] = domain.Row{"required": true, "content": content(input)}
		}
		return out
	}
	paths["/personal-agent/profile"] = domain.Row{"get": operation("Read current user's private profile; independent of task and memory revisions", "PersonalProfile", "", false), "patch": operation("Update profile with revision CAS and stable message ID; 16 KiB strict JSON", "PersonalProfile", "PatchPersonalProfile", false)}
	paths["/personal-agent/memories"] = domain.Row{"get": operation("List own non-deleted memories; optional projectId includes global plus that project; active=true filters live memories", "PersonalMemories", "", false), "post": operation("Remember explicit user content with a stable ID/message ID and optional project scope; supersedesId deactivates same-scope old memory atomically", "PersonalMemory", "CreatePersonalMemory", true)}
	mem := domain.DecodeRow(paths["/personal-agent/memories"])
	get := domain.DecodeRow(mem["get"])
	get["parameters"] = []domain.Row{{"name": "projectId", "in": "query", "schema": UUIDSchema()}, {"name": "active", "in": "query", "schema": domain.Row{"type": "boolean"}}}
	paths["/personal-agent/memories/{id}"] = domain.Row{"parameters": []domain.Row{{"name": "id", "in": "path", "required": true, "schema": UUIDSchema()}}, "patch": operation("Edit or disable memory with owner-scoped revision CAS; deleted memories cannot be reactivated", "PersonalMemory", "PatchPersonalMemory", false), "delete": operation("Forget a memory, erase its text and old JSON copy; retain only a tombstone and mutation digest", "PersonalMemory", "DeletePersonalMemory", false)}
	schemas["PersonalAgentPreferences"] = obj(domain.Row{
		"revision":              revision,
		"personalMemoryEnabled": domain.Row{"type": "boolean"},
	}, "revision", "personalMemoryEnabled")
	schemas["PutPersonalAgentPreferences"] = obj(domain.Row{
		"expectedRevision": revision,
		"preferences":      obj(domain.Row{"personalMemoryEnabled": domain.Row{"type": "boolean"}}, "personalMemoryEnabled"),
	}, "expectedRevision", "preferences")
	paths["/personal-agent/preferences"] = domain.Row{
		"get": operation("Read durable personal-memory master toggle; default personalMemoryEnabled=true revision=0 when unset", "PersonalAgentPreferences", "", false),
		"put": operation("CAS-update personal-memory master toggle; independent of per-turn useMemories and profile/memory revisions", "PersonalAgentPreferences", "PutPersonalAgentPreferences", false),
	}
	paths["/personal-agent/commands/{messageId}"] = domain.Row{
		"parameters": []domain.Row{{"name": "messageId", "in": "path", "required": true, "schema": UUIDSchema()}},
		"get": domain.Row{"summary": "Read metadata proving an original private profile/memory operation was applied", "description": "Current browser cookie session and current workspace membership only. Original actor/workspace/message identity is preserved. The response contains no old or current profile/memory text; profile omits targetId and memory operations carry their original target. Read the current resource separately. This GET never replays POST or creates an operation; existing authentication session renewal remains unchanged.", "security": []domain.Row{{"sessionCookie": []string{}}},
			"responses": domain.Row{
				"200":     domain.Row{"description": "Applied operation metadata only; current resource may have changed or been forgotten", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": content("PersonalAgentCommand")},
				"400":     domain.Row{"description": "Invalid operation ID", "content": content("Error")},
				"401":     domain.Row{"description": "Current browser session required", "content": content("Error")},
				"403":     domain.Row{"description": "Bearer access or current membership denied", "content": content("Error")},
				"404":     domain.Row{"description": "Original operation not found in this actor/workspace scope", "content": content("Error")},
				"default": domain.Row{"description": "Structured error", "content": content("Error")},
			},
		},
	}
}
