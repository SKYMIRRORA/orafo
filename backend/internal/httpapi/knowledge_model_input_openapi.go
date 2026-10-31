package httpapi

import "orafo/internal/domain"

func registerKnowledgeModelInputOpenAPI(paths, schemas domain.Row) {
	id, stamp := UUIDSchema(), domain.Row{"type": "string", "format": "date-time"}
	schemas["KnowledgeModelInputPermission"] = obj(domain.Row{
		"status": rwfEnum("allowed", "revoked", "unknown"), "revision": rwfInt(1, 9007199254740991),
		"basis": rwfNonblank(1000), "validUntil": stamp, "grantedBy": id, "grantedAt": stamp, "sourceDigest": rwfHash(),
	}, "status", "revision")
	schemas["KnowledgeModelInputPermission"].(domain.Row)["description"] = "Optional metadata on the sole original KnowledgeMeme document. Missing permission means unknown with CAS revision zero, never allowed. Verified status is human source review, not model-input permission. SourceDigest identifies canonical curated KnowledgeMemeInput, not the current remote webpage. Allowed permissions require a current source digest, explicit basis, grant actor/time and future expiry no later than the source expiry."
	schemas["KnowledgeModelInputPermission"].(domain.Row)["allOf"] = []domain.Row{{"if": domain.Row{"properties": domain.Row{"status": domain.Row{"const": "allowed"}}, "required": []string{"status"}}, "then": domain.Row{"required": []string{"basis", "validUntil", "grantedBy", "grantedAt", "sourceDigest"}}}}
	grant := obj(domain.Row{"commandId": id, "action": domain.Row{"type": "string", "const": "grant"}, "expectedRevision": rwfInt(1, 9007199254740991), "expectedPermissionRevision": rwfInt(0, 9007199254740991), "basis": rwfNonblank(1000), "validUntil": stamp}, "commandId", "action", "expectedRevision", "expectedPermissionRevision", "basis", "validUntil")
	withdraw := obj(domain.Row{"commandId": id, "action": domain.Row{"type": "string", "const": "withdraw"}, "expectedRevision": rwfInt(1, 9007199254740991), "expectedPermissionRevision": rwfInt(0, 9007199254740991)}, "commandId", "action", "expectedRevision", "expectedPermissionRevision")
	schemas["KnowledgeModelInputCommandRequest"] = domain.Row{"oneOf": []domain.Row{grant, withdraw}, "description": "Explicit current owner/editor command. Both original card revision and independent permission revision use CAS. Grant requires verified, unexpired source and validUntil after now and no later than ExpiresAt. Withdraw forbids basis and validUntil. Every successful new command increments both revisions by one; exact original-ID replay returns the original metadata receipt. A changed actor, source or intent under that ID conflicts. No source fetch, model dispatch, fee approval or adoption."}
	schemas["KnowledgeModelInputCommandReceipt"] = obj(domain.Row{"commandId": id, "knowledgeId": id, "action": rwfEnum("grant", "withdraw"), "sourceRevision": rwfInt(2, 9007199254740991), "permissionRevision": rwfInt(1, 9007199254740991), "status": rwfEnum("allowed", "revoked"), "sourceDigest": rwfHash(), "createdAt": stamp}, "commandId", "knowledgeId", "action", "sourceRevision", "permissionRevision", "status", "sourceDigest", "createdAt")
	schemas["KnowledgeModelInputCommandReceipt"].(domain.Row)["description"] = "Body-free historical original command result. Does not imply the permission is still current; read the original card again for current state. Does not contain source content or permission basis."
	operation := func(summary, description string, post bool) domain.Row {
		responses := domain.Row{"200": domain.Row{"description": "Original metadata receipt; Cache-Control: private, no-store.", "content": domain.Row{"application/json": domain.Row{"schema": ref("KnowledgeModelInputCommandReceipt")}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "503"} {
			desc := "Invalid command, current membership, original scope, CAS or unavailable original receipt. A missing/lost response is not permission to replace or resubmit an unknown command."
			if status == "400" && post {
				desc = "Error.code invalid_argument (bad command shape) or knowledge_unavailable (grant ingest: BuildKnowledgeRetrieveChunks failed, e.g. empty searchable body). Grant never fake-succeeds as durable index ingest. See x-orafo-knowledge-error-codes."
			}
			responses[status] = domain.Row{"description": desc, "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}
		}
		o := domain.Row{"summary": summary, "description": description, "responses": responses, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}}
		parameters := []domain.Row{{"name": "id", "in": "path", "required": true, "schema": id}}
		if post {
			o["x-orafo-request-body-max-bytes"] = 64 << 10
			o["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("KnowledgeModelInputCommandRequest")}}}
			o["x-orafo-knowledge-error-codes"] = knowledgeTrackAErrorCodeTable()
		} else {
			parameters = append(parameters, domain.Row{"name": "commandId", "in": "path", "required": true, "schema": id})
		}
		o["parameters"] = parameters
		return o
	}
	grantDesc := "Current workspace owner/editor and original command actor only; role is reread server-side. Grant side-effect (Track A ingest): upserts durable keyword/tsvector knowledge_retrieve_chunks for the card when Build succeeds. If empty searchable body / unindexable, grant returns knowledge_unavailable (HTTP 400) and never fake-succeeds ingest or invents chunks. Withdraw deletes durable retrieve chunks for the id. Source edits/review/status changes and withdrawals invalidate fixed consumers. No embeddings/cloud vectors; no dedicated chunk-status API (chunk presence is implied by successful grant + retrieve corpus). Responses are not cacheable."
	getDesc := "Current workspace owner/editor and original command actor only. Recover body-free original command metadata without replaying mutation. Does not report live chunk/index status; read the meme + retrieve for current indexability."
	paths["/knowledge/memes/{id}/model-input/commands"] = domain.Row{"post": operation("Grant/withdraw model-input (grant also builds durable keyword retrieve index)", grantDesc, true)}
	paths["/knowledge/memes/{id}/model-input/commands/{commandId}"] = domain.Row{"get": operation("Recover the original permission command metadata without replaying its mutation", getDesc, false)}
}
