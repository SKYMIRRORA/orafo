package httpapi

import "orafo/internal/domain"

// Register after the existing message, support, upload and billing contracts.
func registerWorkspaceCompletionOpenAPI(paths, schemas domain.Row) {
	revision := domain.Row{"type": "integer", "minimum": 0}
	text := func(max int) domain.Row { return domain.Row{"type": "string", "maxLength": max} }
	op := func(summary string, input, output domain.Row) domain.Row {
		out := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Current authorized result. No external message or payment is dispatched.", "content": domain.Row{"application/json": domain.Row{"schema": output}}}, "default": domain.Row{"description": "Structured error", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}}}
		if input != nil {
			out["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": input}}}
		}
		return out
	}
	put := func(path, method string, value domain.Row) {
		entry, _ := paths[path].(domain.Row)
		if entry == nil {
			entry = domain.Row{}
			paths[path] = entry
		}
		entry[method] = value
	}
	listParams := []domain.Row{{"name": "before", "in": "query", "schema": UUIDSchema()}, {"name": "q", "in": "query", "schema": text(120)}}
	for _, name := range []string{"PlatformInbox", "PlatformManagedMessages", "SupportFeedbackList"} {
		schema := schemas[name].(domain.Row)
		schema["properties"].(domain.Row)["nextCursor"] = UUIDSchema()
	}
	paths["/assets/trash/status"] = domain.Row{"get": op("Read recycle classification for 1 to 100 requested original identities, never scan or mutate unrelated originals", nil, obj(domain.Row{"workspaceId": UUIDSchema(), "states": domain.Row{"type": "array", "minItems": 1, "maxItems": 100, "items": ref("AssetTrashState")}}, "workspaceId", "states")), "parameters": []domain.Row{{"name": "ids", "in": "query", "required": true, "schema": domain.Row{"type": "string", "maxLength": 3699}}}}
	paths["/messages/requests/{clientRequestId}"] = domain.Row{"parameters": []domain.Row{{"name": "clientRequestId", "in": "path", "required": true, "schema": UUIDSchema()}}, "get": op("Owner reads this author original message create receipt by frozen clientRequestId; never recreate or publish", nil, ref("PlatformManagedMessage"))}
	paths["/messages/{id}/recovery"] = domain.Row{"parameters": []domain.Row{{"name": "id", "in": "path", "required": true, "schema": UUIDSchema()}}, "get": op("Owner reads one persisted original message status without scheduled publication reconciliation", nil, ref("PlatformManagedMessage"))}
	for _, path := range []string{"/messages", "/messages/manage", "/support/feedback", "/support/feedback/manage"} {
		paths[path].(domain.Row)["parameters"] = listParams
	}
	progressProps := domain.Row{"operationId": UUIDSchema(), "feedbackId": UUIDSchema(), "revision": domain.Row{"type": "integer", "minimum": 1}, "state": domain.Row{"type": "string", "enum": []string{"received", "processing", "needs_information", "resolved"}}, "reply": text(6000), "updatedAt": domain.Row{"type": "string", "format": "date-time"}}
	schemas["SupportProcessing"] = obj(progressProps, "operationId", "feedbackId", "revision", "state", "reply", "updatedAt")
	schemas["SupportProcessingInput"] = obj(domain.Row{"operationId": UUIDSchema(), "feedbackId": UUIDSchema(), "expectedRevision": revision, "state": progressProps["state"], "reply": text(6000)}, "operationId", "feedbackId", "expectedRevision", "state", "reply")
	schemas["SupportFeedback"].(domain.Row)["properties"].(domain.Row)["processing"] = ref("SupportProcessing")
	contact := schemas["SupportContact"].(domain.Row)
	contact["properties"].(domain.Row)["revision"] = revision
	contact["required"] = append(contact["required"].([]string), "revision")
	put("/support/contact", "patch", op("Owner saves workspace contact addresses with revision CAS. Empty values disable links; no email is sent.", ref("SupportContact"), ref("SupportContact")))
	put("/support/feedback/processing", "post", op("Owner records processing status and an in-product reply. Original receipt body stays immutable. Same operationId replays only identical content.", ref("SupportProcessingInput"), ref("SupportProcessing")))
	followupInput := obj(domain.Row{"operationId": UUIDSchema(), "feedbackId": UUIDSchema(), "body": domain.Row{"type": "string", "minLength": 1, "maxLength": 6000}, "actorId": UUIDSchema(), "createdAt": domain.Row{"type": "string", "format": "date-time"}}, "operationId", "feedbackId", "body")
	schemas["SupportFollowup"] = obj(followupInput["properties"].(domain.Row), "operationId", "feedbackId", "body", "actorId", "createdAt")
	paths["/support/feedback/{feedbackID}/followups"] = domain.Row{"parameters": []domain.Row{{"name": "feedbackID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "operationId", "in": "query", "schema": UUIDSchema()}}, "get": op("Original author or workspace owner reads latest 100 followups, or one exact original operation receipt", nil, obj(domain.Row{"items": domain.Row{"type": "array", "maxItems": 100, "items": ref("SupportFollowup")}}, "items")), "post": op("Original author or owner appends explicit supplementary text. Same original operation and bytes return one receipt; no files or email are sent.", followupInput, ref("SupportFollowup"))}
	paths["/support/feedback/processing/{operationId}"] = domain.Row{"parameters": []domain.Row{{"name": "operationId", "in": "path", "required": true, "schema": UUIDSchema()}}, "get": op("Owner reads the original processing receipt, never resubmitting", nil, ref("SupportProcessing"))}
	schemas["BillingOrderPage"] = obj(domain.Row{"items": domain.Row{"type": "array", "maxItems": 50, "items": ref("BillingOrder")}, "nextCursor": text(36)}, "items", "nextCursor")
	orders := op("Read 50 orders in the current workspace, keyset paged and searched by identifier or plan", nil, ref("BillingOrderPage"))
	orders["parameters"] = append(append([]domain.Row{}, listParams...), domain.Row{"name": "status", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"pending", "paid", "cancelled"}}})
	orders["parameters"] = append(orders["parameters"].([]domain.Row), domain.Row{"name": "from", "in": "query", "schema": domain.Row{"type": "string", "format": "date"}}, domain.Row{"name": "to", "in": "query", "schema": domain.Row{"type": "string", "format": "date"}})
	put("/billing/orders", "get", orders)
	change := obj(domain.Row{"expectedSubscriptionEndsAt": domain.Row{"type": "string", "format": "date-time"}, "targetTier": domain.Row{"type": "string", "enum": []string{"chenghuai", "yishi", "yufeng", "lingxu", "yuhua"}}, "targetCycle": domain.Row{"type": "string", "enum": []string{"month", "year"}}, "active": boolSchema(), "revision": revision, "state": domain.Row{"type": "string", "enum": []string{"scheduled", "ready", "needs_review", "cancelled"}}}, "expectedSubscriptionEndsAt", "targetTier", "targetCycle", "active", "revision", "state")
	schemas["BillingChangeSchedule"] = change
	receipt := obj(domain.Row{"item": nullable(ref("BillingChangeSchedule"))}, "item")
	put("/billing/change-schedule", "get", op("Owner reads a non-billable expiry change plan and whether its original subscription still matches", nil, receipt))
	put("/billing/change-schedule", "post", op("Owner saves or changes an expiry plan with original subscription end and schedule revision CAS. Does not create an order, reserve, renew or charge.", obj(change["properties"].(domain.Row), "expectedSubscriptionEndsAt", "targetTier", "targetCycle", "revision"), receipt))
	put("/billing/change-schedule/cancel", "post", op("Owner cancels only the saved expiry plan with revision CAS; current subscription and orders remain", obj(domain.Row{"revision": revision, "expectedSubscriptionEndsAt": StringSchema(), "targetTier": StringSchema(), "targetCycle": StringSchema(), "active": boolSchema(), "state": StringSchema()}, "revision"), receipt))
	upload := schemas["UploadSession"].(domain.Row)
	schemas["UploadHistoryItem"] = obj(mergeRows(upload["properties"].(domain.Row), domain.Row{"projectName": StringSchema(), "projectStatus": StringSchema()}), append(upload["required"].([]string), "projectName", "projectStatus")...)
	history := op("Read 50 of this member's uploads across current and old branches, optionally archived. Read-only inspection, no completion reconciliation.", nil, obj(domain.Row{"items": domain.Row{"type": "array", "maxItems": 50, "items": ref("UploadHistoryItem")}, "nextCursor": text(36)}, "items", "nextCursor"))
	history["parameters"] = append(append([]domain.Row{}, listParams...), domain.Row{"name": "projectId", "in": "query", "schema": UUIDSchema()}, domain.Row{"name": "scope", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"active", "archived", "all"}}})
	put("/uploads/history", "get", history)
}
