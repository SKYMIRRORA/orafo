package httpapi

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// runtimeCoreTypes describes encoding/json wire values, including embedded
// fields, nil collections and recursive prompt value schemas. Write structs
// deliberately do not infer required inputs from the absence of omitempty:
// Go's decoder accepts omitted fields, and several authoring routes validate
// incomplete drafts or apply defaults. Endpoint-specific rules follow below.
type runtimeCoreTypes struct{ schemas domain.Row }

func (b runtimeCoreTypes) schema(t reflect.Type, write bool) domain.Row {
	if t == reflect.TypeOf(json.RawMessage{}) || t.Kind() == reflect.Interface {
		return ref("RuntimeCoreJSONValue")
	}
	if t == reflect.TypeOf(time.Time{}) {
		return domain.Row{"type": "string", "format": "date-time"}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return nullable(b.schema(t.Elem(), write))
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return nullable(domain.Row{"type": "string", "contentEncoding": "base64"})
		}
		return nullable(arr(b.schema(t.Elem(), write)))
	case reflect.Map:
		return nullable(domain.Row{"type": "object", "additionalProperties": b.schema(t.Elem(), write)})
	case reflect.Struct:
		pkg := t.PkgPath()[strings.LastIndex(t.PkgPath(), "/")+1:]
		if pkg != "" {
			pkg = strings.ToUpper(pkg[:1]) + pkg[1:]
		}
		name := "RuntimeCoreRead" + pkg + t.Name()
		if write {
			name = "RuntimeCoreWrite" + pkg + t.Name()
		}
		if t.Name() == "" {
			return b.object(t, write)
		}
		if b.schemas[name] == nil {
			b.schemas[name] = domain.Row{} // Break recursive type traversal; replaced before returning.
			b.schemas[name] = b.object(t, write)
		}
		return ref(name)
	case reflect.String:
		return StringSchema()
	case reflect.Bool:
		return boolSchema()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint32, reflect.Uint64:
		return intSchema()
	case reflect.Float32, reflect.Float64:
		return numberSchema()
	default:
		panic("unsupported runtime core wire type: " + t.String())
	}
}

func (b runtimeCoreTypes) object(t reflect.Type, write bool) domain.Row {
	properties, required := domain.Row{}, []string{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" { // encoding/json ignores unexported fields.
			continue
		}
		tags := strings.Split(f.Tag.Get("json"), ",")
		if tags[0] == "-" {
			continue
		}
		if f.Anonymous && tags[0] == "" && f.Type.Kind() == reflect.Struct {
			embedded := b.object(f.Type, write)
			for k, v := range embedded["properties"].(domain.Row) {
				properties[k] = v
			}
			required = append(required, embedded["required"].([]string)...)
			continue
		}
		name := tags[0]
		if name == "" {
			name = f.Name
		}
		// publicRuntimeValue removes these exact private transport fields.
		if !write && (name == "referenceConfigurationId" || t == reflect.TypeOf(gateway.ProviderJob{}) && (name == "configurationId" || name == "downloadUrl") || t == reflect.TypeOf(harness.FrozenSpeechSegment{}) && name == "configurationId") {
			continue
		}
		properties[name] = b.schema(f.Type, write)
		if !write && !strings.Contains(f.Tag.Get("json"), ",omitempty") {
			required = append(required, name)
		}
	}
	return obj(properties, required...)
}

