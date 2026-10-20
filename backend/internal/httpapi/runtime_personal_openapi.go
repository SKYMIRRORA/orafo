package httpapi

import "orafo/internal/domain"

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
	schemas["RuntimePersonalConversation"] = obj(domain.Row{"id": id(), "title": domain.Row{"type": "string", "maxLength": 100}, "revision": revision, "createdAt": stamp, "updatedAt": stamp}, "id", "title", "revision", "createdAt", "updatedAt")
	schemas["RuntimePersonalCreateConversation"] = obj(domain.Row{"id": id(), "title": domain.Row{"anyOf": []domain.Row{{"type": "string", "const": ""}, text(100)}, "description": "Empty or omitted defaults to 新对话; otherwise trimmed content must be nonblank, valid UTF-8 and contain no NUL."}}, "id")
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
	schemas["RuntimePersonalTurn"] = obj(domain.Row{"id": id(), "text": StringSchema(), "run": ref("RuntimeRunRead"), "createdAt": stamp, "proposals": arr(ref("RuntimePersonalProposal"))}, "id", "text", "run", "createdAt", "proposals")
	schemas["RuntimePersonalConversationList"] = obj(domain.Row{"conversations": domain.Row{"type": "array", "maxItems": 100, "items": ref("RuntimePersonalConversation")}}, "conversations")
	schemas["RuntimePersonalConversationResult"] = obj(domain.Row{"conversation": ref("RuntimePersonalConversation")}, "conversation")
	schemas["RuntimePersonalConversationDetail"] = obj(domain.Row{"conversation": ref("RuntimePersonalConversation"), "turns": domain.Row{"type": "array", "maxItems": 100, "items": ref("RuntimePersonalTurn")}}, "conversation", "turns")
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
	paths["/runtime/personal/conversations"] = domain.Row{
		"get":  operation("List own latest 100 private conversations ordered by updatedAt then id", "RuntimePersonalConversationList", "", "200", nil),
		"post": create,
	}
	paths["/runtime/personal/conversations/{conversationID}"] = domain.Row{"get": operation("Read a private conversation and latest 100 turns in chronological order with actual Runs and image proposal delivery projections", "RuntimePersonalConversationDetail", "", "200", nil, "conversationID")}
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
