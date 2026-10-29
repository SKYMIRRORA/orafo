package httpapi

import (
	"sort"
	"strings"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/harness"
)

// Dedicated user-confirmed HTTP contracts; these are not model tool schemas or
// the private AgentMediaBinding persistence DTO. Register after CreativeTeam.
func registerAgentMediaOpenAPI(paths, schemas domain.Row) {
	const prefix = "AgentMedia"
	id, digest := UUIDSchema(), rwfHash()
	optionalID := nullable(domain.Row{"anyOf": []domain.Row{id, {"type": "string", "const": ""}}})
	optionalHash := nullable(domain.Row{"anyOf": []domain.Row{digest, {"type": "string", "const": ""}}})
	empty := nullable(domain.Row{"type": "string", "const": ""})
	mediaLimits := obj(domain.Row{"maxImages": rwfInt(0, 1), "maxSpeechCharacters": rwfInt(0, 600), "maxVideoSeconds": rwfInt(0, 30), "maxDurationSeconds": rwfInt(0, 1800)}, "maxImages", "maxSpeechCharacters", "maxVideoSeconds", "maxDurationSeconds")
	mediaLimits["description"] = "Optional independent media permission limits. An unselected operation requires its limit to be zero; a selected operation requires a positive matching limit and duration. No selected media operation permits omitted/null mediaLimits. Effective duration is also bounded by the original definition deadlineMs. These limits do not grant provider capability, approve costs or expand text/audio-observation limits."
	schemas[prefix+"Limits"] = mediaLimits
	// CreativeTeam uses the common reflector, whose integer shape alone would
	// omit these hard ceilings. Override its exact component, preserving the
	// Definition pointer's optional/null wire semantics and all legacy fields.
	_ = rwfResponse(schemas, creativeteam.MediaLimits{})
	schemas["RuntimeWorkflowSource_orafo_internal_creativeteam_MediaLimits"] = mediaLimits
	personas, operations := []string{}, []string{}
	seen := map[string]bool{}
	roleConditions := []domain.Row{}
	for _, operation := range drama.AgentMediaOperations() {
		modality := strings.TrimSuffix(strings.TrimPrefix(operation.OperationID, "drama.media."), ".create")
		operations = append(operations, operation.OperationID)
		for _, role := range operation.AllowedRoles {
			if !seen[role] {
				personas = append(personas, role)
				seen[role] = true
			}
		}
		roleConditions = append(roleConditions, domain.Row{"if": domain.Row{"required": []string{"modality"}, "properties": domain.Row{"modality": domain.Row{"const": modality}}}, "then": domain.Row{"properties": domain.Row{"personaId": rwfEnum(operation.AllowedRoles...)}}})
	}
	sort.Strings(personas)
	policyPersonas := []string{}
	for _, persona := range creativeteam.Catalog().Personas {
		policyPersonas = append(policyPersonas, persona.PersonaID)
	}
	sort.Strings(policyPersonas)
	schemas[prefix+"PrepareRequest"] = obj(domain.Row{
		"schemaVersion": domain.Row{"type": "integer", "const": 1}, "kind": domain.Row{"type": "string", "const": harness.AgentMediaKindV1},
		"commandId": id, "runId": id, "personaId": rwfEnum(personas...), "projectId": id, "branchId": optionalID,
		"targetObjectId": id, "expectedRevision": rwfInt(1, 9007199254740991), "modality": rwfEnum("image", "speech", "video"), "goal": rwfNonblank(32000),
		"size": nullable(rwfText(128)), "imageCapabilityId": nullable(rwfEnum("", "image.generate")), "imageProvider": empty,
		"speech":            nullable(obj(domain.Row{"text": domain.Row{"type": "string", "minLength": 1, "maxLength": 600, "pattern": `\S`, "description": "Exact confirmed speech text; at most 600 Unicode characters and the role smaller saved limit."}, "voice": rwfNonblank(128), "language": rwfText(128), "model": rwfText(256), "sampleRate": nullable(domain.Row{"type": "integer", "const": 0}), "format": empty}, "text", "voice")),
		"video":             nullable(obj(domain.Row{"durationSeconds": rwfInt(1, 30), "resolution": rwfText(128), "ratio": rwfText(128), "model": rwfText(256)}, "durationSeconds", "resolution", "ratio")),
		"referenceInputs":   nullable(domain.Row{"type": "array", "maxItems": 1, "items": obj(domain.Row{"bindingId": id, "expectedRevision": rwfInt(1, 9007199254740991)}, "bindingId", "expectedRevision")}),
		"referenceAssetIds": nullable(domain.Row{"type": "array", "maxItems": 0, "items": id}), "expectedBriefDigest": optionalHash, "expectedReferenceModel": nullable(rwfText(256)),
	}, "schemaVersion", "kind", "commandId", "runId", "personaId", "projectId", "targetObjectId", "expectedRevision", "modality", "goal")
	prepare := schemas[prefix+"PrepareRequest"].(domain.Row)
	prepare["description"] = "Only explicit user intent; no private binding, provider credentials, definition snapshot, model configuration ID, arbitrary URL or caller budget is accepted. The current enabled role definition supplies independent media limits. Source is the actual target at expectedRevision, preserving registered JSON numeric text. The server compiles one matching media output/one step, pins any confirmed reference, validates current route and returns an exact quote without provider dispatch. Speech is the exact user-confirmed text with a selected current voice; no voice cloning, music, sound effects or ASR is granted. Same commandId/runId recovers the original intent; a changed intent conflicts. Parameters/voices/models must also satisfy the current policy response."
	prepare["allOf"] = append(roleConditions,
		domain.Row{"if": domain.Row{"properties": domain.Row{"modality": domain.Row{"const": "speech"}}, "required": []string{"modality"}}, "then": domain.Row{"required": []string{"speech"}, "properties": domain.Row{"speech": domain.Row{"type": "object"}, "video": domain.Row{"type": "null"}}}},
		domain.Row{"if": domain.Row{"properties": domain.Row{"modality": domain.Row{"const": "video"}}, "required": []string{"modality"}}, "then": domain.Row{"required": []string{"video"}, "properties": domain.Row{"video": domain.Row{"type": "object"}, "speech": domain.Row{"type": "null"}}}},
		domain.Row{"if": domain.Row{"properties": domain.Row{"modality": domain.Row{"const": "image"}}, "required": []string{"modality"}}, "then": domain.Row{"properties": domain.Row{"speech": domain.Row{"type": "null"}, "video": domain.Row{"type": "null"}}}},
	)
	schemas[prefix+"AdmitRequest"] = obj(domain.Row{"prepareCommandId": id, "inputDigest": digest, "quoteDigest": digest}, "prepareCommandId", "inputDigest", "quoteDigest")
	schemas[prefix+"AdmitRequest"].(domain.Row)["description"] = "Explicit confirmation of the original stored preparation and exact quote. The server supplies the immutable private binding and rechecks developer/project authority, enabled definition, target and references, actual route/configuration and price. Replaying an admitted original identity returns its original Run; unknown never creates a replacement."
	schemas[prefix+"Policy"] = rwfResponse(schemas, harness.AgentMediaPolicyV1{})
	schemas[prefix+"File"] = rwfResponse(schemas, harness.AgentMediaFileV1{})
	schemas[prefix+"FrozenRequest"] = rwfResponse(schemas, harness.CreateRunRequest{})
	definitionRef := rwfResponse(schemas, creativeteam.Ref{})
	schemas[prefix+"Metadata"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "kind": domain.Row{"type": "string", "const": harness.AgentMediaKindV1}, "personaId": rwfEnum(personas...), "operationId": rwfEnum(operations...), "definitionRef": definitionRef, "prepareCommandId": id, "inputDigest": digest, "sourceDigest": digest, "quoteDigest": digest}, "schemaVersion", "kind", "personaId", "operationId", "definitionRef", "prepareCommandId", "inputDigest", "sourceDigest", "quoteDigest")
	schemas[prefix+"Metadata"].(domain.Row)["description"] = "Read-only media provenance. Excludes the private definition, source body, reference transport and model configuration binding. This metadata grants neither confirmation nor adoption."
	for _, value := range schemas {
		if schema, ok := value.(domain.Row); ok {
			if properties, ok := schema["properties"].(domain.Row); ok && properties["agentMedia"] != nil {
				properties["agentMedia"] = nullable(ref(prefix + "Metadata"))
			}
		}
	}
	schemas[prefix+"Prepared"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "kind": domain.Row{"type": "string", "const": harness.AgentMediaKindV1}, "commandId": id, "runId": id, "personaId": rwfEnum(personas...), "inputDigest": digest, "quoteDigest": digest, "sourceDigest": digest, "definitionRef": definitionRef, "model": StringSchema(), "configurationId": digest, "quote": obj(domain.Row{"version": StringSchema(), "sku": StringSchema(), "model": StringSchema(), "credits": rwfInt(1, 9007199254740991)}, "version", "sku", "model", "credits"), "request": ref(prefix + "FrozenRequest"), "recordedAt": domain.Row{"type": "string", "format": "date-time"}}, "schemaVersion", "kind", "commandId", "runId", "personaId", "inputDigest", "quoteDigest", "sourceDigest", "definitionRef", "model", "configurationId", "quote", "request", "recordedAt")
	schemas[prefix+"Admitted"] = obj(domain.Row{"run": ref("RuntimeRunRead")}, "run")
	schemas[prefix+"RunResponse"] = obj(domain.Row{"run": ref("RuntimeRunRead"), "files": arr(ref(prefix + "File")), "retrievalAvailable": boolSchema()}, "run", "files", "retrievalAvailable")
	schemas[prefix+"Error"] = domain.Row{"oneOf": []domain.Row{obj(domain.Row{"error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}, "error"), ref("Error")}}
	parameter := func(name, location string, required bool) domain.Row {
		shape := id
		if name == "branchId" {
			shape = domain.Row{"anyOf": []domain.Row{id, {"type": "string", "const": ""}}}
		}
		if name == "personaId" {
			shape = rwfEnum(policyPersonas...)
		}
		return domain.Row{"name": name, "in": location, "required": required, "schema": shape}
	}
	scope := []domain.Row{parameter("projectId", "query", true), parameter("branchId", "query", false)}
	operation := func(method, suffix, summary, input, output string, success []string, parameters []domain.Row) {
		responses := domain.Row{}
		for _, status := range success {
			responses[status] = domain.Row{"description": "Original scoped media preparation or Run. Candidate output is never automatically adopted.", "content": domain.Row{"application/json": domain.Row{"schema": ref(prefix + output)}}}
		}
		for _, status := range []string{"400", "401", "403", "404", "409", "413"} {
			responses[status] = domain.Row{"description": "Malformed or unsupported request, current access denied, missing original scope, input/quote/configuration conflict or bounded request exceeded. Preserve the original identity and draft.", "content": domain.Row{"application/json": domain.Row{"schema": ref(prefix + "Error")}}}
		}
		responses["503"] = domain.Row{"description": "Storage or commit receipt is uncertain. Preserve the original preparation and Run IDs; only GET their original records. Do not submit a replacement or infer that creation was rejected.", "content": domain.Row{"application/json": domain.Row{"schema": ref(prefix + "Error")}}}
		o := domain.Row{"summary": summary, "description": "Current server-allowlisted developer browser session and project production authority are both required. Owner, subscription and bearer scope do not grant developer identity. Cookie mutations require CSRF. Prepare does not dispatch; admit explicitly confirms the exact original quote and may create only its original Run. Current developer, enabled configuration and source/reference fences are rechecked before new provider sending, including after Meter waits. Unknown/accepted-pending recovers original IDs and tickets; no replacement dispatch, automatic adoption, cancellation or refund is implied.", "security": []domain.Row{{"sessionCookie": []string{}}}, "responses": responses}
		if len(parameters) > 0 {
			o["parameters"] = parameters
		}
		if input != "" {
			o["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(prefix + input)}}}
			o["x-orafo-request-body-max-bytes"] = 256 << 10
		}
		paths["/runtime/developer-agent-media/v1"+suffix] = domain.Row{method: o}
	}
	operation("get", "/policy", "Read current role media permission, limits and actual configured channels", "", "Policy", []string{"200"}, append(append([]domain.Row{}, scope...), parameter("personaId", "query", true)))
	operation("post", "/prepare", "Prepare one actual role media candidate and exact quote without dispatch", "PrepareRequest", "Prepared", []string{"200", "201"}, nil)
	operation("get", "/prepares/{commandID}", "Recover the original author-owned media preparation", "", "Prepared", []string{"200"}, append(append([]domain.Row{}, scope...), parameter("commandID", "path", true)))
	operation("post", "/admit", "Explicitly confirm the exact prepared media request and quote", "AdmitRequest", "Admitted", []string{"200", "202"}, scope)
	operation("get", "/runs/{runID}", "Read the original private media Run and actual retained file candidates", "", "RunResponse", []string{"200"}, append(append([]domain.Row{}, scope...), parameter("runID", "path", true)))
}