func registerRuntimeCoreOpenAPI(paths, schemas domain.Row) {
	schemas["RuntimeCoreJSONValue"] = domain.Row{"description": "Arbitrary JSON data in a declared map, binding value, or tool JSON Schema; never an untyped request envelope.", "anyOf": []domain.Row{{"type": "null"}, {"type": "boolean"}, {"type": "string"}, {"type": "number"}, {"type": "array", "items": ref("RuntimeCoreJSONValue")}, {"type": "object", "additionalProperties": ref("RuntimeCoreJSONValue")}}}
	b := runtimeCoreTypes{schemas}
	read := func(v any) domain.Row { return b.schema(reflect.TypeOf(v), false) }
	write := func(v any) domain.Row { return b.schema(reflect.TypeOf(v), true) }
	optionalID := func() domain.Row {
		return domain.Row{"anyOf": []domain.Row{UUIDSchema(), {"type": "string", "const": ""}}}
	}
	positive := func() domain.Row { return domain.Row{"type": "integer", "format": "int64", "minimum": 1} }
	nonblank := func() domain.Row { return domain.Row{"type": "string", "pattern": "\\S"} }
	enum := func(values ...string) domain.Row { return domain.Row{"type": "string", "enum": values} }
	jsonContent := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	schemas["RuntimeCoreHarnessError"] = obj(domain.Row{"error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}, "error")
	// The mounted runtime has two real error writers: harness.writeError emits
	// the nested envelope, while outer authenticate/CSRF/permission middleware
	// calls httpapi.fail and emits the flat platform Error with requestId.
	schemas["RuntimeCoreError"] = domain.Row{"oneOf": []domain.Row{ref("RuntimeCoreHarnessError"), ref("Error")}}
	operation := func(summary, status string, response domain.Row, requestName string, example any) domain.Row {
		responses := domain.Row{status: domain.Row{"description": "Authorized result in the current workspace and project scope.", "content": jsonContent(response)}}
		for code, description := range map[string]string{"400": "Malformed JSON, unsupported control, invalid source or unavailable configuration. Runtime handlers preserve their typed error code.", "401": "Verified session or API token required.", "403": "Current authority revoked or insufficient.", "404": "Original visible resource or receipt not found.", "409": "Revision, original identity, source or capability conflict. Preserve the original identity; do not blindly resend."} {
			responses[code] = domain.Row{"description": description, "content": jsonContent(ref("RuntimeCoreError"))}
		}
		op := domain.Row{"summary": summary, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}, "responses": responses, "x-orafo-authorization": "Current verified identity; project routes also check current workspace/project membership. API token read/write scope and cookie-write CSRF are enforced by the API middleware."}
		if requestName != "" {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(requestName), "example": example}}}
			op["x-orafo-request-body-max-bytes"] = 256 << 10
		}
		return op
	}
	parameter := func(name, location string, required bool, schema domain.Row, description string) domain.Row {
		return domain.Row{"name": name, "in": location, "required": required, "schema": schema, "description": description}
	}
	projectQuery := func() []domain.Row {
		return []domain.Row{parameter("projectId", "query", true, UUIDSchema(), "Current authorized project.")}
	}
	branchQuery := func(required bool) domain.Row {
		description := "Omitted or empty resolves the current default branch."
		if required {
			description = "Exact original branch; this receipt handler does not infer the default branch."
		}
		schema := optionalID()
		if required {
			schema = UUIDSchema()
		}
		return parameter("branchId", "query", required, schema, description)
	}
	set := func(path, verb string, op domain.Row, parameters ...domain.Row) {
		if len(parameters) > 0 {
			op["parameters"] = parameters
		}
		item, ok := paths[path].(domain.Row)
		if !ok {
			item = domain.Row{}
			paths[path] = item
		}
		item[verb] = op
	}
	const projectID = "11111111-1111-4111-8111-111111111111"
	const requestID = "22222222-2222-4222-8222-222222222222"
	const targetID = "33333333-3333-4333-8333-333333333333"

	set("/runtime/tools", "get", operation("Read registered tool definitions; discovery neither executes tools nor grants permission", "200", obj(domain.Row{"tools": arr(read(harness.ToolDefinition{}))}, "tools"), "", nil))
	set("/runtime/member-tools", "get", operation("Read the registered member conversation tool registry; discovery neither executes tools nor grants permission", "200", obj(domain.Row{"tools": arr(read(harness.ToolDefinition{}))}, "tools"), "", nil))
	canvasRequest := b.object(reflect.TypeOf(harness.CreateCanvasAgentRunRequest{}), true)
	canvasFields := canvasRequest["properties"].(domain.Row)
	for _, field := range []string{"id", "projectId", "targetObjectId"} {
		canvasFields[field] = UUIDSchema()
	}
	canvasFields["branchId"] = optionalID()
	canvasFields["instruction"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 4000}
	canvasFields["mode"] = enum("general", "screenwriter", "director")
	canvasFields["task"] = enum("original", "adaptation")
	canvasFields["threadId"] = UUIDSchema()
	canvasFields["baseHead"] = domain.Row{"type": "string", "pattern": "^(0|[1-9][0-9]*)$", "description": "Latest original node conversation head, used only for a new explicit thread-bound Run. A legitimate same-ID replay returns the accepted original before checking an old head."}
	canvasRequest["required"] = []string{"id", "projectId", "targetObjectId", "instruction", "mode"}
	canvasRequest["allOf"] = []domain.Row{
		{"if": domain.Row{"required": []string{"task"}}, "then": domain.Row{"properties": domain.Row{"mode": domain.Row{"const": "screenwriter"}}}},
		{"if": domain.Row{"required": []string{"threadId"}}, "then": domain.Row{"required": []string{"baseHead"}}},
		{"if": domain.Row{"required": []string{"baseHead"}}, "then": domain.Row{"required": []string{"threadId"}}},
	}
	canvasRequest["description"] = "Strict complete JSON; no unknown or duplicate fields. Server owns the six-step budget and V2 read/pixel-input/review-proposal tools. Old V1 originals retain their toolset. Save project edits before admission. No automatic media production or candidate adoption."
	schemas["RuntimeCoreCanvasAgentRunRequest"] = canvasRequest
	canvasCreate := operation("Create an original bounded canvas conversation; read saved current-branch facts through typed tools, return only reviewed-target text suggestions", "202", ref("RuntimeRun"), "RuntimeCoreCanvasAgentRunRequest", domain.Row{"id": requestID, "projectId": projectID, "targetObjectId": targetID, "instruction": "Read the current node and its relations, then discuss continuity.", "mode": "general"})
	canvasCreate["x-orafo-request-body-max-bytes"] = 20000
	set("/runtime/canvas-agent/runs", "post", canvasCreate)
	confirmRequest := b.object(reflect.TypeOf(harness.CanvasGenerationConfirmationV1{}), true)
	confirmFields := confirmRequest["properties"].(domain.Row)
	for _, field := range []string{"id", "projectId", "proposalId"} {
		confirmFields[field] = UUIDSchema()
	}
	confirmFields["quoteToken"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	confirmRequest["required"] = []string{"id", "projectId", "proposalId", "quoteToken"}
	confirmRequest["description"] = "Explicit author confirmation of one persisted image proposal. Exact stable child identity and quote hash only; no client prompt, model, budget, reference or source override. Server rechecks original author, immutable proposal, target/brief revisions, configuration and current price. Repeats return the same child."
	schemas["RuntimeCoreCanvasGenerationConfirmationV1"] = confirmRequest
	confirmCreate := operation("Confirm one original canvas image proposal through existing image admission; never adopt", "202", ref("RuntimeRun"), "RuntimeCoreCanvasGenerationConfirmationV1", domain.Row{"id": requestID, "projectId": projectID, "proposalId": targetID, "quoteToken": strings.Repeat("a", 64)})
	confirmCreate["x-orafo-request-body-max-bytes"] = 2048
	set("/runtime/canvas-agent/runs/{runID}/confirm", "post", confirmCreate, parameter("runID", "path", true, UUIDSchema(), "Original actor-owned V2 canvas conversation containing the exact persisted proposal."))
	skillRead, skillWrite := read(harness.Skill{}), write(harness.Skill{})
	set("/runtime/skills", "get", operation("Read built-in skills, or built-ins plus at most 100 project versions when projectId is supplied; this is not the install/enabled list", "200", obj(domain.Row{"skills": arr(skillRead)}, "skills"), "", nil), parameter("projectId", "query", false, optionalID(), "Omitted/empty: authenticated built-ins only. Set: current project access required; project versions are newest first."))
	schemas["RuntimeCoreSkillValidateRequest"] = obj(domain.Row{"projectId": UUIDSchema(), "skill": skillWrite}, "projectId", "skill")
	set("/runtime/skills/validate", "post", operation("Deterministically validate an incomplete method draft; HTTP 200 with valid:false is a normal validation result, with no provider calls", "200", read(harness.MethodValidation{}), "RuntimeCoreSkillValidateRequest", domain.Row{"projectId": projectID, "skill": domain.Row{"title": "Draft to validate", "version": "1.0.0"}}))
	saveSkill := b.object(reflect.TypeOf(harness.Skill{}), true)
	saveSkill["properties"].(domain.Row)["status"] = enum("draft", "published")
	saveSkill["required"] = []string{"status"}
	schemas["RuntimeCoreSkillSaveRequest"] = obj(domain.Row{"projectId": UUIDSchema(), "skill": saveSkill}, "projectId", "skill")
	set("/runtime/skills", "post", operation("Save a new immutable project method version as draft or validated published; omitted id gets project.UUID, orafo.* namespace is reserved, published versions must pass validation", "201", skillRead, "RuntimeCoreSkillSaveRequest", domain.Row{"projectId": projectID, "skill": domain.Row{"status": "draft", "version": "1.0.0", "title": "Project draft"}}))
	schemas["RuntimeCoreSkillStatusRequest"] = obj(domain.Row{"projectId": UUIDSchema(), "version": nonblank(), "status": enum("deprecated", "revoked")}, "projectId", "version", "status")
	set("/runtime/skills/{skillID}/status", "post", operation("Deprecate or revoke the exact published/deprecated version; authoring authority required and no revision is rewritten", "200", obj(domain.Row{"status": enum("deprecated", "revoked")}, "status"), "RuntimeCoreSkillStatusRequest", domain.Row{"projectId": projectID, "version": "1.0.0", "status": "deprecated"}), parameter("skillID", "path", true, nonblank(), "Exact project method identifier, not a UUID or id@version reference."))

	memoryRead := read(harness.MemoryEntry{})
	set("/runtime/memories", "get", operation("Read up to 100 non-deleted project memories newest-updated first, including unconfirmed/disabled entries; not a branch-scoped retrieval", "200", obj(domain.Row{"memories": arr(memoryRead)}, "memories"), "", nil), projectQuery()...)
	memory := b.object(reflect.TypeOf(harness.MemoryEntry{}), true)
	mp := memory["properties"].(domain.Row)
	mp["id"], mp["projectId"], mp["kind"], mp["predicate"], mp["status"] = StringSchema(), UUIDSchema(), enum("preference", "lesson", "reference"), nonblank(), enum("candidate", "confirmed")
	context := b.object(reflect.TypeOf(harness.MemoryContextV1{}), true)
	cp := context["properties"].(domain.Row)
	cp["schemaVersion"], cp["role"] = domain.Row{"type": "integer", "const": 1}, enum("preference", "lesson", "reference", "fact-index", "hard-constraint", "rejected-direction")
	idList := func(max int) domain.Row {
		return domain.Row{"type": "array", "items": UUIDSchema(), "maxItems": max, "uniqueItems": true}
	}
	cp["branchId"], cp["entityIds"], cp["overrides"] = nullable(UUIDSchema()), idList(100), idList(20)
	pin := obj(domain.Row{"kind": enum("entity-detail-field", "brief-fact", "brief-constraint", "rejected-reference"), "id": UUIDSchema(), "revision": positive(), "partId": domain.Row{"type": "string", "maxLength": 200}, "sha256": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}}, "kind", "id", "revision", "sha256")
	cp["sourcePins"] = domain.Row{"type": "array", "items": pin, "maxItems": 8}
	storyScope := obj(domain.Row{"scriptDocumentId": UUIDSchema(), "scriptRevision": positive(), "sceneIds": idList(1000)}, "scriptDocumentId", "scriptRevision", "sceneIds")
	storyScope["properties"].(domain.Row)["sceneIds"].(domain.Row)["minItems"] = 1
	cp["storyScope"] = nullable(storyScope)
	cp["validUntil"].(domain.Row)["description"] = "When supplied, must be strictly in the future at server validation time."
	context["required"] = []string{"schemaVersion", "role", "entityIds", "sourcePins", "overrides"}
	mandatoryRole := enum("fact-index", "hard-constraint", "rejected-direction")
	context["allOf"] = []domain.Row{
		{"if": domain.Row{"properties": domain.Row{"role": mandatoryRole}, "required": []string{"role"}}, "then": domain.Row{"properties": domain.Row{"branchId": UUIDSchema(), "sourcePins": domain.Row{"minItems": 1, "maxItems": 1}}, "required": []string{"branchId"}}, "else": domain.Row{"properties": domain.Row{"sourcePins": domain.Row{"maxItems": 0}}}},
		{"if": domain.Row{"properties": domain.Row{"branchId": domain.Row{"type": "null"}}}, "then": domain.Row{"properties": domain.Row{"entityIds": domain.Row{"maxItems": 0}, "storyScope": domain.Row{"type": "null"}, "sourcePins": domain.Row{"maxItems": 0}}}},
	}
	schemas["RuntimeCoreMemoryContextRequest"] = context
	mp["context"] = nullable(ref("RuntimeCoreMemoryContextRequest"))
	for _, field := range []string{"workspaceId", "actorId", "revision", "confirmedBy", "reviewedAt", "createdAt"} {
		mp[field].(domain.Row)["readOnly"] = true
		mp[field].(domain.Row)["description"] = "Server owned; supplied values are ignored or replaced."
	}
	memory["required"] = []string{"projectId", "kind", "predicate", "status"}
	memory["allOf"] = []domain.Row{
		{"if": domain.Row{"properties": domain.Row{"context": domain.Row{"type": "object", "properties": domain.Row{"role": mandatoryRole}, "required": []string{"role"}}}, "required": []string{"context"}}, "else": domain.Row{"required": []string{"value", "source"}, "properties": domain.Row{"value": nonblank(), "source": nonblank()}}},
		{"if": domain.Row{"properties": domain.Row{"context": domain.Row{"type": "object"}}, "required": []string{"context"}}, "then": domain.Row{"properties": domain.Row{"predicate": domain.Row{"maxLength": 200}, "value": domain.Row{"maxLength": 8000}}}},
	}
	for _, pair := range []struct{ role, kind string }{{"preference", "preference"}, {"lesson", "lesson"}, {"reference", "reference"}, {"fact-index", "reference"}, {"hard-constraint", "reference"}, {"rejected-direction", "reference"}} {
		memory["allOf"] = append(memory["allOf"].([]domain.Row), domain.Row{"if": domain.Row{"properties": domain.Row{"context": domain.Row{"type": "object", "properties": domain.Row{"role": domain.Row{"const": pair.role}}, "required": []string{"role"}}}, "required": []string{"context"}}, "then": domain.Row{"properties": domain.Row{"kind": domain.Row{"const": pair.kind}}}})
	}
	memory["description"] = "Without context, value/source are required. A typed context is validated against live authoring sources; mandatory facts are derived from those sources and cannot be replaced by value. Confirmation is explicit."
	schemas["RuntimeCoreMemoryCreateRequest"] = memory
	set("/runtime/memories", "post", operation("Create an explicitly candidate or confirmed memory under authoring authority; server derives owner, revision and confirmation metadata", "201", memoryRead, "RuntimeCoreMemoryCreateRequest", domain.Row{"projectId": projectID, "kind": "preference", "predicate": "tone", "value": "Use concise language", "source": "Explicit creator preference", "status": "candidate"}))
	schemas["RuntimeCoreMemoryPatchRequest"] = obj(domain.Row{"projectId": UUIDSchema(), "expectedRevision": positive(), "status": enum("candidate", "confirmed", "disabled", "deleted", "contested"), "value": StringSchema()}, "projectId", "expectedRevision", "status")
	schemas["RuntimeCoreMemoryPatchRequest"].(domain.Row)["description"] = "Revision CAS. Omitted/empty value retains the prior value unless deleting; deletion clears value and compiled copies. Scoped mandatory facts cannot be replaced through this legacy route."
	set("/runtime/memories/{memoryID}", "patch", operation("Explicit memory status/value change with current revision CAS; deletion purges runtime copies, not already adopted works or external submissions", "200", obj(domain.Row{"status": domain.Row{"type": "string", "const": "applied"}, "historyPayloadsMayBeIncomplete": boolSchema()}, "status", "historyPayloadsMayBeIncomplete"), "RuntimeCoreMemoryPatchRequest", domain.Row{"projectId": projectID, "expectedRevision": 1, "status": "disabled"}), parameter("memoryID", "path", true, nonblank(), "Original memory identifier; legacy memory IDs are opaque text, not necessarily UUIDs."))
	uses := obj(domain.Row{"runId": UUIDSchema(), "operationId": StringSchema(), "step": intSchema()}, "runId", "operationId", "step")
	set("/runtime/memories/{memoryID}/usage", "get", operation("Read original attempt references whose compiled render names this memory; no provider call or inferred adoption history", "200", obj(domain.Row{"uses": arr(uses), "deletionScope": StringSchema()}, "uses", "deletionScope"), "", nil), append(projectQuery(), parameter("memoryID", "path", true, nonblank(), "Original opaque-text memory identifier."))...)

	promptRead, promptWrite := read(harness.PromptDefinition{}), write(harness.PromptDefinition{})
	set("/runtime/prompts", "get", operation("Read at most 100 project prompt revisions newest-created first; legacy prompt definitions are separate from prompt-record authoring", "200", obj(domain.Row{"prompts": arr(promptRead)}, "prompts"), "", nil), projectQuery()...)
	savePrompt := b.object(reflect.TypeOf(harness.PromptDefinition{}), true)
	pp := savePrompt["properties"].(domain.Row)
	pp["id"], pp["status"] = StringSchema(), enum("draft", "published")
	pp["version"].(domain.Row)["description"] = "Omitted or below 1 becomes version 1. Existing id/revision is never overwritten."
	savePrompt["required"] = []string{"status"}
	schemas["RuntimeCorePromptSaveRequest"] = obj(domain.Row{"projectId": UUIDSchema(), "prompt": savePrompt}, "projectId", "prompt")
	set("/runtime/prompts", "post", operation("Save a new legacy project prompt revision as draft or published; omitted id is allocated, version below 1 defaults to 1 and publication compiles deterministically", "201", promptRead, "RuntimeCorePromptSaveRequest", domain.Row{"projectId": projectID, "prompt": domain.Row{"title": "Project prompt", "status": "draft", "sections": []domain.Row{{"id": "instruction", "role": "user", "content": "Write a concise draft"}}}}))
	schemas["RuntimeCorePromptPreviewRequest"] = obj(domain.Row{"projectId": UUIDSchema(), "branchId": optionalID(), "targetObjectId": optionalID(), "storyPoint": nullable(read(harness.MemoryStoryPointV1{})), "goal": StringSchema(), "prompt": promptWrite, "useMemories": boolSchema()}, "projectId")
	schemas["RuntimeCorePromptPreviewRequest"].(domain.Row)["allOf"] = []domain.Row{{"if": domain.Row{"properties": domain.Row{"useMemories": domain.Row{"const": true}}, "required": []string{"useMemories"}}, "then": domain.Row{"required": []string{"branchId"}, "properties": domain.Row{"branchId": UUIDSchema(), "goal": domain.Row{"maxLength": 4000}}}}}
	schemas["RuntimeCorePromptPreviewRequest"].(domain.Row)["description"] = "Omitted prompt/goal use compiler defaults; useMemories defaults false. When true, persist an explainable scoped retrieval and bind its ID/digest into the render. No model is called. Branch is passed as supplied to memory retrieval, not silently resolved here."
	preview := operation("Compile a legacy prompt with optional current scoped memory retrieval; return render plus providerCalls=0", "200", obj(domain.Row{"render": read(harness.PromptRender{}), "providerCalls": domain.Row{"type": "integer", "const": 0}}, "render", "providerCalls"), "RuntimeCorePromptPreviewRequest", domain.Row{"projectId": projectID, "goal": "Write one concise line", "useMemories": false})
	preview["responses"].(domain.Row)["503"] = domain.Row{"description": "Memory retrieval or storage temporarily unavailable; retain original retrieval identity.", "content": jsonContent(ref("RuntimeCoreError"))}
	set("/runtime/prompts/preview", "post", preview)

	set("/runtime/runs/{runID}/attempts", "get", operation("Read original attempts in step order with public request/result/render evidence; unknown outcomes are never automatically resent", "200", obj(domain.Row{"attempts": arr(read(harness.Attempt{})), "retryPolicy": StringSchema()}, "attempts", "retryPolicy"), "", nil), parameter("runID", "path", true, UUIDSchema(), "Original accessible Run. Personal Runs require their owner; specialized Runs keep their module access fences."))
	input := b.object(reflect.TypeOf(harness.Input{}), true)
	ip := input["properties"].(domain.Row)
	ip["messageId"], ip["kind"], ip["expectedPlanRevision"] = UUIDSchema(), enum("pause", "resume", "cancel", "steer", "material"), positive()
	for _, field := range []string{"runId", "receipt", "reason", "receivedAt", "appliedAt"} {
		ip[field].(domain.Row)["readOnly"] = true
		ip[field].(domain.Row)["description"] = "Server owned; runId is taken from the URL and receipt/timestamps are read back from durable storage."
	}
	input["required"] = []string{"messageId", "kind", "expectedPlanRevision"}
	input["allOf"] = []domain.Row{{"if": domain.Row{"properties": domain.Row{"kind": enum("steer", "material")}, "required": []string{"kind"}}, "then": domain.Row{"properties": domain.Row{"text": nonblank()}, "required": []string{"text"}}}}
	input["description"] = "Caller retains a stable messageId; exact duplicate returns the original receipt, conflicting reuse is rejected. expectedPlanRevision must match. Terminal Runs are immutable; resume is limited to paused/waiting-input/interrupted. Frozen media and specialized method/production/personal Runs keep additional control fences. 202 means accepted, not applied or remotely cancelled."
	schemas["RuntimeCoreRunInputRequest"] = input
	set("/runtime/runs/{runID}/inputs", "post", operation("Accept one stable original control/input and return its durable receipt; preserve the original messageId and inspect inputs/events instead of resending unknown outcomes", "202", read(harness.Input{}), "RuntimeCoreRunInputRequest", domain.Row{"messageId": requestID, "kind": "pause", "expectedPlanRevision": 1}), parameter("runID", "path", true, UUIDSchema(), "Original accessible Run; production tasks must use their scoped production input route."))

	registerRuntimeCoreSpeechOpenAPI(paths, schemas, b, operation, parameter, projectQuery, branchQuery)
	source := obj(domain.Row{"entityId": UUIDSchema(), "entityRevision": intSchema(), "title": StringSchema(), "type": StringSchema(), "content": StringSchema(), "properties": ref("RuntimeCoreJSONValue"), "takeId": UUIDSchema(), "takeRevision": intSchema(), "asset": ref("Asset"), "entityDetails": read(domain.ResolvedDetailPin{})}, "entityId", "entityRevision", "title", "type", "content", "properties")
	// Source is the selected original entity snapshot; providers receive the
	// pinned binary described by sourceMap, never an arbitrary URL from the caller.
	reference := obj(domain.Row{"selection": read(harness.ReferenceInputSelection{}), "sourceMap": read(harness.FrozenReferenceInput{}), "source": nullable(source), "name": nullable(StringSchema()), "status": nullable(StringSchema())}, "selection", "sourceMap", "source", "name", "status")
	unsupported := obj(domain.Row{"bindingId": UUIDSchema(), "name": nullable(StringSchema()), "reason": StringSchema()}, "bindingId", "name", "reason")
	result := obj(domain.Row{"projectId": UUIDSchema(), "branchId": UUIDSchema(), "targetObjectId": UUIDSchema(), "briefDigest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "briefRevision": positive(), "ready": boolSchema(), "diagnostics": nullable(arr(read(domain.BriefDiagnostic{}))), "references": arr(reference), "unsupported": arr(unsupported), "capability": read(gateway.Capability{})}, "projectId", "branchId", "targetObjectId", "briefDigest", "briefRevision", "ready", "diagnostics", "references", "unsupported", "capability")
	set("/runtime/reference-inputs", "get", operation("Review pinned current reference inputs and exact configured capability; ready requires exactly one supported reference, and the returned Brief digest must be explicitly preserved for generation", "200", result, "", nil), append(projectQuery(), branchQuery(false), parameter("targetObjectId", "query", true, UUIDSchema(), "Exactly one accessible target entity."), parameter("modality", "query", true, enum("image", "video"), "Exact reference adapter. Current contracts remain image-01 identity or a supported video first frame."))...)

	schemas["RuntimeCoreSpeechAssemblyRequest"] = obj(domain.Row{"id": UUIDSchema(), "projectId": UUIDSchema(), "branchId": optionalID(), "targetObjectId": UUIDSchema(), "documentId": UUIDSchema(), "expectedRevision": positive()}, "id", "projectId", "targetObjectId", "documentId", "expectedRevision")
	schemas["RuntimeCoreSpeechAssemblyRequest"].(domain.Row)["description"] = "Omitted/empty branchId resolves the default branch. Only current explicitly adopted sentence Takes with matching text/voice/readings are assembled; document revision CAS and active-production guard remain enforced. Exact same id/scope/document/revision returns the original Run; different reuse conflicts. Local deterministic assembly creates a durable Run without a paid speech-provider request."
	set("/runtime/speech-documents/assemble", "post", operation("Create or recover the original deterministic local audio assembly Run from current adopted sentence Takes; queued execution is distinct from completed output", "202", ref("RuntimeRunRead"), "RuntimeCoreSpeechAssemblyRequest", domain.Row{"id": requestID, "projectId": projectID, "targetObjectId": targetID, "documentId": "44444444-4444-4444-8444-444444444444", "expectedRevision": 1}))
}

func registerRuntimeCoreSpeechOpenAPI(paths, schemas domain.Row, b runtimeCoreTypes, operation func(string, string, domain.Row, string, any) domain.Row, parameter func(string, string, bool, domain.Row, string) domain.Row, projectQuery func() []domain.Row, branchQuery func(bool) domain.Row) {
	read := func(v any) domain.Row { return b.schema(reflect.TypeOf(v), false) }
	path := func(name string) domain.Row {
		return parameter(name, "path", true, UUIDSchema(), "Original command identifier; this GET does not create or resubmit a command.")
	}
	set := func(url string, result domain.Row, summary string, parameters []domain.Row) {
		op := operation(summary, "200", result, "", nil)
		op["parameters"] = parameters
		paths[url] = domain.Row{"get": op}
	}
	stamp := domain.Row{"type": "string", "format": "date-time"}
	speechDocument := obj(domain.Row{"id": UUIDSchema(), "entityId": UUIDSchema(), "revision": intSchema(), "document": read(domain.SpeechDocument{})}, "id", "entityId", "revision", "document")
	catalog := obj(domain.Row{"available": boolSchema(), "provider": StringSchema(), "model": StringSchema(), "voices": arr(StringSchema()), "defaultVoice": StringSchema(), "reason": StringSchema(), "parameters": domain.Row{"type": "object", "additionalProperties": read(gateway.Parameter{})}}, "available", "provider", "model", "voices", "defaultVoice")
	candidate := obj(domain.Row{"id": UUIDSchema(), "revision": intSchema(), "assetId": UUIDSchema(), "durationMs": nullable(intSchema()), "mimeType": StringSchema(), "url": StringSchema(), "provenance": ref("RuntimeCoreJSONValue"), "createdAt": stamp}, "id", "revision", "assetId", "durationMs", "mimeType", "url", "provenance", "createdAt")
	state := obj(domain.Row{"id": UUIDSchema(), "digest": StringSchema(), "current": boolSchema()}, "id", "digest", "current")
	response := obj(domain.Row{"speechDocument": nullable(speechDocument), "catalog": catalog, "candidates": arr(candidate), "runs": arr(ref("RuntimeRunRead")), "segmentStates": arr(state)}, "speechDocument", "catalog", "candidates", "runs", "segmentStates")
	set("/runtime/speech-documents", response, "Read one current branch/entity speech document, catalog, sentence states and up to 500 audio candidates; an uninitialized document is null and overflow is rejected rather than truncated", append(projectQuery(), branchQuery(false), parameter("entityId", "query", true, UUIDSchema(), "Accessible speech entity in the selected branch.")))
	set("/runtime/speech-documents/commands/{commandID}", ref("CommandResult"), "Read the exact original speech.* command receipt in its original project and branch; absence never authorizes a replacement write", append(projectQuery(), branchQuery(true), path("commandID")))
	reading := read(domain.ConfirmedSpeechReading{})
	preview := obj(domain.Row{"segmentId": UUIDSchema(), "preview": read(domain.SpeechReadingPreview{}), "voice": read(domain.VoiceVersion{}), "locked": boolSchema(), "needsConfirmation": boolSchema(), "hasAudio": boolSchema(), "reading": nullable(reading)}, "segmentId", "preview", "voice", "locked", "needsConfirmation", "hasAudio", "reading")
	unavailable := obj(domain.Row{"segmentId": UUIDSchema(), "sourceText": StringSchema(), "ready": domain.Row{"type": "boolean", "const": false}, "needsConfirmation": domain.Row{"type": "boolean", "const": false}, "diagnostics": arr(obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message"))}, "segmentId", "sourceText", "ready", "needsConfirmation", "diagnostics")
	document := obj(domain.Row{"id": UUIDSchema(), "entityId": UUIDSchema(), "entityTitle": StringSchema(), "revision": intSchema(), "previews": arr(domain.Row{"oneOf": []domain.Row{preview, unavailable}})}, "id", "entityId", "entityTitle", "revision", "previews")
	dictionary := obj(domain.Row{"id": UUIDSchema(), "workspaceId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "revision": intSchema(), "document": read(domain.PronunciationDocument{}), "createdAt": stamp, "updatedAt": stamp}, "id", "workspaceId", "projectId", "branchId", "revision", "document", "createdAt", "updatedAt")
	pronunciationCatalog := obj(domain.Row{"provider": domain.Row{"type": "string", "const": "dashscope"}, "model": StringSchema(), "available": boolSchema(), "adapters": arr(domain.Row{"type": "string", "const": "plain_text_replacement"}), "textMaxLength": domain.Row{"type": "integer", "const": 600}, "reason": StringSchema()}, "provider", "model", "available", "adapters", "textMaxLength")
	set("/runtime/pronunciation", obj(domain.Row{"dictionary": nullable(dictionary), "documents": arr(document), "catalog": pronunciationCatalog}, "dictionary", "documents", "catalog"), "Read one consistent project-shared-lock pronunciation dictionary/document preview surface in a resolved branch; no speech synthesis or implied confirmation", append(projectQuery(), branchQuery(false)))
	set("/runtime/pronunciation/commands/{commandID}", obj(domain.Row{"commandId": UUIDSchema(), "type": domain.Row{"type": "string", "enum": []string{"pronunciation.entry.save", "pronunciation.entry.withdraw", "pronunciation.confirm"}}, "actorId": UUIDSchema(), "result": ref("CommandResult")}, "commandId", "type", "actorId", "result"), "Read the exact original pronunciation command envelope and receipt in its original project/branch", append(projectQuery(), branchQuery(true), path("commandID")))
}
