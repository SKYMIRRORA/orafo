package httpapi

import "orafo/internal/domain"

func registerDramaKnowledgeOpenAPI(paths, schemas domain.Row) {
	id, hash := UUIDSchema(), rwfHash()
	task := dramaContextTaskSchema()
	array := func(item domain.Row, max int) domain.Row {
		return domain.Row{"type": "array", "items": item, "maxItems": max}
	}
	schemas["KnowledgeReference"] = obj(domain.Row{"knowledgeId": id, "revision": rwfInt(1, 9007199254740991), "documentDigest": hash, "permissionRevision": rwfInt(1, 9007199254740991), "permissionDigest": hash}, "knowledgeId", "revision", "documentDigest", "permissionRevision", "permissionDigest")
	schemas["KnowledgeReference"].(domain.Row)["description"] = "Exact original curated card and explicit model-input permission revisions/digests. Source URL metadata is not proof of remote page contents, rights or live webpage version."
	schemas["KnowledgeSource"] = obj(domain.Row{"reference": ref("KnowledgeReference"), "document": domain.Row{"allOf": []domain.Row{ref("KnowledgeMeme"), {"properties": domain.Row{"status": domain.Row{"const": "verified"}, "modelInputPermission": domain.Row{"properties": domain.Row{"status": domain.Row{"const": "allowed"}}}}, "required": []string{"modelInputPermission"}}}}}, "reference", "document")
	schemas["DramaKnowledgePreviewPin"] = obj(domain.Row{"id": id, "digest": hash}, "id", "digest")
	entries := array(ref("KnowledgeReference"), 3)
	entries["minItems"] = 1
	schemas["DramaKnowledgeSelection"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "pin": ref("DramaKnowledgePreviewPin"), "entries": entries, "inherited": boolSchema()}, "schemaVersion", "pin", "entries", "inherited")
	schemas["DramaKnowledgeSelection"].(domain.Row)["description"] = "Complete original preview group, never silent item filtering. Direct selections use current role knowledgePolicy and current exact source permission. Inherited selections identify producer provenance without reinjecting source bodies as a new direct input. Selection/preparation does not prove actual model usage."
	schemas["DramaKnowledgeCaps"] = obj(domain.Row{"maxEntries": rwfInt(1, 3), "maxCharacters": rwfInt(1, 12000)}, "maxEntries", "maxCharacters")
	schemas["DramaKnowledgeSourcePage"] = obj(domain.Row{"projectId": id, "branchId": id, "targetObjectId": id, "taskType": task, "sources": array(ref("KnowledgeSource"), 500), "truncated": boolSchema(), "hasMore": boolSchema(), "nextCursor": id, "caps": ref("DramaKnowledgeCaps")}, "projectId", "branchId", "targetObjectId", "taskType", "sources", "truncated", "hasMore", "caps")
	schemas["DramaKnowledgeSourcePage"].(domain.Row)["description"] = "Current eligible workspace curated sources under the current project/branch/target and enabled definition, limited to episode.draft/revise, script.audit/recheck and shot.plan/revise. professional.* tasks do not gain this selection API from an enabled policy. At most 500 results with explicit truncated/hasMore; continue with after=nextCursor when hasMore is true. Not all historical knowledge. No automatic selection, URL fetch or Run."
	schemas["DramaKnowledgePreviewRequest"] = obj(domain.Row{"id": id, "projectId": id, "branchId": id, "targetObjectId": id, "taskType": task, "goal": rwfNonblank(8000), "entries": entries}, "id", "projectId", "branchId", "targetObjectId", "taskType", "goal", "entries")
	schemas["DramaKnowledgePreview"] = obj(domain.Row{"projectId": id, "branchId": id, "targetObjectId": id, "taskType": task, "queryDigest": hash, "usable": boolSchema(), "selection": ref("DramaKnowledgeSelection"), "sources": array(ref("KnowledgeSource"), 3), "caps": ref("DramaKnowledgeCaps"), "blockingCodes": array(StringSchema(), 100), "createdAt": domain.Row{"type": "string", "format": "date-time"}}, "projectId", "branchId", "targetObjectId", "taskType", "queryDigest", "usable", "selection", "sources", "caps", "blockingCodes", "createdAt")
	schemas["DramaKnowledgePreview"].(domain.Row)["allOf"] = []domain.Row{{"if": domain.Row{"properties": domain.Row{"usable": domain.Row{"const": false}}, "required": []string{"usable"}}, "then": domain.Row{"properties": domain.Row{"sources": domain.Row{"maxItems": 0}}}, "else": domain.Row{"properties": domain.Row{"sources": domain.Row{"minItems": 1}}}}}
	schemas["DramaKnowledgePreview"].(domain.Row)["description"] = "Persisted preview stores only original scope, request hash and typed refs; source body remains solely on KnowledgeMeme. Original-ID GET rereads current exact eligibility. After source/permission mutation, usable=false and sources=[]; selection identities remain and are never upgraded to new content."
	schemas["DramaKnowledgeAttemptUsage"] = obj(domain.Row{"operationId": rwfNonblank(500), "step": rwfInt(1, 9007199254740991), "attemptStatus": StringSchema(), "usageCertainty": StringSchema(), "selections": array(ref("DramaKnowledgeSelection"), 20), "knowledgeIds": array(id, 60)}, "operationId", "step", "attemptStatus", "usageCertainty", "selections", "knowledgeIds")
	schemas["DramaKnowledgePreviewMetadata"] = obj(domain.Row{"pin": ref("DramaKnowledgePreviewPin"), "taskType": task, "queryDigest": hash, "targetObjectId": id, "usable": boolSchema()}, "pin", "taskType", "queryDigest", "targetObjectId", "usable")
	schemas["DramaKnowledgeUsage"] = obj(domain.Row{"planId": id, "taskId": id, "generation": rwfInt(1, 9007199254740991), "runId": id, "knowledgeSelections": array(ref("DramaKnowledgeSelection"), 20), "knowledgeInvalidated": boolSchema(), "knowledgePayloadDeleted": boolSchema(), "usages": arr(ref("DramaKnowledgeAttemptUsage")), "previews": array(ref("DramaKnowledgePreviewMetadata"), 20)}, "planId", "taskId", "generation", "runId", "knowledgeSelections", "knowledgeInvalidated", "knowledgePayloadDeleted", "usages", "previews")
	schemas["DramaKnowledgeUsage"].(domain.Row)["description"] = "Original plan/task/generation binding and original attempt metadata only. Empty usages means no reported attempts; planned selection is not actual use. Preserves absence/empty usageCertainty rather than inventing reported usage or cost. No source, prompt, model messages or result body. Historical generation comes from its original generation/run, not current task."
	param := func(name string, required bool, schema domain.Row) domain.Row {
		return domain.Row{"name": name, "in": "query", "required": required, "schema": schema}
	}
	scope := func() []domain.Row {
		return []domain.Row{param("projectId", true, id), param("branchId", true, id), param("targetObjectId", true, id), param("taskType", true, task)}
	}
	op := func(path, method, summary, input, output string, parameters []domain.Row) {
		responses := domain.Row{"200": domain.Row{"description": "Original scoped result; Cache-Control: no-store. No model call, fee approval or adoption.", "content": domain.Row{"application/json": domain.Row{"schema": ref(output)}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "424", "503"} {
			responses[status] = domain.Row{"description": "Malformed or stale exact scope/refs, changed membership/source/permission/policy, capability unavailable or unavailable original record. DRAMA_KNOWLEDGE_TASK_UNSUPPORTED rejects tasks outside the six original and explicitly registered professional text tasks; a name prefix does not register a task. Professional sources, previews, recovery and usage require current server-side developer authorization. An absent pin preserves original execution. Inherited producer provenance is still validated without granting a new direct selection. Preserve the original ID; never resubmit an unknown operation.", "content": domain.Row{"application/json": domain.Row{"schema": ref("DramaProductionError")}}}
		}
		o := domain.Row{"summary": summary, "description": "Original author only under current workspace/project/branch authority and current enabled role knowledgePolicy. The 36 registered professional text tasks additionally require fresh server-side developer authorization; workspace owner status does not grant it. Only explicit verified, unexpired curated cards with current model_input permission are eligible; no global knowledge toggle, bulk novel import, webpage fetch or automatic grant. The selected complete group is fixed through prepare/admit/send and actual original attempt metadata. Media operations remain on their independent input/approval contract. All responses are no-store.", "responses": responses, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}}
		if input != "" {
			o["x-orafo-request-body-max-bytes"] = 256 << 10
			o["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(input)}}}
		}
		if len(parameters) > 0 {
			o["parameters"] = parameters
		}
		paths["/runtime/drama-agents/v1"+path] = domain.Row{method: o}
	}
	op("/knowledge-sources", "get", "Read currently eligible curated knowledge sources without selecting them", "", "DramaKnowledgeSourcePage", append(scope(), param("query", false, domain.Row{"type": "string", "maxLength": 200}), param("after", false, id)))
	op("/knowledge-preview", "post", "Persist one exact complete knowledge preview using an original stable ID", "DramaKnowledgePreviewRequest", "DramaKnowledgePreview", nil)
	previewParams := append(scope(), param("queryDigest", true, hash))
	previewParams = append(previewParams, domain.Row{"name": "previewID", "in": "path", "required": true, "schema": id})
	op("/knowledge-previews/{previewID}", "get", "Recover the original knowledge preview without replacing its refs", "", "DramaKnowledgePreview", previewParams)
	usageParams := []domain.Row{param("projectId", true, id), param("branchId", true, id)}
	for _, name := range []string{"planID", "taskID", "generation"} {
		schema := id
		if name == "generation" {
			schema = rwfInt(1, 9007199254740991)
		}
		usageParams = append(usageParams, domain.Row{"name": name, "in": "path", "required": true, "schema": schema})
	}
	op("/plans/{planID}/tasks/{taskID}/generations/{generation}/knowledge-usage", "get", "Read original attempt knowledge usage and body-free invalidated history", "", "DramaKnowledgeUsage", usageParams)
}
