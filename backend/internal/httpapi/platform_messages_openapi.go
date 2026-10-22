package httpapi

import "orafo/internal/domain"

func registerPlatformMessagesOpenAPI(paths, schemas domain.Row) {
	text := func(max int) domain.Row { return domain.Row{"type": "string", "maxLength": max} }
	kind := domain.Row{"type": "string", "enum": []string{"model_update", "model_retire", "discount", "campaign", "notice"}}
	subject := domain.Row{"type": "string", "enum": []string{"studio", "model", "membership"}}
	action := domain.Row{"type": "string", "enum": []string{"none", "membership", "home", "projects", "skills", "knowledge", "explore", "director", "console"}}
	stamp := domain.Row{"type": "string", "format": "date-time"}
	revision := domain.Row{"type": "integer", "minimum": 1}
	body := domain.Row{
		"kind": kind, "title": text(80), "summary": text(160), "body": text(4000),
		"modelId": text(64), "replacementModelId": text(64), "subject": subject, "action": action, "pinned": boolSchema(), "startsAt": stamp, "endsAt": stamp,
	}
	schemas["PlatformMessageInput"] = obj(mergeRows(body, domain.Row{"publish": boolSchema(), "clientRequestId": UUIDSchema()}), "kind", "title", "summary", "body")
	schemas["PlatformMessagePatch"] = obj(mergeRows(body, domain.Row{"expectedRevision": revision}), "expectedRevision", "kind", "title", "summary", "body")
	schemas["PlatformMessageRevision"] = obj(domain.Row{"expectedRevision": revision}, "expectedRevision")
	schemas["PlatformMessageRead"] = obj(domain.Row{"ids": domain.Row{"type": "array", "minItems": 1, "maxItems": 40, "items": UUIDSchema()}}, "ids")
	item := domain.Row{
		"id": UUIDSchema(), "kind": kind, "title": text(80), "summary": text(160), "body": text(4000),
		"modelId": text(64), "replacementModelId": text(64), "subject": subject, "action": action, "pinned": boolSchema(), "startsAt": stamp, "endsAt": stamp,
		"publishedAt": stamp, "read": boolSchema(), "revision": revision,
	}
	schemas["PlatformInboxItem"] = obj(item, "id", "kind", "title", "summary", "body", "modelId", "replacementModelId", "subject", "action", "pinned", "publishedAt", "read", "revision")
	schemas["PlatformInbox"] = obj(domain.Row{"items": domain.Row{"type": "array", "maxItems": 100, "items": ref("PlatformInboxItem")}, "unread": domain.Row{"type": "integer", "minimum": 0}, "truncated": boolSchema()}, "items", "unread", "truncated")
	schemas["PlatformUnread"] = obj(domain.Row{"count": domain.Row{"type": "integer", "minimum": 0}}, "count")
	schemas["PlatformReadResult"] = obj(domain.Row{"unread": domain.Row{"type": "integer", "minimum": 0}}, "unread")
	managed := mergeRows(item, domain.Row{"status": domain.Row{"type": "string", "enum": []string{"draft", "published", "archived"}}, "supersededBy": UUIDSchema(), "readCount": domain.Row{"type": "integer", "minimum": 0}, "createdAt": stamp, "updatedAt": stamp})
	schemas["PlatformManagedMessage"] = obj(managed, "id", "kind", "title", "summary", "body", "status", "modelId", "replacementModelId", "subject", "action", "pinned", "read", "readCount", "revision", "createdAt", "updatedAt")
	schemas["PlatformManagedMessages"] = obj(domain.Row{"items": domain.Row{"type": "array", "maxItems": 100, "items": ref("PlatformManagedMessage")}, "readers": domain.Row{"type": "integer", "minimum": 0}, "truncated": boolSchema()}, "items", "readers", "truncated")
	operation := func(summary, input, output, code string) domain.Row {
		content := func(name string) domain.Row {
			return domain.Row{"application/json": domain.Row{"schema": ref(name)}}
		}
		out := domain.Row{"summary": summary, "responses": domain.Row{code: domain.Row{"description": "Workspace platform message. Drafts, scheduled, expired and archived messages stay out of the member inbox.", "content": content(output)}, "default": domain.Row{"description": "Structured error", "content": content("Error")}}}
		if input != "" {
			out["requestBody"] = domain.Row{"required": true, "content": content(input)}
		}
		return out
	}
	idParam := domain.Row{"name": "id", "in": "path", "required": true, "schema": UUIDSchema()}
	paths["/messages"] = domain.Row{"get": operation("List messages currently visible to this member. Pinned first, then newest. At most 100.", "", "PlatformInbox", "200")}
	paths["/messages/unread"] = domain.Row{"get": operation("Count visible messages this member has not marked read", "", "PlatformUnread", "200")}
	paths["/messages/manage"] = domain.Row{"get": operation("Owner lists drafts, scheduled, current, expired and archived messages without reader identities", "", "PlatformManagedMessages", "200")}
	paths["/messages/read"] = domain.Row{"post": operation("Mark currently visible messages read for this member. Unknown ids are ignored. Read-scoped tokens are refused.", "PlatformMessageRead", "PlatformReadResult", "200")}
	create := operation("Owner creates a message. Optional clientRequestId replays the same normalized request and returns the original message; changed content returns idempotency_conflict.", "PlatformMessageInput", "PlatformManagedMessage", "201")
	paths["/messages"].(domain.Row)["post"] = create
	paths["/messages/{id}"] = domain.Row{"parameters": []domain.Row{idParam}, "get": operation("Owner reads one exact message identity, including older records beyond the management list. Other members and workspaces cannot read it.", "", "PlatformManagedMessage", "200"), "patch": operation("Owner replaces message text with revision CAS. Published kind is frozen. Text changes clear read receipts.", "PlatformMessagePatch", "PlatformManagedMessage", "200")}
	paths["/messages/{id}/publish"] = domain.Row{"parameters": []domain.Row{idParam}, "post": operation("Owner publishes a draft. Repeating the current revision of an already published message returns it unchanged.", "PlatformMessageRevision", "PlatformManagedMessage", "200")}
	paths["/messages/{id}/archive"] = domain.Row{"parameters": []domain.Row{idParam}, "post": operation("Owner archives a message and clears its pin. Repeating the current revision is unchanged.", "PlatformMessageRevision", "PlatformManagedMessage", "200")}
}

func mergeRows(base, extra domain.Row) domain.Row {
	out := domain.Row{}
	for key, value := range base {
		out[key] = value
	}
	for key, value := range extra {
		out[key] = value
	}
	return out
}
