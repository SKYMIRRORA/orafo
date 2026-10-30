package httpapi

import (
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"reflect"
)

func registerRunDisplayOpenAPI(paths, schemas domain.Row) {
	props := schemas["RuntimeRun"].(domain.Row)["properties"].(domain.Row)
	props["displayTitle"].(domain.Row)["description"] = "GET-only stage title from the original admitted method version and this Run's exact production task generation. Omitted for ordinary Runs."
	props["displayGoal"].(domain.Row)["description"] = "GET-only original invocation goal, with author wording preserved. Does not replace the raw execution goal or affect generation. Omitted for ordinary Runs."
	props["targetSnapshot"].(domain.Row)["readOnly"] = true
	props["targetSnapshot"].(domain.Row)["description"] = "Server-observed target revision at ordinary admission. Omitted for historical and project-scoped Runs. Provenance only; a later edit does not block candidate retention."
	// Historical ordinary Runs can contain nil scope slices. Describe their
	// existing bytes on GET instead of normalizing or rewriting stored Runs.
	copyRow := func(in domain.Row) domain.Row {
		out := domain.Row{}
		for k, v := range in {
			out[k] = v
		}
		return out
	}
	view := copyRow(schemas["RuntimeRun"].(domain.Row))
	viewProps := copyRow(props)
	view["properties"] = viewProps
	scopeSchema := copyRow(viewProps["scope"].(domain.Row))
	viewProps["scope"] = scopeSchema
	scope := copyRow(scopeSchema["properties"].(domain.Row))
	scopeSchema["properties"] = scope
	for _, key := range []string{"objectIds", "allowedTools"} {
		scope[key] = nullable(scope[key].(domain.Row))
	}
	// The shared runtime writer projects private selections and provider metadata
	// before every public response. GET describes those existing bytes; the
	// original create/selection contracts remain separate and unchanged.
	viewProps["filmSelection"] = nullable(ref("HarnessFilmSelection"))
	viewProps["textRevisionSelection"] = nullable(ref("HarnessTextSelection"))
	viewProps["storyOutlineSelection"] = nullable(ref("HarnessStoryOutlineSelection"))
	delete(viewProps, "referenceConfigurationId")
	publicPointer := func(value domain.Row, omitted ...string) domain.Row {
		outer := copyRow(value)
		variants := append([]domain.Row(nil), value["anyOf"].([]domain.Row)...)
		inner := copyRow(variants[0])
		innerProps := copyRow(inner["properties"].(domain.Row))
		inner["properties"] = innerProps
		required := []string{}
		for _, key := range inner["required"].([]string) {
			drop := false
			for _, private := range omitted {
				if key == private {
					drop = true
				}
			}
			if !drop {
				required = append(required, key)
			}
		}
		for _, key := range omitted {
			delete(innerProps, key)
		}
		inner["required"] = required
		variants[0] = inner
		outer["anyOf"] = variants
		return outer
	}
	// encoding/json flattens these anonymous fields; the generic struct
	// reflector deliberately ignores anonymous fields in unrelated contracts.
	withEmbedded := func(value domain.Row, embedded any) domain.Row {
		outer := copyRow(value)
		variants := append([]domain.Row(nil), value["anyOf"].([]domain.Row)...)
		inner := copyRow(variants[0])
		p := copyRow(inner["properties"].(domain.Row))
		required := append([]string(nil), inner["required"].([]string)...)
		e := briefTypeSchema(reflect.TypeOf(embedded))
		for k, v := range e["properties"].(domain.Row) {
			p[k] = v
		}
		required = append(required, e["required"].([]string)...)
		inner["properties"], inner["required"] = p, required
		variants[0] = inner
		outer["anyOf"] = variants
		return outer
	}
	viewProps["speechSegment"] = withEmbedded(publicPointer(viewProps["speechSegment"].(domain.Row), "configurationId"), harness.SpeechSegmentSelection{})
	personal := publicPointer(viewProps["personalAgent"].(domain.Row), "memberDefinition")
	personalProps := personal["anyOf"].([]domain.Row)[0]["properties"].(domain.Row)
	personalProps["memberDefinitionRef"] = briefTypeSchema(reflect.TypeOf(creativeteam.Ref{}))
	personalProps["memberPolicy"] = obj(domain.Row{"maxSteps": rwfInt(1, 6), "toolIds": domain.Row{"type": "array", "maxItems": 9, "uniqueItems": true, "items": domain.Row{"type": "string", "enum": creativeteam.AllowedMemberConversationTools()}}}, "maxSteps", "toolIds")
	viewProps["personalAgent"], props["personalAgent"] = personal, personal
	viewProps["imageEdit"] = withEmbedded(viewProps["imageEdit"].(domain.Row), harness.ImageEditRequest{})
	result := copyRow(viewProps["result"].(domain.Row))
	resultProps := copyRow(result["properties"].(domain.Row))
	result["properties"] = resultProps
	resultProps["providerJob"] = publicPointer(resultProps["providerJob"].(domain.Row), "configurationId", "downloadUrl")
	viewProps["result"] = result
	schemas["RuntimeRunRead"] = view
	read := func(summary string, schema domain.Row) domain.Row {
		return domain.Row{"summary": summary, "responses": domain.Row{
			"200": domain.Row{"description": "Current authorized read; immutable fixed-version display projection without writes.", "content": domain.Row{"application/json": domain.Row{"schema": schema}}},
			"401": domain.Row{"description": "The current session is unavailable."},
			"403": domain.Row{"description": "Current project read authority has changed."},
			"404": domain.Row{"description": "Original Run or authorized project does not exist."},
			"409": domain.Row{"description": "The original task generation and fixed method source cannot be verified. No replacement or inferred display."},
		}}
	}
	schemas["RuntimeRunList"] = obj(domain.Row{"runs": arr(ref("RuntimeRunRead")), "nextCursor": domain.Row{"type": "string", "maxLength": 1024, "description": "Opaque keyset cursor pinned to this workspace/project/branch. Omitted when complete. A filtered page may be empty and still have a next cursor."}}, "runs")
	list := read("Read project Runs in immutable creation-time/ID order; follow nextCursor to recover beyond the latest hundred without redispatching", ref("RuntimeRunList"))
	list["parameters"] = []domain.Row{{"name": "projectId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": false, "schema": UUIDSchema()}, {"name": "limit", "in": "query", "required": false, "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 100, "default": 100}}, {"name": "cursor", "in": "query", "required": false, "schema": domain.Row{"type": "string", "maxLength": 1024}}}
	list["responses"].(domain.Row)["400"] = domain.Row{"description": "Invalid page limit or malformed/cross-scope cursor; no partial page returned."}
	paths["/runtime/runs"].(domain.Row)["get"] = list
	paths["/runtime/runs/{runID}"] = domain.Row{"get": read("Read the original Run; goal retains technical execution context, display fields are read-only human-facing projection", ref("RuntimeRunRead"))}
	schemas["RuntimeEvent"] = obj(domain.Row{"eventId": StringSchema(), "eventType": StringSchema(), "schemaVersion": intSchema(), "runId": StringSchema(), "seq": intSchema(), "occurredAt": domain.Row{"type": "string", "format": "date-time"}, "payload": domain.Row{"type": "object", "additionalProperties": true}}, "eventId", "eventType", "schemaVersion", "runId", "seq", "occurredAt", "payload")
	schemas["RuntimeInput"] = methodTypeSchema(reflect.TypeOf(harness.Input{}))
	schemas["RuntimeCapability"] = methodTypeSchema(reflect.TypeOf(gateway.Capability{}))
	usageTotals := obj(domain.Row{"images": numberSchema(), "videoSeconds": numberSchema(), "speechSeconds": numberSchema(), "textTokens": numberSchema()}, "images", "videoSeconds", "speechSeconds", "textTokens")
	schemas["RuntimeUsageMeasurements"] = methodTypeSchema(reflect.TypeOf(harness.UsageMeasurements{}))
	schemas["RuntimeUsageMeasurements"].(domain.Row)["description"] = "Recording policies for one exact scope. measurements describes workspace used; projectMeasurements separately describes project totals and is null without projectId. A measured workspace does not imply media measurement in every project. Image reservations include failed or unknown outcomes; provider-reported tokens are partial. Uncollected audio/video totals do not imply zero actual usage."
	// Optional for compatibility with servers that predate measurement metadata.
	schemas["RuntimeUsage"] = obj(domain.Row{"caps": obj(domain.Row{"images": nullable(intSchema())}, "images"), "used": usageTotals, "project": nullable(usageTotals), "measurements": ref("RuntimeUsageMeasurements"), "projectMeasurements": nullable(ref("RuntimeUsageMeasurements"))}, "caps", "used", "project")
	events := read("Read durable run events after an optional sequence cursor; Accept text/event-stream (or stream=1) keeps a continuous SSE connection woken by writer-side notify with Last-Event-ID/after", obj(domain.Row{"events": arr(ref("RuntimeEvent")), "after": intSchema()}, "events", "after"))
	events["parameters"] = []domain.Row{{"name": "after", "in": "query", "required": false, "schema": intSchema()}, {"name": "stream", "in": "query", "required": false, "schema": domain.Row{"type": "string", "enum": []string{"1"}}}, {"name": "Last-Event-ID", "in": "header", "required": false, "schema": intSchema(), "description": "Exact nonnegative event seq; takes precedence over after for SSE resume"}}
	events["responses"].(domain.Row)["200"].(domain.Row)["content"].(domain.Row)["text/event-stream"] = domain.Row{"schema": StringSchema(), "description": "SSE runtime events: id=seq, event=runtime|done, data=RuntimeEvent JSON; heartbeats are comment lines"}
	paths["/runtime/runs/{runID}/events"] = domain.Row{"get": events}
	paths["/runtime/runs/{runID}/inputs"] = domain.Row{"get": read("Read inputs already accepted for this run", obj(domain.Row{"inputs": arr(ref("RuntimeInput"))}, "inputs"))}
	schemas["RuntimeCatalogModel"] = obj(domain.Row{"id": StringSchema(), "modality": domain.Row{"type": "string", "enum": []string{"image", "video", "audio"}}, "name": StringSchema(), "summary": StringSchema(), "wait": StringSchema(), "capability": StringSchema(), "ready": boolSchema(), "purchasable": boolSchema(), "fixtureOnly": boolSchema(), "placeholder": boolSchema(), "configuredModel": StringSchema(), "recordedOn": StringSchema()}, "id", "modality", "name", "summary", "wait", "ready", "purchasable", "recordedOn")
	schemas["RuntimeBoundChannel"] = obj(domain.Row{"name": StringSchema(), "type": StringSchema()}, "name", "type")
	schemas["RuntimeCatalogVendor"] = obj(domain.Row{"id": StringSchema(), "name": StringSchema(), "count": intSchema()}, "id", "name", "count")
	schemas["RuntimeManagedModel"] = obj(domain.Row{"id": StringSchema(), "revision": intSchema(), "patterns": arr(StringSchema()), "modality": domain.Row{"type": "string", "enum": []string{"image", "video", "audio", "text", "dictation", "transcription", "decision"}}, "name": StringSchema(), "summary": StringSchema(), "wait": StringSchema(), "vendor": StringSchema(), "tags": StringSchema(), "nameRule": domain.Row{"type": "integer", "minimum": 0, "maximum": 3}, "status": intSchema(), "syncOfficial": intSchema(), "endpoints": arr(StringSchema()), "ready": boolSchema(), "upstream": StringSchema(), "boundChannels": arr(ref("RuntimeBoundChannel")), "missing": boolSchema()}, "id", "modality", "name", "summary", "vendor", "tags", "nameRule", "status", "syncOfficial", "endpoints", "ready", "boundChannels", "missing")
	// Same-model configured tracks are selected before dispatch. The projection
	// never authorizes a second POST, an approved quote or provider settlement.
	for _, name := range []string{"RuntimeCatalogModel", "RuntimeManagedModel"} {
		properties := schemas[name].(domain.Row)["properties"].(domain.Row)
		properties["billingModes"] = domain.Row{"type": "array", "maxItems": 2, "uniqueItems": true, "items": domain.Row{"type": "string", "enum": []string{"subscription", "paygo"}}}
		properties["activeBilling"] = domain.Row{"type": "string", "enum": []string{"subscription", "paygo"}}
		properties["verification"] = StringSchema()
	}
	schemas["RuntimeModelDesk"] = obj(domain.Row{"vendors": arr(ref("RuntimeCatalogVendor")), "models": arr(ref("RuntimeManagedModel")), "missing": arr(StringSchema())}, "vendors", "models", "missing")
	paths["/runtime/capabilities"] = domain.Row{"get": read("Read configured model capabilities, the recorded model catalog, and the model desk; credentials are not included", obj(domain.Row{"capabilities": arr(ref("RuntimeCapability")), "models": arr(ref("RuntimeCatalogModel")), "modelDesk": ref("RuntimeModelDesk"), "durableExecutionAvailable": boolSchema(), "executionEngine": StringSchema(), "credentialsExposed": boolSchema()}, "capabilities", "models", "durableExecutionAvailable", "executionEngine", "credentialsExposed"))}
	usage := read("Read workspace usage totals, and one project's totals when projectId is set", ref("RuntimeUsage"))
	usage["parameters"] = []domain.Row{{"name": "projectId", "in": "query", "required": false, "schema": UUIDSchema()}}
	paths["/runtime/usage"] = domain.Row{"get": usage}
}
