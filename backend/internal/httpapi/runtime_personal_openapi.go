package httpapi

import (
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

// The private conversation runtime has its own request and projection shapes.
// It intentionally does not redefine the /personal-agent profile/memory API.
func registerRuntimePersonalOpenAPI(paths, schemas domain.Row) {
	id := func() domain.Row {
		return domain.Row{"type": "string", "format": "uuid", "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$", "not": domain.Row{"const": "00000000-0000-0000-0000-000000000000"}}
	}
	revision := domain.Row{"type": "integer", "format": "int64", "minimum": 1}
	stamp := domain.Row{"type": "string", "format": "date-time"}
	optionalID := func() domain.Row { return domain.Row{"anyOf": []domain.Row{{"type": "string", "const": ""}, id()}} }
	text := func(max int) domain.Row {
		return domain.Row{"type": "string", "minLength": 1, "maxLength": max, "pattern": "[^\\s]", "not": domain.Row{"pattern": "\\u0000"}}
	}
	personas := []string{}
	for _, member := range creativeteam.Catalog().Personas {
		if member.Available && member.Definition.RoleID != nil {
			personas = append(personas, member.PersonaID)
		}
	}
	persona := domain.Row{"type": "string", "enum": personas, "description": "Exact built-in member identity. Requires current server developer grant; omitted means the original personal assistant."}
	schemas["RuntimePersonalConversation"] = obj(domain.Row{"id": id(), "title": domain.Row{"type": "string", "maxLength": 100}, "revision": revision, "createdAt": stamp, "updatedAt": stamp}, "id", "title", "revision", "createdAt", "updatedAt")
	schemas["RuntimePersonalConversation"].(domain.Row)["properties"].(domain.Row)["personaId"] = persona
	schemas["RuntimePersonalCreateConversation"] = obj(domain.Row{"id": id(), "title": domain.Row{"anyOf": []domain.Row{{"type": "string", "const": ""}, text(100)}, "description": "Empty or omitted defaults to 新对话; otherwise trimmed content must be nonblank, valid UTF-8 and contain no NUL."}}, "id")
	schemas["RuntimePersonalCreateConversation"].(domain.Row)["properties"].(domain.Row)["personaId"] = persona
	schemas["RuntimePersonalMessageRequest"] = obj(domain.Row{
		"id": id(), "runId": id(), "text": text(4000),
		"projectId": optionalID(), "branchId": optionalID(), "targetObjectId": optionalID(), "useMemories": domain.Row{"type": "boolean", "default": true},
	}, "id", "runId", "text")
	scopeChecks := []domain.Row{}
	for _, key := range []string{"branchId", "targetObjectId"} {
		scopeChecks = append(scopeChecks, domain.Row{
			"if":   domain.Row{"required": []string{key}, "properties": domain.Row{key: domain.Row{"type": "string", "minLength": 1}}},
			"then": domain.Row{"required": []string{"projectId"}, "properties": domain.Row{"projectId": id()}},
		})
	}
	schemas["RuntimePersonalMessageRequest"].(domain.Row)["allOf"] = scopeChecks
	schemas["RuntimePersonalProposalDecision"] = obj(domain.Row{"messageId": id(), "expectedRevision": revision, "quoteToken": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$", "description": "Required for a new confirmation and must equal the original stored proposal quoteToken. Omitted only for rejection or recovery of a legacy already-confirmed receipt; legacy unquoted pending proposals cannot be confirmed."}}, "messageId", "expectedRevision")
	schemas["RuntimePersonalProposal"] = obj(domain.Row{
		"targetTitle": StringSchema(), "id": id(), "revision": revision, "runId": id(), "kind": domain.Row{"type": "string", "const": "image"},
		"projectId": id(), "branchId": id(), "targetObjectId": id(), "targetRevision": revision, "prompt": StringSchema(), "size": StringSchema(),
		"model": StringSchema(), "count": domain.Row{"type": "integer", "const": 1}, "quote": ref("BillingQuote"), "quoteToken": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"},
		"state": domain.Row{"type": "string", "enum": []string{"pending", "confirmed", "rejected"}}, "childRunId": id(),
		"deliveryState": domain.Row{"type": "string", "enum": []string{"waiting_approval", "rejected", "unknown", "candidate_ready", "failed", "cancelled", "producing"}},
		"childRun":      ref("RuntimeRunRead"), "artifactRefs": arr(StringSchema()), "createdAt": stamp,
	}, "targetTitle", "id", "revision", "runId", "kind", "projectId", "branchId", "targetObjectId", "targetRevision", "prompt", "size", "state", "childRunId", "deliveryState", "artifactRefs", "createdAt")
	schemas["RuntimePersonalTurn"] = obj(domain.Row{"id": id(), "text": StringSchema(), "run": ref("RuntimeRunRead"), "createdAt": stamp, "historyOrder": domain.Row{"type": "string", "pattern": "^[1-9][0-9]*$", "readOnly": true, "description": "Immutable server-assigned order within this private conversation, encoded as a decimal string to preserve values beyond JavaScript safe integers. Never a global activity counter or client input."}, "proposals": arr(ref("RuntimePersonalProposal"))}, "id", "text", "run", "createdAt", "proposals")
	schemas["RuntimePersonalConversationList"] = obj(domain.Row{"q": domain.Row{"type": "string", "maxLength": 200}, "conversations": domain.Row{"type": "array", "maxItems": 100, "items": ref("RuntimePersonalConversation")}, "nextCursor": id(), "snapshotExpiresAt": stamp, "unavailableCount": domain.Row{"type": "integer", "minimum": 0}}, "q", "conversations", "snapshotExpiresAt")
	listProps := schemas["RuntimePersonalConversationList"].(domain.Row)["properties"].(domain.Row)
	listProps["personaId"] = persona
	listProps["memberConversationsVersion"] = domain.Row{"type": "integer", "const": 1, "description": "Required together with matching personaId in a member-filtered response, including empty lists. Clients must verify this capability before member POSTs."}
	schemas["RuntimePersonalConversationResult"] = obj(domain.Row{"conversation": ref("RuntimePersonalConversation")}, "conversation")
	schemas["RuntimePersonalConversationDetail"] = obj(domain.Row{"conversation": ref("RuntimePersonalConversation"), "turns": domain.Row{"type": "array", "maxItems": 100, "items": ref("RuntimePersonalTurn")}, "olderCursor": id(), "snapshotExpiresAt": stamp, "unavailableCount": domain.Row{"type": "integer", "minimum": 0}}, "conversation", "turns", "snapshotExpiresAt")
	schemas["RuntimePersonalTurnResult"] = obj(domain.Row{"turn": ref("RuntimePersonalTurn")}, "turn")
	schemas["RuntimePersonalProposalResult"] = obj(domain.Row{"proposal": ref("RuntimePersonalProposal")}, "proposal")
	schemas["RuntimePersonalError"] = obj(domain.Row{"error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}, "error")
	content := func(schema string) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": ref(schema)}}
	}
	operation := func(summary, output, input, status string, example domain.Row, params ...string) domain.Row {
		op := domain.Row{"summary": summary, "description": "Current workspace and current user private; identity comes from authenticated session/bearer and cannot be supplied in JSON. Reads require live membership; mutations require owner/editor role. Cookie mutations require X-CSRF-Token. Strict JSON is bounded to 64 KiB and rejects unknown/duplicate fields and multiple values. Runtime Run remains the sole execution state machine; clients do not author execution facts.", "responses": domain.Row{
			status: domain.Row{"description": "Owner-private current projection", "content": content(output)},
			"400":  domain.Row{"description": "PERSONAL_INPUT_INVALID/PERSONAL_SCOPE_INVALID or runtime validation failure", "content": content("RuntimePersonalError")},
			"401":  domain.Row{"description": "Authentication required; outer API errors may include requestId", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RuntimePersonalError"), ref("Error")}}}}},
			"403":  domain.Row{"description": "AUTH_REVOKED or cookie CSRF rejected; outer API errors may include requestId", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RuntimePersonalError"), ref("Error")}}}}},
			"404":  domain.Row{"description": "NOT_FOUND, or resource belongs to another actor/workspace", "content": content("RuntimePersonalError")},
			"409":  domain.Row{"description": "IDEMPOTENCY_CONFLICT, PERSONAL_CONVERSATION_BUSY, PERSONAL_PROPOSAL_CONFLICT, PERSONAL_TARGET_CONFLICT or CAPABILITY_UNAVAILABLE; re-read original identity, do not resubmit a replacement", "content": content("RuntimePersonalError")},
		}}
		if len(params) > 0 {
			parameters := []domain.Row{}
			for _, name := range params {
				parameters = append(parameters, domain.Row{"in": "path", "name": name, "required": true, "schema": id()})
			}
			op["parameters"] = parameters
		}
		if input != "" {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(input), "example": example}}}
		}
		return op
	}
	create := operation("Create a private conversation with a stable caller-supplied identity; does not create a Run", "RuntimePersonalConversationResult", "RuntimePersonalCreateConversation", "201", domain.Row{"id": "11111111-1111-4111-8111-111111111111", "title": "创作讨论"})
	create["responses"].(domain.Row)["200"] = domain.Row{"description": "Same id and title replay the existing private conversation", "content": content("RuntimePersonalConversationResult")}
	historyRead := func(summary, output string, defaultLimit int, params ...string) domain.Row {
		op := operation(summary, output, "", "200", nil, params...)
		parameters, _ := op["parameters"].([]domain.Row)
		op["parameters"] = append(parameters,
			domain.Row{"in": "query", "name": "limit", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 100, "default": defaultLimit}},
			domain.Row{"in": "query", "name": "cursor", "schema": id(), "description": "Opaque server bookmark for this actor/workspace/list or conversation; omit to start a fresh frozen identity snapshot."})
		op["description"] = op["description"].(string) + " A private 15-minute snapshot freezes list identities or an immutable per-conversation turn high-water mark. Each page rechecks current membership and hydrates original current Runs/proposals. Returned pages are not a new model context or execution. List order is updatedAt descending then id ascending; turns use historyOrder within their conversation, with olderCursor for the preceding page. createdAt remains display metadata and may differ from acceptance order. No cursor means a fresh read; expired snapshots fail explicitly without deleting history. Repeated or unknown query parameters are rejected. unavailableCount contains no restricted source identity."
		op["responses"].(domain.Row)["400"] = domain.Row{"description": "PERSONAL_HISTORY_PAGE_INVALID, PERSONAL_HISTORY_CURSOR_INVALID or PERSONAL_HISTORY_CURSOR_EXPIRED; preserve loaded history and restart reading without a cursor.", "content": content("RuntimePersonalError")}
		return op
	}
	list := historyRead("Page all own private conversations in frozen history order", "RuntimePersonalConversationList", 30)
	list["parameters"] = append(list["parameters"].([]domain.Row), domain.Row{"in": "query", "name": "q", "schema": domain.Row{"type": "string", "maxLength": 200}})
	list["parameters"] = append(list["parameters"].([]domain.Row), domain.Row{"in": "query", "name": "personaId", "schema": persona})
	list["description"] = list["description"].(string) + " Member personaId is immutable, exact, and part of cursor identity. Ordinary lists exclude all member chats. Member replies echo personaId/memberConversationsVersion=1 even when empty; verify before writes. Member messages disable personal memories and freeze the exact active role definition and bounded conversationPolicy; production remains separately approved."
	list["description"] = list["description"].(string) + " Optional q is trimmed Unicode, max 200 code points, no NUL, and matches literal case-insensitive visible title/user text/stored reply substrings. Percent/underscore are literal. Only original-author workspace records and the same private Run bindings may contribute text; prompt/goal/source files are excluded. q is echoed and bound to every cursor. Nonempty no-cursor searches create a new frozen match set; empty q keeps the prior list behavior. A timeout returns 503, preserving previous results and current input."
	list["responses"].(domain.Row)["503"] = domain.Row{"description": "HISTORY_SEARCH_UNAVAILABLE; retain prior list/current conversation/drafts and retry without replacing an original Run.", "content": content("RuntimePersonalError")}
	paths["/runtime/personal/conversations"] = domain.Row{
		"get":  list,
		"post": create,
	}
	paths["/runtime/personal/conversations/{conversationID}"] = domain.Row{"get": historyRead("Page original private turns with current Run and image proposal projections", "RuntimePersonalConversationDetail", 50, "conversationID")}
	for _, pointer := range []struct{ path, parameter string }{{"{turnID}", "turnID"}, {"by-run/{runID}", "runID"}} {
		op := operation("Read one original private turn outside the loaded history page", "RuntimePersonalTurnResult", "", "200", nil, "conversationID", pointer.parameter)
		op["description"] = op["description"].(string) + " Resolves only a turn belonging to this exact private conversation. The by-run form accepts its original parent Run or a child Run reserved by that turn's original proposal. This is a read-only recovery lookup: missing or inaccessible data does not prove that a submission was never accepted and must not cause automatic replacement or confirmation. Query parameters are rejected."
		paths["/runtime/personal/conversations/{conversationID}/turns/"+pointer.path] = domain.Row{"get": op}
	}
	message := operation("Admit one durable discussion Run with original message/run IDs; no project is required", "RuntimePersonalTurnResult", "RuntimePersonalMessageRequest", "202", domain.Row{"id": "22222222-2222-4222-8222-222222222222", "runId": "33333333-3333-4333-8333-333333333333", "text": "帮我讨论一下故事方向", "useMemories": true}, "conversationID")
	message["description"] = message["description"].(string) + " Same id and identical request replays the original Run; changed content is a conflict. A conversation allows one nonterminal Run. Optional project scope must resolve in this workspace; branch/target require projectId. If no branch is supplied the current project branch is frozen. useMemories defaults true. The personal discussion cannot directly generate images: image proposals require separate explicit confirmation."
	paths["/runtime/personal/conversations/{conversationID}/messages"] = domain.Row{"post": message}
	for _, decision := range []string{"confirm", "reject"} {
		example := domain.Row{"messageId": "44444444-4444-4444-8444-444444444444", "expectedRevision": 1}
		if decision == "confirm" {
			example["quoteToken"] = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		}
		op := operation("Record explicit "+decision+" of one original image proposal using revision CAS and stable messageId", "RuntimePersonalProposalResult", "RuntimePersonalProposalDecision", "200", example, "conversationID", "proposalID")
		op["description"] = op["description"].(string) + " Same messageId/proposal/kind/revision and approved quoteToken is idempotent. A new confirm explicitly binds the persisted model/count/size/credits/pricelist/quoteToken; missing or changed quotes are rejected before creating a child. Requires succeeded parent, unchanged target/Brief and provider configuration, then atomically admits the exact child image Run. The worker checks the actual request against the approved quote before usage or credit reservation. Already-confirmed legacy receipts recover only their original child; unquoted legacy pending proposals require a new explicitly reviewed proposal. reject creates no child or cost. Confirmation does not adopt a candidate; childRun and artifactRefs report observed delivery, never inferred success. Cancellation of an admitted child uses its original Run controls."
		paths["/runtime/personal/conversations/{conversationID}/proposals/{proposalID}/"+decision] = domain.Row{"post": op}
	}
}
