package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"strings"
)

func registerDramaMemoryOpenAPI(paths, schemas domain.Row) {
	// Historical candidate reads remain typed after forgetting. Their metadata
	// branch intentionally cannot satisfy the live candidate/adoption contract.
	if candidate, ok := schemas["DramaProductionMaterializedCandidate"].(domain.Row); ok {
		candidate["properties"].(domain.Row)["memoryInvalidated"] = boolSchema()
	}
	if adoption, ok := schemas["DramaProductionAdoptionResult"].(domain.Row); ok {
		adoption["properties"].(domain.Row)["memoryPayloadDeleted"] = boolSchema()
	}
	meta := obj(domain.Row{"artifactId": UUIDSchema(), "taskId": UUIDSchema(), "generation": rwfInt(1, 9007199254740991), "runId": UUIDSchema(), "sourceEntityId": UUIDSchema(), "memoryInvalidated": boolSchema(), "memoryPayloadDeleted": domain.Row{"type": "boolean", "const": true}}, "artifactId", "taskId", "generation", "runId", "sourceEntityId", "memoryInvalidated", "memoryPayloadDeleted")
	schemas["DramaMemoryForgottenCandidateResponse"] = obj(domain.Row{"candidate": meta, "reviews": domain.Row{"type": "array", "maxItems": 0}, "findingIds": domain.Row{"type": "array", "maxItems": 0}, "adoption": nullable(ref("DramaProductionCandidateAdoption")), "memoryPayloadDeleted": domain.Row{"type": "boolean", "const": true}}, "candidate", "reviews", "findingIds", "adoption", "memoryPayloadDeleted")
	schemas["DramaProductionAvailableCandidateResponse"] = schemas["DramaProductionCandidateResponse"]
	schemas["DramaProductionCandidateResponse"] = domain.Row{"oneOf": []domain.Row{ref("DramaProductionAvailableCandidateResponse"), ref("DramaMemoryForgottenCandidateResponse")}}
	for _, s := range []struct {
		name  string
		value any
	}{
		{"Preview", harness.DramaMemoryPreview{}}, {"Page", harness.DramaMemoryPage{}},
		{"CommandReceipt", harness.DramaMemoryCommandReceipt{}}, {"Usage", harness.DramaMemoryUsage{}},
	} {
		schemas["DramaMemory"+s.name] = rwfResponse(schemas, s.value)
	}
	id, hash := UUIDSchema(), rwfHash()
	scope := domain.Row{"projectId": id, "branchId": id, "targetObjectId": id}
	entry := obj(domain.Row{"kind": rwfEnum("preference", "lesson"), "predicate": rwfNonblank(200), "value": rwfNonblank(4000), "source": rwfNonblank(500), "status": rwfEnum("candidate", "confirmed"), "validUntil": nullable(domain.Row{"type": "string", "format": "date-time"})}, "kind", "predicate", "value", "source", "status")
	schemas["DramaMemoryCommandRequest"] = obj(domain.Row{"projectId": id, "branchId": id, "targetObjectId": id, "commandId": id, "memoryId": id, "expectedRevision": rwfInt(0, 9007199254740991), "action": rwfEnum("create", "confirm", "disable", "contested", "forget"), "entry": entry}, "projectId", "branchId", "targetObjectId", "commandId", "memoryId", "expectedRevision", "action")
	schemas["DramaMemoryCommandRequest"].(domain.Row)["description"] = "Create requires expectedRevision=0 and one entry. Other actions require the original memoryId/current positive CAS revision and forbid entry. Receipt stores metadata and request hash only; the original runtime memory is the sole body store. Every project memory mutation conservatively invalidates existing selected drama preparations and bindings. Forget purges direct and inherited derivative bodies, retaining accounting, original identities and explicitly adopted canonical documents."
	schemas["DramaMemoryPreviewRequest"] = obj(domain.Row{"id": id, "projectId": id, "branchId": id, "targetObjectId": id, "taskType": dramaContextTaskSchema(), "goal": rwfNonblank(8000)}, "id", "projectId", "branchId", "targetObjectId", "taskType", "goal")
	query := func(name string, required bool, schema domain.Row) domain.Row {
		return domain.Row{"name": name, "in": "query", "required": required, "schema": schema}
	}
	params := func() []domain.Row {
		out := []domain.Row{}
		for _, name := range []string{"projectId", "branchId", "targetObjectId"} {
			out = append(out, query(name, true, scope[name].(domain.Row)))
		}
		return out
	}
	op := func(path, method, summary, input, output string, parameters []domain.Row) {
		responses := domain.Row{"200": domain.Row{"description": "Original scoped result; no Run, model dispatch, fee approval or adoption.", "content": domain.Row{"application/json": domain.Row{"schema": ref("DramaMemory" + output)}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "424"} {
			responses[status] = domain.Row{"description": "Invalid original identity, scope, current permission, caps, stale/forgotten retrieval or unsupported memory. Recover the original command/retrieval; never replace an unknown operation.", "content": domain.Row{"application/json": domain.Row{"schema": ref("DramaProductionError")}}}
		}
		o := domain.Row{"summary": summary, "description": "Author-private project memory under current project/branch/target authority. The six original and 36 explicitly registered professional text tasks can select complete groups under their fixed enabled policy; professional preview, original recovery and usage additionally require current server-side developer authorization. Media inputs remain separate. Project notes are shared project data, not personal-agent memory. Preview uses the original complete immutable retrieval group, never per-item filtering; mandatory or source-pinned entries block this soft-memory adapter. A selection is not actual model usage. Only direct confirmed preference/lesson bodies enter purgeable renders; inherited references mark producer provenance. Usage exposes original attempt metadata only.", "responses": responses, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}}
		if len(parameters) > 0 {
			o["parameters"] = parameters
		}
		if input != "" {
			o["x-orafo-request-body-max-bytes"] = 256 << 10
			const a = "11111111-1111-4111-8111-111111111111"
			const b = "22222222-2222-4222-8222-222222222222"
			const c = "33333333-3333-4333-8333-333333333333"
			example := domain.Row{"id": a, "projectId": a, "branchId": b, "targetObjectId": c, "taskType": "episode.draft", "goal": "tone"}
			if input == "CommandRequest" {
				example = domain.Row{"commandId": a, "projectId": a, "branchId": b, "targetObjectId": c, "memoryId": b, "expectedRevision": 0, "action": "create", "entry": domain.Row{"kind": "preference", "predicate": "tone", "value": "quiet dialogue", "source": "author note", "status": "candidate"}}
			}
			o["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("DramaMemory" + input), "example": example}}}
		}
		for _, name := range []string{"commandID", "retrievalID", "planID", "taskID", "generation"} {
			if strings.Contains(path, "{"+name+"}") {
				schema := id
				if name == "generation" {
					schema = rwfInt(1, 9007199254740991)
				}
				parameters = append(parameters, domain.Row{"name": name, "in": "path", "required": true, "schema": schema})
				o["parameters"] = parameters
			}
		}
		full := "/runtime/drama-agents/v1" + path
		item, ok := paths[full].(domain.Row)
		if !ok {
			item = domain.Row{}
			paths[full] = item
		}
		item[method] = o
	}
	list := append(params(), query("after", false, id), query("limit", false, rwfInt(1, 50)))
	op("/memories", "get", "Read a scoped keyset page of project production notes", "", "Page", list)
	op("/memory-commands", "post", "Explicitly create, confirm, disable, contest or forget a project note", "CommandRequest", "CommandReceipt", nil)
	op("/memory-commands/{commandID}", "get", "Recover only the original memory command metadata", "", "CommandReceipt", params())
	op("/memory-preview", "post", "Persist and preview the complete original retrieval group", "PreviewRequest", "Preview", nil)
	preview := append(params(), query("taskType", true, StringSchema()), query("queryDigest", true, hash))
	op("/memory-previews/{retrievalID}", "get", "Recover the original retrieval with exact scope and query digest", "", "Preview", preview)
	op("/plans/{planID}/tasks/{taskID}/generations/{generation}/memory-usage", "get", "Read original attempt memory usage and invalidation metadata", "", "Usage", []domain.Row{query("projectId", true, id), query("branchId", true, id)})
}
