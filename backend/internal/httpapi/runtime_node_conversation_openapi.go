package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
)

// Node transcripts keep their own identities; they do not grant execution or
// substitute for the original Run, project revision, proposal or approval.
func registerRuntimeNodeConversationOpenAPI(paths, schemas domain.Row) {
	id := func() domain.Row {
		return domain.Row{"type": "string", "format": "uuid", "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$", "not": domain.Row{"const": "00000000-0000-0000-0000-000000000000"}}
	}
	decimal := func(positive bool) domain.Row {
		pattern := "^(0|[1-9][0-9]*)$"
		if positive {
			pattern = "^[1-9][0-9]*$"
		}
		return domain.Row{"type": "string", "pattern": pattern, "description": "Canonical decimal string; compare without JavaScript Number conversion."}
	}
	enum := func(values ...string) domain.Row { return domain.Row{"type": "string", "enum": values} }
	stamp := domain.Row{"type": "string", "format": "date-time"}
	b := runtimeCoreTypes{schemas}
	conversation := b.object(reflect.TypeOf(harness.NodeConversation{}), false)
	cp := conversation["properties"].(domain.Row)
	for _, key := range []string{"id", "workspaceId", "projectId", "branchId", "targetObjectId"} {
		cp[key] = id()
	}
	cp["headOrder"], cp["coverage"] = decimal(false), enum("complete", "legacy_partial")
	cp["metadataRevision"] = decimal(true)
	cp["headOrder"].(domain.Row)["readOnly"] = true
	schemas["RuntimeNodeConversation"] = conversation
	schemas["RuntimeNodeConversationNotice"] = obj(domain.Row{"kind": enum("score", "general_prerequisite", "episode_prerequisite"), "text": StringSchema(), "issues": arr(StringSchema())}, "kind", "text", "issues")
	schemas["RuntimeNodeConversationLegacy"] = b.object(reflect.TypeOf(harness.NodeConversationLegacy{}), false)
	// Refer to the shared public Run contract directly. Reflecting the entire
	// internal Run graph would include private transport types and fixed arrays.
	turn := obj(domain.Row{
		"id": id(), "conversationId": id(), "historyOrder": decimal(true), "kind": enum("run", "client_notice", "legacy"),
		"instruction": StringSchema(), "instructionSource": enum("submitted", "run_prompt", "legacy"),
		"creativeMode": enum("general", "screenwriter", "director"), "section": StringSchema(), "task": enum("original", "adaptation"),
		"createdAt": stamp, "runId": id(), "run": nullable(ref("RuntimeRunRead")), "notice": nullable(ref("RuntimeNodeConversationNotice")), "legacy": nullable(ref("RuntimeNodeConversationLegacy")),
	}, "id", "conversationId", "historyOrder", "kind", "instruction", "instructionSource", "createdAt")
	tp := turn["properties"].(domain.Row)
	tp["id"], tp["conversationId"], tp["runId"] = id(), id(), id()
	tp["historyOrder"], tp["kind"] = decimal(true), enum("run", "client_notice", "legacy")
	tp["historyOrder"].(domain.Row)["readOnly"] = true
	tp["instructionSource"] = enum("submitted", "run_prompt", "legacy")
	tp["run"], tp["notice"], tp["legacy"] = nullable(ref("RuntimeRunRead")), nullable(ref("RuntimeNodeConversationNotice")), nullable(ref("RuntimeNodeConversationLegacy"))
	schemas["RuntimeNodeConversationTurn"] = turn
	pageArray := func(name string) domain.Row { return domain.Row{"type": "array", "maxItems": 100, "items": ref(name)} }
	schemas["RuntimeNodeConversationPage"] = obj(domain.Row{"q": domain.Row{"type": "string", "maxLength": 200}, "archived": domain.Row{"type": "boolean"}, "conversations": pageArray("RuntimeNodeConversation"), "nextCursor": id(), "snapshotExpiresAt": stamp}, "q", "archived", "conversations", "snapshotExpiresAt")
	schemas["RuntimeNodeConversationDetail"] = obj(domain.Row{"conversation": ref("RuntimeNodeConversation"), "turns": pageArray("RuntimeNodeConversationTurn"), "olderCursor": id(), "snapshotExpiresAt": stamp}, "conversation", "turns", "snapshotExpiresAt")
	schemas["RuntimeNodeConversationResult"] = obj(domain.Row{"conversation": ref("RuntimeNodeConversation"), "turn": ref("RuntimeNodeConversationTurn"), "alreadyImported": boolSchema()}, "conversation")
	schemas["RuntimeNodeConversationTurnResult"] = obj(domain.Row{"turn": ref("RuntimeNodeConversationTurn")}, "turn")
	schemas["RuntimeNodeConversationCreate"] = obj(domain.Row{"id": id(), "projectId": id(), "branchId": id(), "targetObjectId": id()}, "id", "projectId", "branchId", "targetObjectId")
	schemas["RuntimeNodeConversationImport"] = obj(domain.Row{"projectId": id(), "branchId": id(), "targetObjectId": id(), "sourceEntityId": id(), "expectedSourceRevision": domain.Row{"type": "integer", "format": "int64", "minimum": 1}, "legacyTopicId": domain.Row{"type": "string", "minLength": 1, "maxLength": 200}}, "projectId", "branchId", "targetObjectId", "sourceEntityId", "expectedSourceRevision", "legacyTopicId")
	schemas["RuntimeNodeConversationSaveNotice"] = obj(domain.Row{"id": id(), "baseHead": decimal(false), "instruction": domain.Row{"type": "string", "minLength": 1, "maxLength": 4000}, "creativeMode": enum("general", "screenwriter", "director"), "section": StringSchema(), "task": enum("original", "adaptation"), "notice": ref("RuntimeNodeConversationNotice")}, "id", "baseHead", "instruction", "creativeMode", "notice")
	schemas["RuntimeNodeConversationSelection"] = obj(domain.Row{"threadId": id(), "baseHead": decimal(false), "instruction": domain.Row{"type": "string", "minLength": 1, "maxLength": 4000}, "creativeMode": enum("general", "screenwriter", "director"), "section": domain.Row{"type": "string", "maxLength": 120}, "task": enum("original", "adaptation")}, "threadId", "baseHead", "instruction", "creativeMode")
	if request, ok := schemas["RuntimeCreateRun"].(domain.Row); ok {
		request["properties"].(domain.Row)["nodeConversation"] = nullable(ref("RuntimeNodeConversationSelection"))
	}
	// Both legacy and current Run schema builders reflect these types. Keep
	// their nested selection/binding constraints consistent across projections.
	for name, raw := range schemas {
		value, ok := raw.(domain.Row)
		if !ok {
			continue
		}
		fields, ok := value["properties"].(domain.Row)
		if !ok {
			continue
		}
		if strings.HasSuffix(name, "NodeConversationSelection") {
			value["description"] = "Private transcript binding only; grants no tools or execution. Generic script requests retain their fixed script compiler contract. The existing poster planner may bind section=poster, creativeMode=general with no task; the server compares the original compiled instruction, selected card/project and the bounded current-thread context before accepting the original Run. Other generic Runs cannot self-label as node conversations."
			fields["threadId"], fields["baseHead"] = id(), decimal(false)
			fields["instruction"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 4000}
			fields["creativeMode"], fields["task"] = enum("general", "screenwriter", "director"), enum("original", "adaptation")
			value["required"] = []string{"threadId", "baseHead", "instruction", "creativeMode"}
		}
		if strings.HasSuffix(name, "NodeConversationBinding") {
			fields["threadId"], fields["turnId"], fields["baseHead"], fields["historyOrder"] = id(), id(), decimal(false), decimal(true)
			value["readOnly"] = true
		}
	}
	content := func(name string) domain.Row { return domain.Row{"application/json": domain.Row{"schema": ref(name)}} }
	op := func(summary, output, request, status string) domain.Row {
		responses := domain.Row{status: domain.Row{"description": "Original private transcript projection; no execution is started by history reads.", "content": content(output)}}
		for code, description := range map[string]string{"400": "Strict JSON, scope, query, cursor or input validation failed; preserve already loaded history.", "401": "Current verified identity required.", "403": "Current authority revoked; discard private projections and pending reads.", "404": "Original visible scope or private record not found. Absence does not prove a Run was never accepted.", "409": "Head, source revision or idempotency conflict; preserve the original request identity."} {
			responses[code] = domain.Row{"description": description, "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RuntimeCoreHarnessError"), ref("Error")}}}}}
		}
		value := domain.Row{"summary": summary, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}, "responses": responses,
			"description": "Current original author, workspace and project/branch read authority are rechecked, including after hydration. Node deletion keeps authorized history readable but does not grant a new target or execution. Cookie writes require CSRF; authoring still uses original role/project/branch/target gates. A visible old quote, proposal or receipt is never a fresh approval."}
		if request != "" {
			value["requestBody"] = domain.Row{"required": true, "content": content(request)}
		}
		return value
	}
	param := func(name, location string, required bool, schema domain.Row) domain.Row {
		return domain.Row{"name": name, "in": location, "required": required, "schema": schema}
	}
	pageParams := func(limit int) []domain.Row {
		return []domain.Row{param("limit", "query", false, domain.Row{"type": "integer", "minimum": 1, "maximum": 100, "default": limit}), param("cursor", "query", false, id())}
	}
	list := op("Page this author's node conversations in the exact project and branch", "RuntimeNodeConversationPage", "", "200")
	list["parameters"] = append([]domain.Row{param("projectId", "query", true, id()), param("branchId", "query", true, id()), param("targetObjectId", "query", false, id())}, pageParams(30)...)
	list["parameters"] = append(list["parameters"].([]domain.Row), param("q", "query", false, domain.Row{"type": "string", "maxLength": 200}))
	list["parameters"] = append(list["parameters"].([]domain.Row), param("archived", "query", false, domain.Row{"type": "boolean", "default": false, "description": "Explicit active/archived private list; every cursor binds this filter. Old snapshot identities remain fixed when a topic moves; refresh selects the current membership."}))
	list["description"] = list["description"].(string) + " Optional q is trimmed valid Unicode (max 200 code points, no NUL), literal case-insensitive substring search of visible titles, submitted instructions, notices, legacy message text and succeeded JSON.reply only; never raw prompts or hidden JSON fields. Percent and underscore are literal. Empty q retains ordinary pagination. Every cursor binds q and the complete original scope. Nonempty no-cursor searches freeze a new matching identity set so saved reply changes are visible; subsequent pages preserve that set. Every page rechecks current access. Duplicate/unknown parameters fail. The normalized q is echoed; timeout is an explicit 503, not zero results."
	list["responses"].(domain.Row)["503"] = domain.Row{"description": "HISTORY_SEARCH_UNAVAILABLE; preserve the prior list, selected conversation, draft and original operation identities.", "content": content("RuntimeCoreHarnessError")}
	create := op("Explicitly create a private node topic without starting a Run", "RuntimeNodeConversationResult", "RuntimeNodeConversationCreate", "201")
	create["description"] = create["description"].(string) + " Same explicit identity and scope returns the original metadata with 201; it does not start an execution."
	paths["/runtime/node-conversations"] = domain.Row{"get": list, "post": create}
	detail := op("Page full accepted node turns and current original Run receipts", "RuntimeNodeConversationDetail", "", "200")
	detail["parameters"] = append([]domain.Row{param("threadID", "path", true, id())}, pageParams(50)...)
	detail["description"] = detail["description"].(string) + " A fixed per-thread head and indexed historyOrder bound the page; olderCursor reads preceding turns. Returned history is not automatically sent to a model. Client notices and legacy partial records retain their distinct provenance."
	paths["/runtime/node-conversations/{threadID}"] = domain.Row{"get": detail}
	exact := op("Read the original node turn associated with a retained Run identity", "RuntimeNodeConversationTurnResult", "", "200")
	exact["parameters"] = []domain.Row{param("threadID", "path", true, id()), param("runID", "path", true, id())}
	paths["/runtime/node-conversations/{threadID}/turns/by-run/{runID}"] = domain.Row{"get": exact}
	turnRead := op("Read one original saved node turn by its stable identity, including a local notice", "RuntimeNodeConversationTurnResult", "", "200")
	turnRead["parameters"] = []domain.Row{param("threadID", "path", true, id()), param("turnID", "path", true, id())}
	paths["/runtime/node-conversations/{threadID}/turns/{turnID}"] = domain.Row{"get": turnRead}
	notice := op("Save a full local rule notice with its instruction and explicit client provenance", "RuntimeNodeConversationResult", "RuntimeNodeConversationSaveNotice", "201")
	notice["parameters"] = []domain.Row{param("threadID", "path", true, id())}
	notice["description"] = notice["description"].(string) + " kind=client_notice has no model Run. The same id and digest replays its saved record before a stale baseHead can reject it; changed content with the same id conflicts."
	paths["/runtime/node-conversations/{threadID}/notices"] = domain.Row{"post": notice}
	importLegacy := op("Explicitly preserve one real server-side legacy topic and its known coverage gap", "RuntimeNodeConversationResult", "RuntimeNodeConversationImport", "201")
	importLegacy["description"] = importLegacy["description"].(string) + " Reads the exact authorized story entity and revision server-side. Clients cannot upload old messages, claim an author or infer a Run from matching text. Repeated source/topic imports return the same private thread. Already discarded legacy text cannot be reconstructed."
	paths["/runtime/node-conversations/import-legacy"] = domain.Row{"post": importLegacy}
	request := obj(domain.Row{"operationId": id(), "projectId": id(), "branchId": id(), "targetObjectId": id(), "expectedMetadataRevision": decimal(true), "archived": domain.Row{"type": "boolean"}}, "operationId", "projectId", "branchId", "targetObjectId", "expectedMetadataRevision", "archived")
	schemas["RuntimeNodeConversationArchiveRequest"] = request
	schemas["RuntimeNodeConversationArchiveReceipt"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "workspaceId": id(), "actorId": id(), "threadId": id(), "request": ref("RuntimeNodeConversationArchiveRequest"), "requestDigest": domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}, "state": enum("applied", "conflict"), "metadataRevision": decimal(true), "archived": domain.Row{"type": "boolean"}, "recordedAt": stamp}, "schemaVersion", "workspaceId", "actorId", "threadId", "request", "requestDigest", "state", "metadataRevision", "archived", "recordedAt")
	archive := op("Explicitly archive or restore this author's private node topic metadata", "RuntimeNodeConversationArchiveReceipt", "RuntimeNodeConversationArchiveRequest", "200")
	archive["security"] = []domain.Row{{"sessionCookie": []string{}}}
	archive["responses"].(domain.Row)["503"] = domain.Row{"description": "RUNTIME_UNAVAILABLE; the original operation remains uncertain. Query its original identity; never resubmit or replace it.", "content": content("RuntimeCoreHarnessError")}
	archive["parameters"] = []domain.Row{param("threadID", "path", true, id())}
	archive["description"] = "Cookie-only and CSRF-protected. Current original author/workspace/project/branch read authority is locked on the caller transaction; a deleted target or read-only project still permits private organization. No message, Run, unknown ID, source object or draft is deleted or resubmitted. Metadata CAS is independent of turn/head CAS; applied and CAS-refused original operations are durable. Identical operation ID/body returns its historical receipt before current CAS; changed body conflicts. Archive prevents new sends until explicit restore, but accepted Run replay and completion remain valid. Query the original operation after an uncertain response; never infer absence from GET404 or change ID."
	paths["/runtime/node-conversations/{threadID}/archive-operations"] = domain.Row{"post": archive}
	readArchive := op("Query only the original archive operation metadata without changing topic state", "RuntimeNodeConversationArchiveReceipt", "", "200")
	readArchive["security"] = []domain.Row{{"sessionCookie": []string{}}}
	readArchive["responses"].(domain.Row)["503"] = domain.Row{"description": "RUNTIME_UNAVAILABLE; retain the original operation identity. This response is not proof that the operation was absent or unapplied.", "content": content("RuntimeCoreHarnessError")}
	readArchive["parameters"] = []domain.Row{param("threadID", "path", true, id()), param("operationID", "path", true, id())}
	readArchive["description"] = "Cookie-only current author/workspace and fresh project/branch read permission; private,no-store. Returns the exact original scope, metadata request, digest and applied/conflict observation, never titles, messages, prompts or drafts. Current metadata must be read separately. No operation or business state is written; original auth-session renewal remains allowed."
	paths["/runtime/node-conversations/{threadID}/archive-operations/{operationID}"] = domain.Row{"get": readArchive}
}
