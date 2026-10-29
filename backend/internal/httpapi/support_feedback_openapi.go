package httpapi

import "orafo/internal/domain"

func registerSupportFeedbackOpenAPI(paths, schemas domain.Row) {
	text := func(min, max int) domain.Row { return domain.Row{"type": "string", "minLength": min, "maxLength": max} }
	fields := domain.Row{"requestId": UUIDSchema(), "category": domain.Row{"type": "string", "enum": []string{"bug", "idea", "billing", "other", "business"}}, "title": text(1, 120), "body": text(1, 6000), "contact": text(0, 200), "projectId": UUIDSchema()}
	schemas["SupportFeedbackInput"] = obj(fields, "requestId", "category", "title", "body")
	schemas["SupportFeedback"] = obj(mergeRows(fields, domain.Row{"id": UUIDSchema(), "userId": UUIDSchema(), "status": domain.Row{"type": "string", "enum": []string{"received"}}, "createdAt": domain.Row{"type": "string", "format": "date-time"}}), "id", "userId", "requestId", "category", "title", "body", "status", "createdAt")
	schemas["SupportFeedbackReceipt"] = obj(domain.Row{"item": ref("SupportFeedback")}, "item")
	schemas["SupportFeedbackList"] = obj(domain.Row{"items": domain.Row{"type": "array", "maxItems": 100, "items": ref("SupportFeedback")}, "truncated": boolSchema(), "nextCursor": domain.Row{"type": "string", "maxLength": 256, "description": "Opaque keyset cursor for the next older page; empty when there is nothing older. Echo it back as the `before` query parameter."}}, "items", "truncated", "nextCursor")
	schemas["SupportContact"] = obj(domain.Row{"email": text(0, 254), "businessEmail": text(0, 254)}, "email", "businessEmail")
	op := func(summary, input, output, status string) domain.Row {
		content := func(name string) domain.Row { return domain.Row{"application/json": domain.Row{"schema": ref(name)}} }
		result := domain.Row{"summary": summary, "responses": domain.Row{status: domain.Row{"description": "Stored receipt only; no promise of resolution or external delivery.", "content": content(output)}, "default": domain.Row{"description": "Structured error", "content": content("Error")}}}
		if input != "" {
			result["requestBody"] = domain.Row{"required": true, "content": content(input)}
		}
		return result
	}
	create := op("Submit own feedback; same member/requestId and same normalized fields return original receipt. Different fields conflict. Read tokens are refused.", "SupportFeedbackInput", "SupportFeedbackReceipt", "201")
	create["responses"].(domain.Row)["200"] = domain.Row{"description": "Original receipt after an idempotent replay", "content": domain.Row{"application/json": domain.Row{"schema": ref("SupportFeedbackReceipt")}}}
	paths["/support/feedback"] = domain.Row{"parameters": []domain.Row{{"name": "before", "in": "query", "required": false, "schema": domain.Row{"type": "string", "maxLength": 256}, "description": "Opaque keyset cursor from a previous nextCursor; the same actor/workspace scope still applies"}}, "get": op("List own latest 100 feedback requests in this workspace; continue older pages with before=nextCursor", "", "SupportFeedbackList", "200"), "post": create}
	paths["/support/feedback/manage"] = domain.Row{"get": op("Owner reads latest 100 feedback requests within this workspace", "", "SupportFeedbackList", "200")}
	paths["/support/feedback/requests/{requestId}"] = domain.Row{"parameters": []domain.Row{{"name": "requestId", "in": "path", "required": true, "schema": UUIDSchema()}}, "get": op("Read only this member's original receipt by requestId; never resubmit automatically", "", "SupportFeedbackReceipt", "200")}
	paths["/support/contact"] = domain.Row{"get": op("Read configured optional support addresses; missing or invalid addresses return empty strings", "", "SupportContact", "200")}
}
