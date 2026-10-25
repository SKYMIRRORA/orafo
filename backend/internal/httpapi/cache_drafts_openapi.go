package httpapi

import "orafo/internal/domain"

func registerCacheDraftsOpenAPI(paths, schemas domain.Row) {
	id := UUIDSchema()
	decimal := domain.Row{"type": "string", "pattern": "^(0|[1-9][0-9]*)$"}
	positive := domain.Row{"type": "string", "pattern": "^[1-9][0-9]*$"}
	stamp := domain.Row{"type": "string", "format": "date-time"}
	schemas["CacheBootstrap"] = obj(domain.Row{
		"schemaVersion": domain.Row{"type": "integer", "const": 1}, "authorityId": id, "dataEpoch": positive,
		"workspaceId": id, "actorId": id, "accessEpoch": StringSchema(), "serverTime": stamp,
	}, "schemaVersion", "authorityId", "dataEpoch", "workspaceId", "actorId", "accessEpoch", "serverTime")
	scope := obj(domain.Row{"kind": domain.Row{"type": "string", "enum": []string{"personal", "node"}}, "projectId": id, "branchId": id, "targetObjectId": id, "threadId": id}, "kind")
	scope["allOf"] = []domain.Row{{"if": domain.Row{"properties": domain.Row{"kind": domain.Row{"const": "node"}}, "required": []string{"kind"}}, "then": domain.Row{"required": []string{"projectId", "branchId", "targetObjectId"}}}}
	schemas["CacheDraftScope"] = scope
	schemas["CacheDraftSourceRef"] = obj(domain.Row{"kind": domain.Row{"type": "string", "minLength": 1, "maxLength": 60}, "id": domain.Row{"type": "string", "minLength": 1, "maxLength": 200}, "revision": domain.Row{"type": "string", "maxLength": 120}}, "kind", "id")
	sources := arr(ref("CacheDraftSourceRef"))
	sources["maxItems"] = 20
	classification := domain.Row{"type": "string", "enum": []string{"user_input", "mixed", "unknown"}}
	schemas["CacheUserDraft"] = obj(domain.Row{
		"id": id, "authorityId": id, "dataEpoch": positive, "workspaceId": id, "actorId": id,
		"scope": ref("CacheDraftScope"), "text": StringSchema(), "classification": classification, "sourceRefs": sources,
		"deviceId": id, "revision": positive, "updatedAt": stamp,
	}, "id", "authorityId", "dataEpoch", "workspaceId", "actorId", "scope", "text", "classification", "sourceRefs", "deviceId", "revision", "updatedAt")
	schemas["CacheSaveUserDraft"] = obj(domain.Row{
		"authorityId": id, "dataEpoch": positive, "requestId": id, "expectedRevision": decimal, "deviceId": id,
		"scope": ref("CacheDraftScope"), "text": domain.Row{"type": "string", "maxLength": 32000, "description": "Exact unsent input; UTF-8 is additionally bounded to 128 KiB. Saving a draft does not save the project or create a Run."},
		"classification": classification, "sourceRefs": sources,
	}, "authorityId", "dataEpoch", "requestId", "expectedRevision", "deviceId", "scope", "text", "classification")
	schemas["CacheUserDraftResult"] = obj(domain.Row{"draft": nullable(ref("CacheUserDraft"))}, "draft")
	content := func(name string) domain.Row { return domain.Row{"application/json": domain.Row{"schema": ref(name)}} }
	op := func(summary, result, request string) domain.Row {
		responses := domain.Row{"200": domain.Row{"description": "Current author-scoped draft or original save receipt; null means no visible saved draft, not that a Run was unaccepted.", "content": content(result)}}
		for code, description := range map[string]string{"400": "Strict input, authority, scope, revision or payload validation failed.", "401": "Current session required.", "403": "Current membership or source authority denied; no private draft text is disclosed.", "404": "Original private save receipt or source not found; never allocate a replacement execution from this absence.", "409": "Authority/data epoch, original request digest or draft CAS conflict. Preserve local text and reconcile the original receipt/current revision."} {
			responses[code] = domain.Row{"description": description, "content": content("Error")}
		}
		value := domain.Row{"summary": summary, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}}, "responses": responses,
			"description": "Private, no-store. Actor/workspace come from the verified server principal. Current project/branch and original personal/node thread authority are checked. Reads never start a Run, confirm a quote, publish, adopt, or mark a platform message read. Cookie writes require CSRF. Original same-request replay is reconciled before a stale draft revision can create a second save."}
		if request != "" {
			value["requestBody"] = domain.Row{"required": true, "content": content(request)}
		}
		return value
	}
	param := func(name, in string, required bool, schema domain.Row) domain.Row {
		return domain.Row{"name": name, "in": in, "required": required, "schema": schema}
	}
	bootstrap := op("Read the verified cache authority, data epoch and current account scope", "CacheBootstrap", "")
	paths["/cache/bootstrap"] = domain.Row{"get": bootstrap}
	params := []domain.Row{param("authorityId", "query", true, id), param("dataEpoch", "query", true, positive), param("kind", "query", true, domain.Row{"type": "string", "enum": []string{"personal", "node"}})}
	for _, key := range []string{"projectId", "branchId", "targetObjectId", "threadId"} {
		params = append(params, param(key, "query", false, id))
	}
	read := op("Read this author's exact personal or node input draft", "CacheUserDraftResult", "")
	read["parameters"] = params
	paths["/cache/drafts"] = domain.Row{"get": read, "put": op("Save an unsent input with original request idempotency and revision CAS", "CacheUserDraftResult", "CacheSaveUserDraft")}
	receipt := op("Read the original private draft save receipt after an uncertain response", "CacheUserDraftResult", "")
	receipt["parameters"] = []domain.Row{param("requestId", "path", true, id), param("authorityId", "query", true, id), param("dataEpoch", "query", true, positive)}
	paths["/cache/drafts/requests/{requestId}"] = domain.Row{"get": receipt}
}
