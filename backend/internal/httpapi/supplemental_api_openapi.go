package httpapi

import "orafo/internal/domain"

// These contracts describe handlers registered directly by server.go and
// billing.go. Runtime supplements live in their own registration functions.
func registerSupplementalAPIOpenAPI(paths, schemas domain.Row) {
	jsonContent := func(schema domain.Row) domain.Row {
		return domain.Row{"application/json": domain.Row{"schema": schema}}
	}
	response := func(description string, schema domain.Row) domain.Row {
		return domain.Row{"description": description, "content": jsonContent(schema)}
	}
	operation := func(summary, output string) domain.Row {
		return domain.Row{"summary": summary, "responses": domain.Row{
			"200": response("Current authorized result", ref(output)),
			"400": response("Invalid argument or operation could not complete", ref("Error")),
			"401": response("Authentication required", ref("Error")),
			"403": response("Current role, token scope or project access denied", ref("Error")),
			"404": response("Resource is unavailable", ref("Error")),
			"409": response("Current state conflicts with the request", ref("Error")),
			"500": response("Internal operation failure", ref("Error")),
		}}
	}
	stamp := domain.Row{"type": "string", "format": "date-time"}
	credits := domain.Row{"type": "integer", "format": "int64", "minimum": 0}
	kind := domain.Row{"type": "string", "enum": []string{"subscription", "topup"}}
	tier := domain.Row{"type": "string", "enum": []string{"chenghuai", "yishi", "yufeng", "lingxu", "yuhua"}}
	cycle := domain.Row{"type": "string", "enum": []string{"month", "year"}}
	schemas["BillingPlan"] = obj(domain.Row{"id": tier, "name": StringSchema(), "credits": credits, "monthFen": credits, "yearFen": credits}, "id", "name", "credits", "monthFen", "yearFen")
	schemas["BillingSubscription"] = obj(domain.Row{"tier": tier, "cycle": cycle, "monthlyCredits": credits, "startsAt": stamp, "endsAt": stamp, "source": domain.Row{"type": "string", "enum": []string{"purchase", "developer"}}}, "tier", "cycle", "monthlyCredits", "startsAt", "endsAt", "source")
	schemas["BillingOrder"] = obj(domain.Row{
		"id": UUIDSchema(), "kind": kind, "tier": StringSchema(), "cycle": StringSchema(), "credits": credits, "amountFen": credits,
		"status": domain.Row{"type": "string", "enum": []string{"pending", "paid", "cancelled"}}, "createdAt": stamp,
	}, "id", "kind", "tier", "cycle", "credits", "amountFen", "status", "createdAt")
	count := domain.Row{"type": "integer", "format": "int64", "minimum": 0}
	capacityTier := domain.Row{"type": "string", "enum": []string{"unsubscribed", "chenghuai", "yishi", "yufeng", "lingxu", "yuhua"}}
	capacityProps := domain.Row{
		"tier": capacityTier, "name": StringSchema(),
		"generationConcurrent": count, "generationPer10Min": count,
		"dictationConcurrent": count, "dictationPer10Min": count,
		"transcriptionConcurrent": count, "transcriptionPer10Min": count,
		"storageBytes": credits, "storageBytesEffective": credits,
		"members": count, "editors": count, "tokens": count, "tokenWrite": boolSchema(), "inspectConcurrent": count,
	}
	capacityRequired := []string{"tier", "name", "generationConcurrent", "generationPer10Min", "dictationConcurrent", "dictationPer10Min", "transcriptionConcurrent", "transcriptionPer10Min", "storageBytes", "storageBytesEffective", "members", "editors", "tokens", "tokenWrite", "inspectConcurrent"}
	schemas["BillingCapacity"] = obj(capacityProps, capacityRequired...)
	usageProps := domain.Row{
		"tier": capacityTier, "name": StringSchema(),
		"generationConcurrent": count, "generationPer10Min": count,
		"dictationConcurrent": count, "dictationPer10Min": count,
		"transcriptionConcurrent": count, "transcriptionPer10Min": count,
		"storageBytes": credits, "storageBytesEffective": credits,
		"members": count, "editors": count, "tokens": count, "tokenWrite": boolSchema(), "inspectConcurrent": count,
		"memberCount": count, "editorCount": count, "pendingInvites": count, "tokenCount": count,
		"storageUsedBytes": credits, "storageReservedBytes": credits, "inspectInFlight": count, "generationInFlight": count,
		"generationInFlightSlots": domain.Row{"type": "array", "items": domain.Row{"type": "string", "minLength": 1}, "uniqueItems": true, "description": "Current workspace generation operation IDs only; count equals generationInFlight in the same database observation. Not a reservation or permission to resend an original Run."},
	}
	schemas["BillingCapacityUsage"] = obj(usageProps, "tier", "name", "generationConcurrent", "generationPer10Min", "dictationConcurrent", "dictationPer10Min", "transcriptionConcurrent", "transcriptionPer10Min", "storageBytes", "storageBytesEffective", "members", "editors", "tokens", "tokenWrite", "inspectConcurrent", "memberCount", "editorCount", "pendingInvites", "tokenCount", "storageUsedBytes", "storageReservedBytes", "inspectInFlight", "generationInFlight", "generationInFlightSlots")
	intentRevision := domain.Row{"type": "integer", "format": "int64", "minimum": 0, "description": "Current workspace plan-intent version, including cancellation tombstones. Zero means no saved row. This is current state, not a historical request receipt."}
	schemas["BillingPlanIntentRequest"] = obj(domain.Row{"expectedRevision": intentRevision, "tier": tier, "cycle": cycle}, "expectedRevision", "tier", "cycle")
	schemas["BillingPlanIntentCancel"] = obj(domain.Row{"expectedRevision": intentRevision}, "expectedRevision")
	schemas["BillingPlanIntent"] = obj(domain.Row{"tier": tier, "cycle": cycle, "updatedAt": stamp, "revision": domain.Row{"type": "integer", "format": "int64", "minimum": 1}}, "tier", "cycle", "updatedAt", "revision")
	schemas["BillingPlanIntentCancelled"] = obj(domain.Row{"ok": domain.Row{"type": "boolean", "const": true}, "planIntent": domain.Row{"type": "null"}, "planIntentRevision": intentRevision}, "ok", "planIntent", "planIntentRevision")
	schemas["BillingAccount"] = obj(domain.Row{
		"subscription": nullable(ref("BillingSubscription")), "subscriptionCredits": credits, "topupCredits": credits, "balance": credits,
		"orders": domain.Row{"type": "array", "items": ref("BillingOrder"), "maxItems": 50}, "plans": arr(ref("BillingPlan")), "paymentReady": boolSchema(), "paymentMissing": domain.Row{"type": "array", "items": StringSchema(), "description": "Present when paymentReady is false; lists ORAFO_BILLING_* prerequisites."}, "checkoutBase": StringSchema(),
		"capacity": ref("BillingCapacityUsage"), "capacities": arr(ref("BillingCapacity")), "unsubscribedCapacity": ref("BillingCapacity"),
		"planIntent": nullable(ref("BillingPlanIntent")), "planIntentRevision": intentRevision, "settledCredits": credits, "redemptionConfigured": boolSchema(),
	}, "subscription", "subscriptionCredits", "topupCredits", "balance", "orders", "plans", "paymentReady", "checkoutBase", "capacity", "capacities", "unsubscribedCapacity", "planIntent", "planIntentRevision", "settledCredits", "redemptionConfigured")
	schemas["BillingRedemption"] = obj(domain.Row{"code": domain.Row{"type": "string", "minLength": 4, "maxLength": 32}}, "code")
	schemas["BillingRedemptionResult"] = obj(domain.Row{"credits": credits, "expiresAt": stamp, "alreadyRedeemed": boolSchema()}, "credits", "expiresAt", "alreadyRedeemed")
	prefsProperties := domain.Row{
		"composerModels": obj(domain.Row{"image": domain.Row{"type": "string", "minLength": 1, "maxLength": 80, "pattern": `^\S+$`}, "video": domain.Row{"type": "string", "minLength": 1, "maxLength": 80, "pattern": `^\S+$`}, "audio": domain.Row{"type": "string", "minLength": 1, "maxLength": 80, "pattern": `^\S+$`}}),
		"appearance":     domain.Row{"type": "string", "enum": []string{"dark", "light"}},
		"watermarkShow":  boolSchema(), "watermarkText": domain.Row{"type": "string", "minLength": 1, "maxLength": 8},
		"pluginIds":          domain.Row{"type": "array", "items": domain.Row{"type": "string"}, "uniqueItems": true},
		"pluginsAllDisabled": domain.Row{"type": "boolean", "default": false, "description": "True disables all built-in connections. False with an empty pluginIds preserves the existing all-enabled meaning."},
		"budgetEnabled":      boolSchema(), "budgetThreshold": domain.Row{"type": "integer", "minimum": 1, "maximum": 10000000},
		"generation": domain.Row{"type": "string", "enum": []string{"manual", "automatic"}},
	}
	prefsRequired := []string{"appearance", "watermarkShow", "watermarkText", "pluginIds", "pluginsAllDisabled", "budgetEnabled", "budgetThreshold", "generation"}
	schemas["AccountPreferenceValues"] = obj(prefsProperties, prefsRequired...)
	prefsResponse := domain.Row{}
	for key, value := range prefsProperties {
		prefsResponse[key] = value
	}
	prefsResponse["revision"] = domain.Row{"type": "integer", "minimum": 0, "description": "Current workspace/user preference revision; zero means no saved row."}
	schemas["AccountPreferences"] = obj(prefsResponse, append(prefsRequired, "revision")...)
	schemas["AccountPreferencesSave"] = obj(domain.Row{"expectedRevision": domain.Row{"type": "integer", "minimum": 0}, "preferences": ref("AccountPreferenceValues")}, "expectedRevision", "preferences")
	subscription := obj(domain.Row{"requestKey": UUIDSchema(), "kind": domain.Row{"const": "subscription", "type": "string"}, "tier": tier, "cycle": cycle, "credits": intSchema()}, "requestKey", "kind", "tier", "cycle")
	topup := obj(domain.Row{"requestKey": UUIDSchema(), "kind": domain.Row{"const": "topup", "type": "string"}, "tier": StringSchema(), "cycle": StringSchema(), "credits": domain.Row{"type": "integer", "minimum": 10000, "maximum": 5000000, "multipleOf": 1000}}, "requestKey", "kind", "credits")
	schemas["BillingPurchase"] = domain.Row{"oneOf": []domain.Row{subscription, topup}, "description": "Stable requestKey is workspace-scoped idempotency identity. Subscription ignores credits; topup ignores tier/cycle. Topup price is computed from current membership. Creation never marks an order paid."}
	schemas["BillingOrderCreated"] = obj(domain.Row{"id": UUIDSchema(), "checkoutUrl": StringSchema()}, "id", "checkoutUrl")
	schemas["SupplementalOperationOK"] = obj(domain.Row{"ok": domain.Row{"type": "boolean", "const": true}}, "ok")
	schemas["BillingPaymentWebhook"] = obj(domain.Row{"orderId": UUIDSchema(), "paymentRef": domain.Row{"type": "string", "minLength": 1, "maxLength": 200, "description": "Backend limit is 200 UTF-8 bytes."}, "amountFen": domain.Row{"type": "integer", "format": "int64", "minimum": 1}}, "orderId", "paymentRef", "amountFen")
	schemas["BillingQuoteItem"] = obj(domain.Row{
		"modality": domain.Row{"type": "string", "enum": []string{"image", "video", "speech"}},
		"calls":    domain.Row{"type": "integer", "minimum": 1, "maximum": 8},
		"size":     StringSchema(), "referenceImages": domain.Row{"type": "integer", "minimum": 0, "maximum": 3},
		"edit": boolSchema(), "durationSeconds": domain.Row{"type": "integer", "minimum": 1, "maximum": 30},
		"resolution": domain.Row{"type": "string", "enum": []string{"480p", "480P", "540p", "540P", "720p", "720P", "768p", "768P", "1080p", "1080P", "2k", "2K", "4k", "4K"}, "description": "QuotePreview accepts these case variants; the selected configured model must still have a published price and support the requested controls."},
		"characters": domain.Row{"type": "integer", "minimum": 1, "maximum": 2000, "description": "Structural maximum is 2000 for catalog audio selectors. Default speech remains limited to 600 characters; the handler rejects longer default speech. Passing this schema never supplies a price for an unpriced model."}, "firstFrame": boolSchema(),
		"model": domain.Row{"type": "string", "description": "Optional configured model or supported image-provider route selector, interpreted by QuotePreview for the selected modality. Supports the configured image.generate model, the configured Seedream reference model, named image-provider routes, speech and video models. Omission uses the configured modality channel (or edit channel). Availability, configuration, valid controls and published pricing remain server checks; an arbitrary string does not make a model callable or priced."},
	}, "modality", "calls")
	schemas["BillingQuoteLine"] = obj(domain.Row{
		"sku": StringSchema(), "model": StringSchema(), "calls": domain.Row{"type": "integer", "minimum": 1},
		"perCall": credits, "credits": credits,
	}, "sku", "model", "calls", "perCall", "credits")
	schemas["BillingQuote"] = obj(domain.Row{
		"version": domain.Row{"type": "string", "const": "api-cost-2026-10-19"},
		"credits": credits, "estimate": boolSchema(), "lines": arr(ref("BillingQuoteLine")),
	}, "version", "credits", "estimate", "lines")
	schemas["BillingQuoteRequest"] = obj(domain.Row{"items": domain.Row{"type": "array", "minItems": 1, "maxItems": 200, "items": ref("BillingQuoteItem")}}, "items")
	paths["/billing"] = domain.Row{"get": operation("Read workspace subscription, granted balances, latest 50 orders, membership capacity, settled credits, plan intent and checkout availability", "BillingAccount")}
	projectSettled := operation("Read settled credits linked to one project through original runtime attempts; this does not change the ledger spend order", "ProjectSettledCredits")
	projectSettled["parameters"] = []domain.Row{{"in": "path", "name": "projectID", "required": true, "schema": UUIDSchema()}}
	paths["/billing/projects/{projectID}/settled"] = domain.Row{"get": projectSettled}
	schemas["ProjectSettledCredits"] = obj(domain.Row{
		"projectId": UUIDSchema(), "settledCredits": credits, "coverage": domain.Row{"type": "string", "const": "runtime_attempt"},
	}, "projectId", "settledCredits", "coverage")
	redeem := operation("Redeem a configured code into top-up credits for the current workspace; the same code is not granted twice", "BillingRedemptionResult")
	redeem["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("BillingRedemption")}}}
	redeemResponses := redeem["responses"].(domain.Row)
	redeemResponses["503"] = response("Redeem catalog is not configured", ref("Error"))
	paths["/billing/redemptions"] = domain.Row{"post": redeem}
	receipt := operation("Read the original current-workspace redemption receipt by SHA-256 of the normalized code; owner and non-read token only; catalogue-independent, no grant or POST", "BillingRedemptionResult")
	receipt["description"] = "The digest is SHA-256 of the trimmed upper-case code, in hexadecimal. A 404 means no original receipt in this workspace and never authorizes automatic POST. It does not reveal the raw code."
	receipt["parameters"] = []domain.Row{{"name": "codeDigest", "in": "path", "required": true, "schema": domain.Row{"type": "string", "pattern": "^[0-9a-fA-F]{64}$", "minLength": 64, "maxLength": 64}}}
	receipt["responses"].(domain.Row)["404"] = response("No original receipt in the current workspace; never authorizes automatic POST", ref("Error"))
	paths["/billing/redemptions/{codeDigest}"] = domain.Row{"get": receipt}
	intent := operation("Schedule the membership tier to buy after the current subscription expires; this does not charge or replace the active plan", "BillingPlanIntent")
	intent["description"] = "Owner and non-read authority required. Compare-and-swap expectedRevision against the current workspace version; a matching current tier/cycle with an older or equal version returns current state without writing. Future versions and differing stale bodies conflict. No order, payment, hold or membership change. A GET current-state match is not proof of an earlier request."
	intent["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("BillingPlanIntentRequest")}}}
	clearIntent := operation("Cancel the scheduled membership tier using its current revision; retain a monotonic tombstone", "BillingPlanIntentCancelled")
	clearIntent["description"] = "Owner and non-read authority required. JSON expectedRevision is mandatory. Cancellation retains a new revision; an already inactive matching current state returns without another write. A stale request cannot clear a later active intent. No order, payment, hold or membership change."
	clearIntent["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("BillingPlanIntentCancel")}}}
	paths["/billing/plan-intent"] = domain.Row{"put": intent, "delete": clearIntent}
	paths["/account/preferences"] = domain.Row{"get": operation("Read current workspace/user preferences and revision; missing row is revision zero", "AccountPreferences"), "put": operation("Compare-and-swap current workspace/user preferences; same normalized current body can recover a lost ACK without another write; conflict preserves the current row", "AccountPreferences")}
	putPrefs := paths["/account/preferences"].(domain.Row)["put"].(domain.Row)
	putPrefs["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("AccountPreferencesSave")}}}
	putPrefs["responses"].(domain.Row)["409"] = response("Preference revision conflict; preserve the local edits and read the current revision", ref("Error"))
	quote := operation("Quote the credits a confirmed generation will freeze, without reserving them", "BillingQuote")
	quote["description"] = "Uses the configured provider models and the published price list. Speech credits are an estimate of one billing unit per character. This call does not create a hold. Session writes require X-CSRF-Token. An unpriced model returns price_unavailable and must not be sent."
	quote["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("BillingQuoteRequest"), "example": domain.Row{"items": []domain.Row{{"modality": "image", "calls": 2}}}}}}
	paths["/billing/quote"] = domain.Row{"post": quote}
	create := operation("Create an owner-only pending billing order; stable requestKey replays the original order, never fulfillment", "BillingOrderCreated")
	responses := create["responses"].(domain.Row)
	responses["201"] = responses["200"]
	delete(responses, "200")
	create["description"] = "Requires owner role and a write token, or a valid session with X-CSRF-Token. JSON decoding is bounded to 4096 bytes. checkoutUrl is empty when payment is not configured; this endpoint can still persist a pending order. An active membership prevents a new subscription purchase."
	create["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("BillingPurchase"), "example": domain.Row{"requestKey": "11111111-1111-4111-8111-111111111111", "kind": "subscription", "tier": "chenghuai", "cycle": "month"}}}}
	paths["/billing/orders"] = domain.Row{"post": create}
	cancel := operation("Cancel a current workspace pending order; owner and write authority required", "SupplementalOperationOK")
	cancel["description"] = "No request body. Paid, cancelled or nonexistent orders return conflict; cancellation does not refund a paid order. Session writes require X-CSRF-Token."
	cancel["parameters"] = []domain.Row{{"in": "path", "name": "orderID", "required": true, "schema": UUIDSchema()}}
	paths["/billing/orders/{orderID}/cancel"] = domain.Row{"post": cancel}
	webhook := domain.Row{
		"summary":     "Fulfill a pending order after payment-service HMAC verification",
		"description": "No user session or bearer authentication. Requires ORAFO_BILLING_WEBHOOK_SECRET of at least 32 bytes. Timestamp is decimal Unix seconds within ±300 seconds. Signature is hex HMAC-SHA256(secret, timestamp + '.' + exact raw request body); reserializing JSON changes the signature. Body is bounded to 8192 bytes. Fulfillment verifies amount and unique paymentRef; identical paid callbacks replay safely. Never infer authorization to pay from CLI access.",
		"security":    []domain.Row{},
		"parameters": []domain.Row{
			{"in": "header", "name": "X-Billing-Timestamp", "required": true, "schema": domain.Row{"type": "string", "pattern": "^[0-9]+$"}, "example": "1792303200"},
			{"in": "header", "name": "X-Billing-Signature", "required": true, "schema": domain.Row{"type": "string", "pattern": "^[0-9a-fA-F]{64}$"}, "description": "HMAC over timestamp plus dot plus exact transmitted bytes; secret must never be sent."},
		},
		"requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("BillingPaymentWebhook"), "example": domain.Row{"orderId": "11111111-1111-4111-8111-111111111111", "paymentRef": "provider-payment-123", "amountFen": 11000}}}},
		"responses": domain.Row{
			"200": response("Fulfilled, or identical already-paid callback", ref("SupplementalOperationOK")),
			"400": domain.Row{"description": "Malformed/oversized raw body is text/plain; fulfillment argument errors use the structured API error", "content": domain.Row{"text/plain": domain.Row{"schema": StringSchema()}, "application/json": domain.Row{"schema": ref("Error")}}},
			"401": domain.Row{"description": "Secret missing/too short, stale timestamp or invalid signature", "content": domain.Row{"text/plain": domain.Row{"schema": StringSchema(), "example": "invalid signature\n"}}},
			"409": response("Paid identity/current order conflicts", ref("Error")), "500": response("Internal fulfillment failure, including unavailable order lookup", ref("Error")),
		},
	}
	paths["/billing/payment-webhook"] = domain.Row{"post": webhook}
	schemas["AssetLegacyUsage"] = obj(domain.Row{"entityId": UUIDSchema(), "takeId": UUIDSchema(), "clipId": nullable(UUIDSchema()), "timelineId": nullable(UUIDSchema())}, "entityId", "takeId", "clipId", "timelineId")
	schemas["AssetLegacyUsages"] = obj(domain.Row{"items": arr(ref("AssetLegacyUsage"))}, "items")
	usages := operation("Read take/clip references to one currently authorized asset", "AssetLegacyUsages")
	usages["description"] = "No filters, pagination or write effects. clipId/timelineId are null when a take has no clip. This legacy lookup only reports takes and clips; use usage-impact for the bounded workspace coverage projection."
	paths["/assets/{assetID}/usages"] = domain.Row{"get": usages}
	registerPosterExportContract(paths, schemas, operation)
	registerOpenAPIDocumentContract(paths, schemas)
}

func registerPosterExportContract(paths, schemas domain.Row, operation func(string, string) domain.Row) {
	number := numberSchema
	optionalAsset := func() domain.Row {
		return domain.Row{"anyOf": []domain.Row{{"type": "string", "const": ""}, UUIDSchema()}}
	}
	// brandRef is accepted opaque JSON metadata and is deliberately not consumed
	// by PosterElement.layer; describing it as JSON avoids inventing a brand API.
	schemas["SupplementalJSONValue"] = domain.Row{"anyOf": []domain.Row{{"type": "null"}, boolSchema(), number(), StringSchema(), {"type": "array", "items": ref("SupplementalJSONValue")}, {"type": "object", "additionalProperties": ref("SupplementalJSONValue")}}}
	schemas["PosterExportElement"] = obj(domain.Row{
		"id": UUIDSchema(), "type": domain.Row{"type": "string", "enum": []string{"image", "rect", "text"}}, "x": number(), "y": number(), "width": number(), "height": number(),
		"opacity": nullable(domain.Row{"type": "number", "minimum": 0, "maximum": 1, "default": 1}), "rotation": nullable(number()), "hidden": boolSchema(), "assetId": optionalAsset(), "url": StringSchema(),
		"text": domain.Row{"type": "string", "maxLength": 2000, "not": domain.Row{"pattern": "\\u0000"}}, "fontFamily": StringSchema(), "fontSize": domain.Row{"anyOf": []domain.Row{{"type": "number", "const": 0}, {"type": "number", "minimum": 1, "maximum": 1024}}, "description": "0 or omitted defaults to 48; other values must be at least 1."},
		"fontWeight": domain.Row{"anyOf": []domain.Row{{"type": "integer", "const": 0}, {"type": "integer", "minimum": 100, "maximum": 900}}, "description": "0 or omitted defaults to 400; other values must be at least 100."}, "letterSpacing": nullable(number()), "lineHeight": nullable(number()), "color": StringSchema(), "textAlign": StringSchema(), "brandRef": ref("SupplementalJSONValue"),
	}, "id", "type", "x", "y", "width", "height")
	schemas["PosterExportElement"].(domain.Row)["description"] = "Image layers require an authorized same-project PNG/JPEG assetId, or a url containing its /assets/{UUID}/file path. Text and rect colors accept #RRGGBB or empty/default. textAlign/brandRef are accepted editor metadata and are not forwarded. Server validates renderer profile, pixel/layer/resource/transform bounds; describing a request does not provision a renderer."
	schemas["PosterExportLayout"] = obj(domain.Row{"width": domain.Row{"type": "integer", "minimum": 16, "maximum": 8192}, "height": domain.Row{"type": "integer", "minimum": 16, "maximum": 8192}, "background": StringSchema(), "elements": domain.Row{"type": "array", "items": ref("PosterExportElement"), "maxItems": 64}}, "width", "height", "elements")
	schemas["PosterExportLayout"].(domain.Row)["description"] = "width × height must not exceed 33,554,432 pixels. Background defaults #141414. At least one rendered layer or base asset is required. Renderer profile and installed fonts impose additional validated limits."
	schemas["PosterExportRequest"] = obj(domain.Row{"pages": domain.Row{"type": "array", "minItems": 1, "maxItems": 16, "items": obj(domain.Row{"layout": ref("PosterExportLayout"), "assetId": optionalAsset()}, "layout")}}, "pages")
	export := operation("Render one poster PNG or a ZIP of 2–16 pages from an explicitly supplied editor layout", "Error")
	export["description"] = "Requires authenticated current project membership (the handler uses CheckProject, not an edit-role guard). Cookie POST requires X-CSRF-Token; this handler has no separate bearer write-scope guard. Does not generate source media or save/adopt layouts. Exact renderer profile must already exist; export_failed is an explicit failure, with no screenshot or fallback renderer. PNGs include AI metadata. Output requires a file destination."
	export["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("PosterExportRequest"), "example": domain.Row{"pages": []domain.Row{{"layout": domain.Row{"width": 1024, "height": 1024, "background": "#141414", "elements": []domain.Row{{"id": "11111111-1111-4111-8111-111111111111", "type": "rect", "x": 0, "y": 0, "width": 1024, "height": 1024, "color": "#141414"}}}}}}}}}
	export["responses"].(domain.Row)["200"] = domain.Row{"description": "Single page is image/png; multiple pages are application/zip", "headers": domain.Row{"Content-Disposition": domain.Row{"schema": StringSchema(), "description": "attachment with server-generated filename"}, "Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "no-store"}}}, "content": domain.Row{"image/png": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}, "application/zip": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}
	paths["/projects/{projectID}/poster-export"] = domain.Row{"post": export}
}

func registerOpenAPIDocumentContract(paths, schemas domain.Row) {
	// OpenAPI is a self-describing document with named root fields and recursive
	// extension/schema maps. The dynamic fields carry explicit JSON-value types.
	schemas["OpenAPIDocument"] = obj(domain.Row{
		"openapi": domain.Row{"type": "string", "const": "3.1.0"},
		"info":    obj(domain.Row{"title": StringSchema(), "version": StringSchema(), "description": StringSchema()}, "title", "version", "description"),
		"servers": arr(obj(domain.Row{"url": StringSchema()}, "url")), "security": arr(domain.Row{"type": "object", "additionalProperties": arr(StringSchema())}),
		"paths":      domain.Row{"type": "object", "additionalProperties": domain.Row{"type": "object", "additionalProperties": ref("SupplementalJSONValue")}},
		"components": obj(domain.Row{"securitySchemes": domain.Row{"type": "object", "additionalProperties": ref("SupplementalJSONValue")}, "schemas": domain.Row{"type": "object", "additionalProperties": ref("SupplementalJSONValue")}}, "securitySchemes", "schemas"),
	}, "openapi", "info", "servers", "security", "paths", "components")
	paths["/openapi.json"] = domain.Row{"get": domain.Row{"summary": "Read the actual public OpenAPI 3.1 document without authentication", "security": []domain.Row{}, "responses": domain.Row{"200": domain.Row{"description": "Current API document; schema and operation maps are recursive JSON values", "content": domain.Row{"application/json": domain.Row{"schema": ref("OpenAPIDocument")}}}}}}
}
