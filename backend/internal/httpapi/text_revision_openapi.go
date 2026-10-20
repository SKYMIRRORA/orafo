package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func registerTextRevisionPayloads(m map[string]domain.Row) {
	m["content.revision.apply"] = obj(domain.Row{"plan": ref("TextRevisionPlanV1")}, "plan")
	m["content.revision.undo"] = obj(domain.Row{"commandId": UUIDSchema(), "expectedUndoDigest": StringSchema()}, "commandId", "expectedUndoDigest")
}
func registerTextRevisionOpenAPI(paths, schemas domain.Row) {
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	digest := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	revision := domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}
	variants := []domain.Row{}
	for _, kind := range []string{"entity-content", "script-block", "caption-text", "design-layer"} {
		props := domain.Row{"kind": constant(kind), "resourceId": UUIDSchema()}
		required := []string{"kind", "resourceId"}
		if kind == "script-block" {
			props["partId"] = UUIDSchema()
			required = append(required, "partId")
		}
		if kind == "design-layer" {
			props["partId"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 120}
			required = append(required, "partId")
		}
		variants = append(variants, obj(props, required...))
	}
	schemas["TextRevisionTarget"] = domain.Row{"oneOf": variants}
	schemas["SpeechRevisionTarget"] = obj(domain.Row{"documentId": UUIDSchema(), "segmentId": UUIDSchema()}, "documentId", "segmentId")
	schemas["TextRevisionScope"] = obj(domain.Row{"workspaceId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "actorId": UUIDSchema(), "targets": arr(ref("TextRevisionTarget")), "speechSegments": arr(ref("SpeechRevisionTarget"))}, "workspaceId", "projectId", "branchId", "actorId", "targets", "speechSegments")
	schemas["TextRevisionCommandScope"] = briefTypeSchema(reflect.TypeOf(domain.Scope{}))
	change := briefTypeSchema(reflect.TypeOf(domain.TextRevisionChange{}))
	cp := change["properties"].(domain.Row)
	cp["target"] = ref("TextRevisionTarget")
	cp["beforeRevision"] = revision
	for _, key := range []string{"beforeSHA256", "afterSHA256", "sourceIdentitySHA256"} {
		cp[key] = digest
	}
	schemas["TextRevisionChange"] = change
	speech := briefTypeSchema(reflect.TypeOf(domain.TextRevisionSpeechUpdate{}))
	sp := speech["properties"].(domain.Row)
	sp["target"] = ref("SpeechRevisionTarget")
	sp["linkedTargets"] = arr(ref("TextRevisionTarget"))
	schemas["TextRevisionSpeechUpdate"] = speech
	diag := briefTypeSchema(reflect.TypeOf(domain.TextRevisionDiagnostic{}))
	dp := diag["properties"].(domain.Row)
	dp["target"] = ref("TextRevisionTarget")
	dp["severity"] = domain.Row{"type": "string", "enum": []string{"info", "warning"}}
	schemas["TextRevisionDiagnostic"] = diag
	for name, value := range map[string]any{"TextRevisionPlanV1": domain.TextRevisionPlanV1{}, "TextRevisionUndoPlanV1": domain.TextRevisionUndoPlanV1{}} {
		plan := briefTypeSchema(reflect.TypeOf(value))
		pp := plan["properties"].(domain.Row)
		pp["scope"] = ref("TextRevisionScope")
		pp["changes"] = arr(ref("TextRevisionChange"))
		pp["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
		pp["digest"] = digest
		if name == "TextRevisionPlanV1" {
			pp["kind"] = constant("text-revision")
			pp["speechUpdates"] = arr(ref("TextRevisionSpeechUpdate"))
			pp["diagnostics"] = arr(ref("TextRevisionDiagnostic"))
		} else {
			pp["kind"] = constant("text-revision-undo")
			pp["speechRestores"] = arr(ref("TextRevisionSpeechUpdate"))
			pp["originalDigest"] = digest
		}
		schemas[name] = plan
	}
	edit := obj(domain.Row{"target": ref("TextRevisionTarget"), "expectedRevision": revision, "beforeSHA256": digest, "after": StringSchema()}, "target", "expectedRevision", "beforeSHA256", "after")
	mark := obj(domain.Row{"documentId": UUIDSchema(), "segmentId": UUIDSchema(), "expectedRevision": revision}, "documentId", "segmentId", "expectedRevision")
	schemas["TextRevisionRequestV1"] = obj(domain.Row{"proposalId": UUIDSchema(), "branchId": UUIDSchema(), "changes": domain.Row{"type": "array", "items": edit, "minItems": 1, "maxItems": 50}, "speechMarks": domain.Row{"type": "array", "items": mark, "maxItems": 50}}, "proposalId", "branchId", "changes", "speechMarks")
	schemas["TextRevisionUndoRequest"] = obj(domain.Row{"branchId": UUIDSchema(), "commandId": UUIDSchema()}, "branchId", "commandId")
	for name, value := range map[string]any{"TextRevisionPreview": data.TextRevisionPreview{}, "TextRevisionUndoPreview": data.TextRevisionUndoPreview{}} {
		response := briefTypeSchema(reflect.TypeOf(value))
		p := response["properties"].(domain.Row)
		p["commandScope"] = ref("TextRevisionCommandScope")
		p["expectedRevisions"] = domain.Row{"type": "object", "additionalProperties": revision}
		if name == "TextRevisionPreview" {
			p["plan"] = ref("TextRevisionPlanV1")
		} else {
			p["plan"] = ref("TextRevisionUndoPlanV1")
		}
		schemas[name] = response
	}
	commands := []domain.Row{}
	for _, v := range CommandSchema()["oneOf"].([]domain.Row) {
		p := v["properties"].(domain.Row)
		k := p["type"].(domain.Row)["const"]
		if k == "content.revision.apply" || k == "content.revision.undo" {
			delete(p, "editLeases")
			commands = append(commands, v)
		}
	}
	schemas["TextRevisionSemanticCommand"] = domain.Row{"oneOf": commands, "description": "Original complete semantic Command, excluding editLeases only. Compare structure against the saved original request. requestHash is an opaque server fingerprint, not a portable JSON.stringify hash."}
	for name, value := range map[string]any{"TextRevisionAcceptedReceipt": data.TextRevisionAcceptedReceipt{}, "TextRevisionRejectedReceipt": data.TextRevisionRejectedReceipt{}} {
		response := briefTypeSchema(reflect.TypeOf(value))
		p := response["properties"].(domain.Row)
		p["kind"] = constant("text-revision-command")
		p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
		p["request"] = ref("TextRevisionSemanticCommand")
		p["requestHash"] = digest
		if name == "TextRevisionAcceptedReceipt" {
			p["state"] = constant("accepted")
			p["result"] = ref("CommandResult")
			p["undoneBy"] = nullable(UUIDSchema())
		} else {
			p["state"] = constant("rejected")
			p["recordedAt"] = domain.Row{"type": "string", "format": "date-time"}
		}
		schemas[name] = response
	}
	schemas["TextRevisionRejectedError"] = obj(domain.Row{"code": constant("text_revision_rejected"), "message": StringSchema(), "retryable": domain.Row{"type": "boolean", "const": false}, "requestId": StringSchema(), "details": obj(domain.Row{"textRevisionAdmission": ref("TextRevisionRejectedReceipt")}, "textRevisionAdmission")}, "code", "message", "retryable", "requestId", "details")
	operation := func(summary, body, output string) domain.Row {
		responses := domain.Row{"200": domain.Row{"description": "Read-only, fresh authorization, private no-store", "content": domain.Row{"application/json": domain.Row{"schema": ref(output)}}}}
		for _, status := range []string{"400", "401", "403", "404", "409", "500"} {
			schema := ref("Error")
			if status == "409" {
				schema = domain.Row{"anyOf": []domain.Row{ref("Error"), ref("TextRevisionRejectedError")}}
			}
			responses[status] = domain.Row{"description": "Only matching durable rejection is terminal. 404, unavailable, permission errors and network failures remain unknown.", "content": domain.Row{"application/json": domain.Row{"schema": schema}}}
		}
		op := domain.Row{"summary": summary, "responses": responses}
		if body != "" {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return op
	}
	paths["/projects/{projectID}/text-revisions/preview"] = domain.Row{"post": operation("Preview exact current text changes without mutation or AI generation", "TextRevisionRequestV1", "TextRevisionPreview")}
	paths["/projects/{projectID}/text-revisions/undo-preview"] = domain.Row{"post": operation("Preview grouped conditional inverse with target-specific subsequent command history fence", "TextRevisionUndoRequest", "TextRevisionUndoPreview")}
	read := operation("Read the original actor's accepted CommandLog or permanent rejection; never reconcile or execute", "", "TextRevisionAcceptedReceipt")
	read["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/text-revisions/commands/{commandID}"] = domain.Row{"get": read}
}
