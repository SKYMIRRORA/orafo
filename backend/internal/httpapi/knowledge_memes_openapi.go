package httpapi

import "orafo/internal/domain"

func registerKnowledgeMemesOpenAPI(paths, schemas domain.Row) {
	text := func(max int) domain.Row { return domain.Row{"type": "string", "maxLength": max} }
	stamp := domain.Row{"type": "string", "format": "date-time"}
	list := func(item domain.Row, max int) domain.Row {
		return domain.Row{"type": "array", "items": item, "maxItems": max}
	}
	strings := list(text(500), 16)
	sourceProperties := domain.Row{"title": text(200), "url": domain.Row{"type": "string", "format": "uri", "maxLength": 2048}, "publishedAt": stamp, "checkedAt": stamp}
	schemas["MemeSource"] = obj(sourceProperties, "title", "url")
	inputSource := domain.Row{"title": text(200), "url": domain.Row{"type": "string", "format": "uri", "maxLength": 2048}, "publishedAt": stamp}
	schemas["MemeSourceInput"] = obj(inputSource, "title", "url")
	properties := domain.Row{"id": UUIDSchema(), "title": text(120), "summary": text(2000), "observedAt": stamp, "expiresAt": stamp, "tags": strings, "mechanism": text(1000), "characters": strings, "uses": strings, "pitfalls": strings, "sources": list(ref("MemeSourceInput"), 8)}
	schemas["KnowledgeMemeInput"] = obj(properties, "id", "title", "observedAt", "expiresAt", "sources")
	output := domain.Row{}
	for key, value := range properties {
		output[key] = value
	}
	output["sources"] = list(ref("MemeSource"), 8)
	output["status"] = domain.Row{"type": "string", "enum": []string{"candidate", "verified", "expired", "archived"}}
	output["verifiedAt"] = stamp
	output["lastObservedAt"] = stamp
	output["revision"] = domain.Row{"type": "integer", "minimum": 1}
	output["modelInputPermission"] = ref("KnowledgeModelInputPermission")
	schemas["KnowledgeMeme"] = obj(output, "id", "title", "summary", "observedAt", "expiresAt", "tags", "mechanism", "characters", "uses", "pitfalls", "sources", "status", "revision")
	schemas["MemeFeedStatus"] = obj(domain.Row{"id": text(80), "title": text(200), "url": text(2048), "enabled": boolSchema(), "intervalMinutes": domain.Row{"type": "integer", "const": 30}, "lastAttemptAt": stamp, "lastSuccessAt": stamp, "lastError": text(500), "itemCount": domain.Row{"type": "integer", "minimum": 0}, "sourceUpdatedAt": stamp, "freshness": domain.Row{"type": "string", "enum": []string{"current", "observed_only", "stale", "unavailable"}}}, "id", "title", "url", "enabled", "intervalMinutes", "itemCount", "freshness")
	schemas["MemeRefreshStatus"] = obj(domain.Row{"state": domain.Row{"type": "string", "enum": []string{"idle", "running", "failed", "completed"}}, "lastAttemptAt": stamp, "lastSuccessAt": stamp, "message": text(500)}, "state", "message")
	schemas["MemeAutomation"] = obj(domain.Row{"enabled": boolSchema(), "intervalMinutes": domain.Row{"type": "integer", "const": 30}, "nextRefreshAt": stamp}, "enabled", "intervalMinutes")
	schemas["KnowledgeMemes"] = obj(domain.Row{"items": list(ref("KnowledgeMeme"), 500), "updatedAt": stamp, "refresh": ref("MemeRefreshStatus"), "automation": ref("MemeAutomation"), "sources": list(ref("MemeFeedStatus"), 2), "truncated": boolSchema(), "nextCursor": text(2048), "pageSize": domain.Row{"type": "integer", "minimum": 1, "maximum": 500}}, "items", "updatedAt", "refresh", "automation", "sources", "truncated")
	schemas["PatchKnowledgeMeme"] = obj(domain.Row{
		"expectedRevision": domain.Row{"type": "integer", "minimum": 1},
		"status":           domain.Row{"type": "string", "enum": []string{"candidate", "verified", "archived"}, "description": "status=archived is soft archive: row retained, model_input cleared, durable retrieve chunks deleted in the same tx. NOT hard-delete. Archived docs are excluded from retrieve corpus and must not pretend to be live indexed content."},
		"content":          ref("KnowledgeMemeInput"),
	}, "expectedRevision", "status")
	schemas["PatchKnowledgeMeme"].(domain.Row)["description"] = "Revision CAS patch for curated knowledge memes. Soft archive = status archived (preserve row; clear permission; drop retrieve index). Hard DELETE is not implemented."

	schemas["SetMemeAutomation"] = obj(domain.Row{"enabled": boolSchema()}, "enabled")
	operation := func(summary, input, output, code string) domain.Row {
		content := func(name string) domain.Row { return domain.Row{"application/json": domain.Row{"schema": ref(name)}} }
		out := domain.Row{"summary": summary, "responses": domain.Row{code: domain.Row{"description": "Current workspace knowledge; public feed leads remain unverified; errors never renew old evidence", "content": content(output)}, "default": domain.Row{"description": "Structured error", "content": content("Error")}}}
		if input != "" {
			out["requestBody"] = domain.Row{"required": true, "content": content(input)}
		}
		return out
	}
	schemas["MemeRefreshRequest"] = obj(domain.Row{})
	get := operation("Search current workspace memes with query-bound keyset cursor; expiry is evaluated at read time; filters run before the page limit. Empty status excludes archived (consistent with retrieve corpus: verified+unexpired only). Explicit status=archived returns soft-archived management rows � never live/indexable corpus.", "", "KnowledgeMemes", "200")
	get["parameters"] = []domain.Row{{"name": "q", "in": "query", "schema": text(200)}, {"name": "status", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"candidate", "verified", "expired", "archived"}}}, {"name": "mechanism", "in": "query", "schema": text(1000)}, {"name": "cursor", "in": "query", "schema": text(2048)}, {"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 500}}}
	get["x-orafo-knowledge-error-codes"] = knowledgeTrackAErrorCodeTable()

	paths["/knowledge/memes"] = domain.Row{"get": get}
	paths["/knowledge/memes/refresh"] = domain.Row{"post": operation("Editor checks fixed public Douyin/Bilibili sources; durable lease, one-minute cooldown, bounded requests; no model calls or automatic verification", "MemeRefreshRequest", "KnowledgeMemes", "200")}
	paths["/knowledge/memes/import"] = domain.Row{"post": operation("Editor imports a sourced candidate with stable UUID; exact retries return current record, differing bodies conflict; server does not fetch submitted URLs", "KnowledgeMemeInput", "KnowledgeMeme", "201")}
	patch := operation("Soft-archive or review with revision CAS. status=archived retains the row, clears model_input, and drops durable retrieve chunks (NOT hard-delete). Human verification requires source, mechanism, uses, pitfalls and unexpired observation", "PatchKnowledgeMeme", "KnowledgeMeme", "200")
	patch["x-orafo-knowledge-error-codes"] = knowledgeTrackAErrorCodeTable()
	paths["/knowledge/memes/{id}"] = domain.Row{"parameters": []domain.Row{{"name": "id", "in": "path", "required": true, "schema": UUIDSchema()}}, "patch": patch}
	paths["/knowledge/memes/{id}"].(domain.Row)["get"] = operation("Read one workspace meme by UUID and evaluate expiry for creation-time revalidation", "", "KnowledgeMeme", "200")
	// Hard delete is intentionally absent as a successful mutation; DELETE returns structured not_implemented (HTTP 404).
	deleteOp := domain.Row{
		"summary":     "Hard delete is not implemented — soft-archive instead",
		"description": "Track A does not hard-delete curated knowledge rows. Use PATCH with status=archived (soft archive). This DELETE returns Error code=not_implemented HTTP 404 and never fakes a successful purge.",
		"responses": domain.Row{
			"404":     domain.Row{"description": "not_implemented — hard delete unavailable; soft-archive via PATCH status=archived", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
			"default": domain.Row{"description": "Structured error", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		},
		"security":                       []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}},
		"x-orafo-knowledge-error-codes": knowledgeTrackAErrorCodeTable(),
	}
	paths["/knowledge/memes/{id}"].(domain.Row)["delete"] = deleteOp
	uploadOp := domain.Row{
		"summary":     "Dedicated knowledge document upload is not implemented",
		"description": "No durable dedicated knowledge file/document upload/storage path exists in Track A. Do not fake-complete upload. Curated text candidates use POST /knowledge/memes/import. Returns Error code=not_implemented HTTP 404.",
		"responses": domain.Row{
			"404":     domain.Row{"description": "not_implemented — dedicated knowledge upload/storage unavailable; do not fake success", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
			"default": domain.Row{"description": "Structured error", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		},
		"security":                       []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}},
		"x-orafo-request-body-max-bytes": 64 << 10,
		"x-orafo-knowledge-error-codes":  knowledgeTrackAErrorCodeTable(),
	}
	paths["/knowledge/upload"] = domain.Row{"post": uploadOp}
	paths["/knowledge/memes/automation"] = domain.Row{"post": operation("Editor opts this workspace into or out of server collection every 30 minutes; disabled by default, restarts preserve consent", "SetMemeAutomation", "KnowledgeMemes", "200")}
}
