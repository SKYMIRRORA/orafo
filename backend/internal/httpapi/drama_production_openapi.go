package httpapi

import (
	"sort"
	"strings"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/harness"
)

// registerDramaProductionOpenAPI describes the dedicated, author-private HTTP
// handlers. These commands do not add capabilities to the generic Production
// admission, and their receipts are not the larger private Run persistence DTO.
func registerDramaProductionOpenAPI(paths, schemas domain.Row) {
	const prefix = "DramaProduction"
	id := UUIDSchema()
	queryOptionalID := domain.Row{"anyOf": []domain.Row{id, {"type": "string", "const": ""}}}
	// StrictDecode uses encoding/json's scalar zero-value semantics. Only the
	// optional/zero-valued body fields below may default null to "" or 0;
	// query parameters and semantically required identities remain non-null.
	bodyOptionalID := nullable(queryOptionalID)
	revision := domain.Row{"type": "integer", "minimum": 1, "format": "int64"}
	optionalRevision := nullable(intSchema())
	hash := rwfHash()
	zero := nullable(domain.Row{"type": "integer", "const": 0})
	budget := obj(domain.Row{
		"maxSteps": rwfInt(1, 8), "maxOutputTokens": rwfInt(1, 16384), "maxDurationSeconds": rwfInt(1, 86400),
		"maxImages": zero, "maxAudio": zero, "maxVideos": zero,
	}, "maxSteps", "maxOutputTokens", "maxDurationSeconds")
	limits := obj(domain.Row{
		"inputTokenLimit": rwfInt(1024, 200000), "outputTokenLimit": rwfInt(1, 16384),
		"maxModelSteps": rwfInt(1, 8), "maxToolCalls": rwfInt(1, 64),
		"maxContextBytes": rwfInt(1024, 2*1024*1024), "maxContextItems": rwfInt(1, 16),
		"maxObservationFrames": zero, "maxAudioSeconds": zero, "deadlineMs": rwfInt(1000, 86400000),
		"maxSchemaRepairRounds": zero, "maxSemanticReworkRounds": nullable(rwfInt(0, 4)),
	}, "inputTokenLimit", "outputTokenLimit", "maxModelSteps", "maxToolCalls", "maxContextBytes", "maxContextItems", "maxObservationFrames", "maxAudioSeconds", "deadlineMs", "maxSchemaRepairRounds", "maxSemanticReworkRounds")
	limits["description"] = "All eleven keys are explicit. maxModelSteps/outputTokenLimit/deadlineMs must equal budget.maxSteps/maxOutputTokens/maxDurationSeconds*1000; the server checks those cross-field equalities. Null is decoded as zero only for the zero-valued observation/audio/schema-repair limits and maxSemanticReworkRounds. No observation, audio or schema-repair allowance."
	taskTypes := []string{}
	for _, task := range drama.Catalog().Tasks {
		if task.Available {
			taskTypes = append(taskTypes, task.TaskType)
		}
	}
	sort.Strings(taskTypes)
	schemas[prefix+"WritingPlanContext"] = obj(domain.Row{
		"schemaVersion": domain.Row{"type": "integer", "const": 1},
		"artifactId":    id, "reviewArtifactId": id,
	}, "schemaVersion", "artifactId", "reviewArtifactId")
	schemas[prefix+"PrepareRequest"] = obj(domain.Row{
		"projectId": id, "branchId": bodyOptionalID, "commandId": id,
		"planId": bodyOptionalID, "expectedPlanRevision": optionalRevision,
		"targetObjectId": id, "expectedObjectRevision": revision,
		"taskType": rwfEnum(taskTypes...),
		"goal":     rwfNonblank(8000), "candidateArtifactId": bodyOptionalID, "replaceTaskId": bodyOptionalID,
		"expectedPolicyDigest": nullable(domain.Row{"anyOf": []domain.Row{hash, {"type": "string", "const": ""}}}),
		"memoryRetrieval":      nullable(obj(domain.Row{"id": id, "digest": hash}, "id", "digest")),
		"knowledgePreview":     nullable(obj(domain.Row{"id": id, "digest": hash}, "id", "digest")),
		"writingPlanContext":   nullable(ref(prefix + "WritingPlanContext")),
		"recheckFindingIds":    nullable(domain.Row{"type": "array", "items": id, "maxItems": 16, "uniqueItems": true}),
		"expectedTaskRevision": optionalRevision, "reworkReceiptId": bodyOptionalID,
		"budget": budget, "limits": limits,
	}, "projectId", "commandId", "targetObjectId", "expectedObjectRevision", "taskType", "goal", "budget", "limits")
	prepareSchema := schemas[prefix+"PrepareRequest"].(domain.Row)
	prepareSchema["description"] = "The registered available text tasks include six original tasks and 36 role-specific professional tasks. Professional tasks require an explicitly enabled role definition and actual scoped source. New bounded professional.episode_writer and candidate-review professional.script_reviewer tasks on a real structured script receive a server-derived ordinaryWritingWorkflow v1 binding; other professional tasks, mixed plans and legacy unmarked bindings retain the current developer gate. Only professional.script_reviewer candidateReview v1 and professional.episode_writer receipt-scoped local rework have text candidate adapters. No professional task may generate or observe media, or adopt output. Optional project memory and curated knowledge require the enabled fixed policy and original complete-group pins. Director shot.plan/shot.revise require a structured script with registered scenes and produce planning candidates only. A nonempty planId requires its current expectedPlanRevision. Candidate/rework references must match the same original author, plan, current task generation, fixed source and real receipt. Nonempty recheckFindingIds is limited to script.recheck or professional.script_reviewer and must exactly equal the current producer's entire frozen finding set; partial closures and aggregation of review reports are not supported. Candidate patches remain bound to their original immutable source. Omitted/empty/null branchId resolves the default branch. Null optional scalars decode to zero values. The professional.episode_writer output is an advisory writing plan, not canonical manuscript. Explicit writingPlanContext v1 is only for a new episode.revise task in the same original plan and target: the server proves the two current successful professional Runs, exact submitted final reports, actual complete source reads, valid lineage and the entire independent finding closure. The native writer must separately read the real canonical source and both fixed advisory reports through their issued tools. The reviewed_writing_plan_v1 handoff purpose admits only this context, never execution or adoption approval. Every new stage retains its own prepare/admit and budget; native script.recheck and complete-document CAS adoption remain mandatory, and stale upstream evidence is rejected again at final admission and adoption. Only professional.script_reviewer reviews the fixed same-author/same-plan/same-target professional.episode_writer artifact and cites separate real original-source and candidate read receipts. The writer previous generation remains diagnostic context. Task-plan selection preserves the validated original plan/step intent and source pins; selection does not admit a task."
	prepareSchema["allOf"] = []domain.Row{{
		"if": domain.Row{"required": []string{"writingPlanContext"}, "properties": domain.Row{"writingPlanContext": domain.Row{"type": "object"}}},
		"then": domain.Row{"required": []string{"planId", "expectedPlanRevision"}, "properties": domain.Row{
			"taskType": domain.Row{"const": "episode.revise"}, "planId": id, "expectedPlanRevision": revision,
			"candidateArtifactId": nullable(domain.Row{"type": "string", "const": ""}),
			"replaceTaskId":       nullable(domain.Row{"type": "string", "const": ""}),
			"reworkReceiptId":     nullable(domain.Row{"type": "string", "const": ""}),
			"recheckFindingIds":   nullable(domain.Row{"type": "array", "maxItems": 0}),
			"planSelection":       domain.Row{"type": "null"},
		}},
	}, {
		"if":   domain.Row{"required": []string{"planId"}, "properties": domain.Row{"planId": domain.Row{"type": "string", "minLength": 1}}},
		"then": domain.Row{"required": []string{"expectedPlanRevision"}, "properties": domain.Row{"expectedPlanRevision": revision}},
	}, {
		"if":   domain.Row{"required": []string{"candidateArtifactId"}, "properties": domain.Row{"candidateArtifactId": domain.Row{"type": "string", "minLength": 1}}},
		"then": domain.Row{"required": []string{"planId"}, "properties": domain.Row{"planId": id}},
	}, {
		"if": domain.Row{"required": []string{"replaceTaskId"}, "properties": domain.Row{"replaceTaskId": domain.Row{"type": "string", "minLength": 1}}},
		"then": domain.Row{"required": []string{"planId", "reworkReceiptId", "expectedTaskRevision"}, "properties": domain.Row{
			"planId": id, "reworkReceiptId": id, "expectedTaskRevision": revision,
		}},
	}, {
		"if":   domain.Row{"required": []string{"recheckFindingIds"}, "properties": domain.Row{"recheckFindingIds": domain.Row{"type": "array", "minItems": 1}}},
		"then": domain.Row{"required": []string{"planId", "candidateArtifactId"}, "properties": domain.Row{"taskType": rwfEnum("script.recheck", "professional.script_reviewer"), "planId": id, "candidateArtifactId": id}},
	}}
	schemas[prefix+"AdmitRequest"] = obj(domain.Row{
		"projectId": id, "branchId": bodyOptionalID, "commandId": id, "prepareCommandId": id,
		"expectedInputDigest": hash, "approveTextCalls": rwfInt(1, 8), "approveOutputTokensPerCall": rwfInt(1, 16384),
	}, "projectId", "commandId", "prepareCommandId", "expectedInputDigest", "approveTextCalls", "approveOutputTokensPerCall")
	schemas[prefix+"HandoffRequest"] = obj(domain.Row{
		"commandId": id, "action": rwfEnum("offer", "validate", "accept_for_context", "reject"), "offerId": bodyOptionalID,
		"producerTaskId": id, "producerGeneration": revision, "artifactId": id,
		"recipientTaskId": id, "recipientGeneration": revision,
		"purpose":              rwfEnum("candidate_for_review", "diagnostic_reference", "reviewed_writing_plan_v1"),
		"expectedPlanRevision": revision, "expectedRecipientRevision": revision, "expectedInputDigest": hash,
	}, "commandId", "action", "producerTaskId", "producerGeneration", "artifactId", "recipientTaskId", "recipientGeneration", "purpose", "expectedPlanRevision", "expectedRecipientRevision", "expectedInputDigest")
	schemas[prefix+"HandoffRequest"].(domain.Row)["allOf"] = []domain.Row{{
		"if":   domain.Row{"required": []string{"action"}, "properties": domain.Row{"action": rwfEnum("validate", "accept_for_context", "reject")}},
		"then": domain.Row{"required": []string{"offerId"}, "properties": domain.Row{"offerId": id}},
	}}
	findingIDs := domain.Row{"type": "array", "items": id, "minItems": 1, "maxItems": 200, "uniqueItems": true}
	schemas[prefix+"ReworkRequest"] = obj(domain.Row{
		"commandId": id, "targetTaskId": id, "generation": revision,
		"expectedPlanRevision": revision, "expectedTaskRevision": revision, "inputDigest": hash,
		"findingIds": findingIDs, "reason": domain.Row{"type": "string", "minLength": 1},
	}, "commandId", "targetTaskId", "generation", "expectedPlanRevision", "expectedTaskRevision", "inputDigest", "findingIds", "reason")
	schemas[prefix+"ControlRequest"] = obj(domain.Row{
		"messageId": id, "kind": rwfEnum("pause", "resume", "cancel", "accept"),
		"taskIds":               domain.Row{"type": "array", "items": id, "minItems": 1, "maxItems": 16, "uniqueItems": true},
		"expectedPlanRevision":  revision,
		"expectedTaskRevisions": domain.Row{"type": "object", "additionalProperties": revision},
		"text":                  nullable(rwfText(8000)),
	}, "messageId", "kind", "taskIds", "expectedPlanRevision", "expectedTaskRevisions")

	// rwfResponse follows writeJSON/publicRuntimeValue's redaction and nullable
	// JSON encodings. Each of these is the actual object handed to writeJSON;
	// do not replace an admission receipt with harness.Run or a database row.
	for _, item := range []struct {
		name  string
		value any
	}{
		{"Catalog", drama.CatalogSnapshot{}}, {"Prepared", harness.DramaPreparedPublic{}},
		{"AdmissionReceipt", harness.DramaAdmissionReceipt{}}, {"Plan", harness.ProductionPlan{}},
		{"HandoffReceipt", harness.DramaHandoffReceipt{}}, {"ReworkReceipt", harness.DramaReworkReceipt{}},
		{"MaterializedCandidate", harness.DramaMaterializedCandidate{}}, {"AdoptionResult", domain.Result{}},
		{"CandidateAdoption", harness.DramaCandidateAdoption{}},
		{"DirectorCandidate", data.DramaDirectorCandidate{}},
	} {
		schemas[prefix+item.name] = rwfResponse(schemas, item.value)
	}
	schemas[prefix+"CandidateReview"] = obj(domain.Row{
		"artifactId": id, "taskId": id, "generation": revision, "runId": id, "candidateArtifactId": id,
		"eligible": boolSchema(), "reason": StringSchema(), "report": domain.Row{"type": "object", "additionalProperties": true},
	}, "artifactId", "taskId", "generation", "runId", "candidateArtifactId", "eligible", "reason", "report")
	for _, key := range []string{"memoryInvalidated", "memoryPayloadDeleted", "knowledgeInvalidated", "knowledgePayloadDeleted"} {
		schemas[prefix+"MaterializedCandidate"].(domain.Row)["properties"].(domain.Row)[key] = boolSchema()
	}
	schemas[prefix+"MaterializedCandidate"].(domain.Row)["properties"].(domain.Row)["knowledgeSourceUnavailable"] = boolSchema()
	for _, key := range []string{"memoryPayloadDeleted", "knowledgePayloadDeleted"} {
		schemas[prefix+"AdoptionResult"].(domain.Row)["properties"].(domain.Row)[key] = boolSchema()
	}
	schemas[prefix+"CandidateMetadata"] = obj(domain.Row{"artifactId": id, "taskId": id, "generation": revision, "runId": id, "sourceEntityId": id, "memoryInvalidated": boolSchema(), "memoryPayloadDeleted": boolSchema(), "knowledgeInvalidated": boolSchema(), "knowledgePayloadDeleted": boolSchema()}, "artifactId", "taskId", "generation", "runId", "sourceEntityId", "memoryInvalidated", "memoryPayloadDeleted", "knowledgeInvalidated", "knowledgePayloadDeleted")
	schemas[prefix+"CandidateResponse"] = obj(domain.Row{
		"candidate": domain.Row{"anyOf": []domain.Row{ref(prefix + "MaterializedCandidate"), ref(prefix + "CandidateMetadata")}}, "reviews": arr(ref(prefix + "CandidateReview")), "findingIds": arr(id),
		"adoption":             nullable(ref(prefix + "CandidateAdoption")),
		"memoryPayloadDeleted": boolSchema(), "knowledgePayloadDeleted": boolSchema(),
	}, "candidate", "reviews", "findingIds")
	schemas[prefix+"DirectorCandidateResponse"] = obj(domain.Row{"candidate": ref(prefix + "DirectorCandidate")}, "candidate")
	schemas[prefix+"DirectorAdoptRequest"] = obj(domain.Row{
		"commandId": id, "mode": rwfEnum("initial_only"), "confirmed": domain.Row{"type": "boolean", "const": true},
		"requirementId": id, "expectedEntityRevision": revision, "expectedDocumentRevision": revision, "expectedDocumentDigest": hash,
		"editLeases": nullable(arr(obj(domain.Row{"resourceKind": StringSchema(), "resourceId": id, "clientId": StringSchema(), "token": StringSchema(), "generation": revision}, "resourceKind", "resourceId", "clientId", "token", "generation"))),
	}, "commandId", "mode", "confirmed", "requirementId", "expectedEntityRevision", "expectedDocumentRevision", "expectedDocumentDigest")
	schemas[prefix+"Finding"] = obj(domain.Row{
		"id": id, "taskId": id, "generation": revision, "artifactId": id, "finding": domain.Row{"type": "object", "additionalProperties": true},
		"resolved": boolSchema(), "targetTaskId": queryOptionalID, "targetGeneration": intSchema(), "targetInputDigest": domain.Row{"anyOf": []domain.Row{hash, {"type": "string", "const": ""}}},
	}, "id", "taskId", "generation", "artifactId", "finding", "resolved", "targetTaskId", "targetGeneration", "targetInputDigest")
	schemas[prefix+"FindingsResponse"] = obj(domain.Row{"findings": arr(ref(prefix + "Finding"))}, "findings")
	schemas[prefix+"CommandReceipt"] = obj(domain.Row{
		"method": rwfEnum("admit", "handoff", "rework.prepare"), "planId": id,
		"receipt": domain.Row{"anyOf": []domain.Row{ref(prefix + "AdmissionReceipt"), ref(prefix + "HandoffReceipt"), ref(prefix + "ReworkReceipt")}},
	}, "method", "planId", "receipt")
	schemas[prefix+"AdoptRequest"] = obj(domain.Row{
		"commandId": id, "reviewArtifactId": id, "expectedEntityRevision": revision, "expectedDocumentRevision": revision, "expectedDocumentDigest": hash,
		"editLeases": nullable(arr(obj(domain.Row{"resourceKind": StringSchema(), "resourceId": id, "clientId": StringSchema(), "token": StringSchema(), "generation": revision}, "resourceKind", "resourceId", "clientId", "token", "generation"))),
	}, "commandId", "reviewArtifactId", "expectedEntityRevision", "expectedDocumentRevision", "expectedDocumentDigest")
	schemas[prefix+"AdoptRequest"].(domain.Row)["description"] = "Explicit human adoption of one independently rechecked patch candidate. The server compiles the original patch against the exact complete structured ScriptDocument digest and native revisions, preserving untouched metadata, scenes and empty blocks. The materialized review projection is not a script.save payload. Same original command identity recovers its receipt; editLeases only provide current native editing proof and do not grant authority. No model call, automatic adoption or replacement Run."
	schemas[prefix+"Error"] = domain.Row{"oneOf": []domain.Row{
		obj(domain.Row{"error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}, "error"), ref("Error"),
	}, "description": "Harness errors use {error:{code,message}}; outer authentication, bearer scope and CSRF middleware can return the platform Error directly."}
	content := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	parameter := func(name, in string, required bool) domain.Row {
		schema := id
		if name == "branchId" {
			schema = queryOptionalID
		}
		return domain.Row{"name": name, "in": in, "required": required, "schema": schema}
	}
	operation := func(summary, description, status, output, input string, params []domain.Row, example any) domain.Row {
		responses := domain.Row{status: domain.Row{"description": "Original author-scoped handler response, not a new execution permission.", "content": content(ref(prefix + output))}}
		for _, e := range []struct{ code, description string }{
			{"400", "Malformed/duplicate/unknown/trailing JSON, invalid contract or unsupported control."},
			{"401", "Verified session or API token required before parsing the request."},
			{"403", "Current project authoring authority, bearer write scope or CSRF denied."},
			{"404", "Missing or inaccessible original author, plan or scoped identity."},
			{"409", "Original ID, revision, source or idempotency conflict; read original state."},
			{"413", "Request body exceeds 256KiB or a bounded source is too large."},
			{"424", "Dedicated capability/operation unavailable; no substitute provider is selected."},
		} {
			responses[e.code] = domain.Row{"description": e.description, "content": content(ref(prefix + "Error"))}
		}
		op := domain.Row{"summary": summary, "description": description + " The catalog requires identity only; all other operations recheck project authoring/production authority and original actor scope, including reads. Cookie writes require CSRF; scoped bearer access follows platform middleware. Unknown execution outcomes are queried under the original identity, never replaced.", "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}, "responses": responses}
		if len(params) > 0 {
			op["parameters"] = params
		}
		if input != "" {
			op["x-orafo-request-body-max-bytes"] = 256 << 10
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(prefix + input), "example": example}}}
		}
		return op
	}
	set := func(path, method string, op domain.Row) {
		paths["/runtime/drama-agents/v1"+path] = domain.Row{method: op}
	}
	const a = "11111111-1111-4111-8111-111111111111"
	const b = "22222222-2222-4222-8222-222222222222"
	const c = "33333333-3333-4333-8333-333333333333"
	const d = "44444444-4444-4444-8444-444444444444"
	const e = "55555555-5555-4555-8555-555555555555"
	digest := strings.Repeat("a", 64)
	planPath := []domain.Row{parameter("planID", "path", true)}
	set("/catalog", "get", operation("Read dedicated drama role/task/tool availability", "Discovery includes unavailable definitions. Catalog presence does not register a tool, approve fees, start a Run or permit candidate adoption.", "200", "Catalog", "", nil, nil))
	set("/plans/prepare", "post", operation("Freeze an original drama text task and explicit limits", "Reads the exact target/version and optional same-plan candidate or rework receipt. Preparation dispatches no model request and records an approval explanation, fixed resources and input digest; it is not approval.", "200", "Prepared", "PrepareRequest", nil, domain.Row{"projectId": a, "commandId": b, "targetObjectId": c, "expectedObjectRevision": 1, "taskType": "episode.draft", "goal": "Draft this episode from the fixed source.", "budget": domain.Row{"maxSteps": 2, "maxOutputTokens": 1000, "maxDurationSeconds": 60}, "limits": domain.Row{"inputTokenLimit": 16000, "outputTokenLimit": 1000, "maxModelSteps": 2, "maxToolCalls": 8, "maxContextBytes": 65536, "maxContextItems": 8, "maxObservationFrames": 0, "maxAudioSeconds": 0, "deadlineMs": 60000, "maxSchemaRepairRounds": 0, "maxSemanticReworkRounds": 2}}))
	set("/prepares/{commandID}", "get", operation("Read the original author-owned prepared task", "Looks up the stored preparation by commandID plus original actor/workspace/project/resolved branch. Missing/empty branchId selects the default branch. Reading does not admit or dispatch.", "200", "Prepared", "", []domain.Row{parameter("commandID", "path", true), parameter("projectId", "query", true), parameter("branchId", "query", false)}, nil))
	set("/plans", "post", operation("Explicitly approve the original fixed drama preparation", "prepareCommandId/input digest, original text configuration, approved call count/output tokens and target source must match the stored preparation. A stable commandId atomically creates or appends the original task; same-ID replay returns its original receipt. No media generation or adoption is approved.", "202", "AdmissionReceipt", "AdmitRequest", nil, domain.Row{"projectId": a, "commandId": d, "prepareCommandId": b, "expectedInputDigest": digest, "approveTextCalls": 2, "approveOutputTokensPerCall": 1000}))
	set("/plans/{planID}", "get", operation("Read the original private drama production plan", "Project/branch scope comes from the original plan; current authoring authority and exact plan ownership are rechecked. Returns the existing Production plan projection, tasks, artifacts and input receipts; no new Run.", "200", "Plan", "", planPath, nil))
	set("/plans/{planID}/handoffs", "post", operation("Record or validate an original role handoff", "Recipient must belong to path planID. Producer/artifact/recipient generations, exact frozen input and purpose are rechecked. accept_for_context only admits evidence into that role's context; it never adopts text or a Take.", "200", "HandoffReceipt", "HandoffRequest", planPath, domain.Row{"commandId": a, "action": "offer", "producerTaskId": b, "producerGeneration": 1, "artifactId": c, "recipientTaskId": d, "recipientGeneration": 1, "purpose": "candidate_for_review", "expectedPlanRevision": 1, "expectedRecipientRevision": 1, "expectedInputDigest": digest}))
	set("/plans/{planID}/reworks/prepare", "post", operation("Prepare scoped rework from real reviewer findings", "Target task belongs to path planID; unique finding IDs must be frozen, current and from the same plan/reviewed subject. Returns retained/invalidated task IDs and requiresAdmission:true. It does not dispatch a replacement or reuse old approval.", "200", "ReworkReceipt", "ReworkRequest", planPath, domain.Row{"commandId": a, "targetTaskId": b, "generation": 1, "expectedPlanRevision": 1, "expectedTaskRevision": 1, "inputDigest": digest, "findingIds": []string{e}, "reason": "Address this original reviewer finding."}))
	set("/plans/{planID}/inputs", "post", operation("Control original drama tasks or accept their task contracts", "Strict DTO only allows pause/resume/cancel/accept and explicit task revisions. Server supplies actorId/planId and receipt fields. resume/accept recheck frozen sources. Task acceptance is not user text/candidate adoption; cancellation does not assert supplier cancellation or refund.", "202", "Plan", "ControlRequest", planPath, domain.Row{"messageId": a, "kind": "pause", "taskIds": []string{b}, "expectedPlanRevision": 1, "expectedTaskRevisions": domain.Row{b: 1}}))
	set("/plans/{planID}/findings", "get", operation("Read original findings and their current writer target", "Returns original finding identity, report, resolved state and targetTaskId/targetGeneration/targetInputDigest for this author-private plan. Reading does not resolve a finding or start rework.", "200", "FindingsResponse", "", planPath, nil))
	set("/commands/{commandID}", "get", operation("Recover an original drama command receipt", "Looks up the original actor/workspace/project/resolved-branch command and returns its method, receipt and planId. Use after a lost admission, handoff or rework response; never issue a replacement command to resolve an unknown response.", "200", "CommandReceipt", "", []domain.Row{parameter("commandID", "path", true), parameter("projectId", "query", true), parameter("branchId", "query", false)}, nil))
	candidatePath := []domain.Row{parameter("planID", "path", true), parameter("artifactID", "path", true)}
	set("/plans/{planID}/candidates/{artifactID}", "get", operation("Read the original candidate as a derived complete review view", "Returns candidate provenance, original mode/payload/patches, baseSource/baseDocumentDigest, changes, baseView/view/contentDigest, matching reviews and original findingIds. view.documentDigest retains original artifact identity. This projection omits native document metadata and is never a canonical save payload. Reading remains available after findings close and does not adopt or dispatch.", "200", "CandidateResponse", "", candidatePath, nil))
	set("/plans/{planID}/candidates/{artifactID}/adopt", "post", operation("Explicitly adopt one independently reviewed original patch", "Requires the chosen original independent recheck and all original finding closures, current authoring permission, source document digest, entity/document CAS and native edit leases. The original command compiles a script.save in the same domain transaction; unchanged native metadata and source history are retained. A changed source rejects; unknown responses recover only the same command. Only structured ScriptDocument patch adoption is supported.", "200", "AdoptionResult", "AdoptRequest", candidatePath, domain.Row{"commandId": a, "reviewArtifactId": b, "expectedEntityRevision": 1, "expectedDocumentRevision": 1, "expectedDocumentDigest": digest}))
	set("/plans/{planID}/candidates/{artifactID}/adoptions/{commandID}", "get", operation("Recover the original human adoption receipt", "Returns the original native domain command result for this exact plan/candidate/command and author. Read after an unknown POST response; recovery does not rerun model work or reapply text. Native source freshness is not used to erase an already completed receipt.", "200", "AdoptionResult", "", []domain.Row{parameter("planID", "path", true), parameter("artifactID", "path", true), parameter("commandID", "path", true)}, nil))
	set("/plans/{planID}/shot-candidates/{artifactID}", "get", operation("Read the original director shot candidate", "Returns the exact submitted shot plan, current source CAS, actual requirement choices, planning blockers and any original adoption receipt. Same-task scene and coverage proposal IDs and actual script/capability reads are rechecked. This text plan grants no media execution or observation.", "200", "DirectorCandidateResponse", "", candidatePath, nil))
	set("/plans/{planID}/shot-candidates/{artifactID}/adopt", "post", operation("Explicitly create initial ordinary shots from the director candidate", "Requires confirmed:true, mode:initial_only, a current source ScriptRequirement, exact source document/entity CAS and native edit leases. Atomically creates one to six ordinary shots through original script.shots propose/apply guards. Existing shot links are not overwritten. Unknown responses recover only the original command identity; no model call or media approval.", "200", "AdoptionResult", "DirectorAdoptRequest", candidatePath, domain.Row{"commandId": a, "mode": "initial_only", "confirmed": true, "requirementId": b, "expectedEntityRevision": 1, "expectedDocumentRevision": 1, "expectedDocumentDigest": digest}))
	set("/plans/{planID}/shot-candidates/{artifactID}/adoptions/{commandID}", "get", operation("Recover the original director adoption receipt", "Returns the original domain result for the same actor, plan, artifact and command even if the source later changes. It never creates another shot, Run or request.", "200", "AdoptionResult", "", []domain.Row{parameter("planID", "path", true), parameter("artifactID", "path", true), parameter("commandID", "path", true)}, nil))
	registerCreativeTeamPreparePolicyOpenAPI(paths, schemas)
	registerDramaTaskPlanOpenAPI(paths, schemas)
	registerDramaCompletionOpenAPI(paths, schemas)
	registerDramaMemoryOpenAPI(paths, schemas)
	registerCreativeTeamRuntimeSelectionOpenAPI(paths, schemas)
	registerDramaStorySeriesOpenAPI(schemas)
	registerDramaSpecialtyOpenAPI(paths, schemas)
}
