package httpapi

import (
	"reflect"

	"orafo/internal/domain"
	"orafo/internal/harness"
)

func registerHarnessTextProposalOpenAPI(paths, schemas domain.Row) {
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	digest := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	revision := domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}
	for name, value := range map[string]any{
		"HarnessTextSelectionTarget": harness.TextRevisionTargetSelection{}, "HarnessTextSelectionRequest": harness.TextRevisionSelectionRequest{}, "HarnessTextRunRequest": harness.CreateTextRevisionRunRequest{},
		"HarnessTextSource": harness.TextRevisionSourceView{}, "HarnessTextSpeechSource": harness.TextRevisionSpeechSourceView{}, "HarnessTextSelection": harness.TextRevisionSelectionView{},
		"HarnessTextBinding": harness.TextRevisionBinding{}, "HarnessTextProposal": harness.TextRevisionProposal{}, "HarnessTextProposalSummary": harness.TextRevisionProposalSummary{},
		"HarnessTextBindRequest": harness.TextRevisionBindRequest{}, "HarnessTextResultRequest": harness.TextRevisionResultRequest{}, "HarnessTextResult": harness.TextRevisionResultReceipt{},
		"HarnessTextRunAdmission": harness.TextRevisionRunAdmission{},
	} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(value))
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	for _, command := range schemas["TextRevisionSemanticCommand"].(domain.Row)["oneOf"].([]domain.Row) {
		if command["properties"].(domain.Row)["type"].(domain.Row)["const"] == "content.revision.apply" {
			schemas["HarnessTextProposedCommand"] = command
		}
	}
	// Run includes recursive method/compiler structures. This dedicated route
	// creates only text-selection runs, so document its actual public projection
	// explicitly rather than recursively reflecting unrelated method internals.
	timestamp := domain.Row{"type": "string", "format": "date-time"}
	schemas["HarnessTextRun"] = obj(domain.Row{
		"id": UUIDSchema(), "sessionId": UUIDSchema(), "scope": briefTypeSchema(reflect.TypeOf(harness.Scope{})),
		"goal": StringSchema(), "modality": constant("text"), "mode": constant("discuss"),
		"state": StringSchema(), "revision": revision, "planRevision": revision,
		"budget": briefTypeSchema(reflect.TypeOf(harness.Budget{})), "step": domain.Row{"type": "integer", "minimum": 0},
		"result":  domain.Row{"type": "object", "additionalProperties": true},
		"prompt":  domain.Row{"type": "object", "additionalProperties": true},
		"control": StringSchema(), "reason": StringSchema(), "createdAt": timestamp, "updatedAt": timestamp,
		"textRevisionSelection": ref("HarnessTextSelection"),
	}, "id", "sessionId", "scope", "goal", "modality", "mode", "state", "revision", "planRevision", "budget", "step", "result", "prompt", "createdAt", "updatedAt", "textRevisionSelection")
	props("HarnessTextSelectionTarget")["target"] = ref("TextRevisionTarget")
	props("HarnessTextSelectionTarget")["expectedRevision"] = revision
	props("HarnessTextSelectionTarget")["beforeSHA256"] = digest
	props("HarnessTextSelectionRequest")["targets"] = domain.Row{"type": "array", "items": ref("HarnessTextSelectionTarget"), "minItems": 1, "maxItems": 50}
	props("HarnessTextSelectionRequest")["speechSegments"] = domain.Row{"type": "array", "items": obj(domain.Row{"documentId": UUIDSchema(), "segmentId": UUIDSchema(), "expectedRevision": revision}, "documentId", "segmentId", "expectedRevision"), "maxItems": 50}
	props("HarnessTextRunRequest")["selection"] = ref("HarnessTextSelectionRequest")
	props("HarnessTextRunRequest")["goal"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 32000}
	budget := props("HarnessTextRunRequest")["budget"].(domain.Row)["properties"].(domain.Row)
	for _, key := range []string{"maxImages", "maxAudio", "maxVideos"} {
		budget[key] = domain.Row{"type": "integer", "const": 0}
	}
	for _, name := range []string{"HarnessTextSource", "HarnessTextSpeechSource"} {
		props(name)["revision"] = revision
	}
	props("HarnessTextSource")["target"] = ref("TextRevisionTarget")
	props("HarnessTextSource")["beforeSHA256"] = digest
	props("HarnessTextSpeechSource")["target"] = ref("SpeechRevisionTarget")
	props("HarnessTextSpeechSource")["linkedTargets"] = arr(ref("TextRevisionTarget"))
	selection := props("HarnessTextSelection")
	selection["kind"] = constant("harness-text-selection")
	selection["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	selection["scope"] = ref("TextRevisionScope")
	selection["request"] = ref("HarnessTextRunRequest")
	selection["digest"] = digest
	selection["sources"] = arr(ref("HarnessTextSource"))
	selection["speechSources"] = arr(ref("HarnessTextSpeechSource"))
	binding := props("HarnessTextBinding")
	binding["state"] = domain.Row{"enum": []string{"unbound", "bound"}}
	binding["commandId"] = nullable(UUIDSchema())
	binding["boundBy"] = nullable(UUIDSchema())
	binding["boundAt"] = nullable(domain.Row{"type": "string", "format": "date-time"})
	proposal := props("HarnessTextProposal")
	proposal["kind"] = constant("harness-text-revision-proposal")
	proposal["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	proposal["preview"] = ref("TextRevisionPreview")
	proposal["proposedCommand"] = ref("HarnessTextProposedCommand")
	proposal["binding"] = ref("HarnessTextBinding")
	proposal["frozenSelection"] = ref("HarnessTextSelection")
	proposal["status"] = domain.Row{"enum": []string{"waiting_review", "superseded", "cancelled"}}
	proposal["createdAt"] = timestamp
	props("HarnessTextRun")["textRevisionSelection"] = ref("HarnessTextSelection")
	props("HarnessTextBindRequest")["command"] = ref("HarnessTextProposedCommand")
	for _, name := range []string{"HarnessTextBindRequest", "HarnessTextResultRequest"} {
		props(name)["expectedPlanRevision"] = revision
		props(name)["selectionDigest"] = digest
	}
	result := props("HarnessTextResult")
	result["kind"] = constant("harness-text-revision-result")
	result["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	result["decision"] = domain.Row{"enum": []string{"accepted", "accepted_then_undone", "rejected"}}
	result["receipt"] = domain.Row{"oneOf": []domain.Row{ref("TextRevisionAcceptedReceipt"), ref("TextRevisionRejectedReceipt")}}
	input := result["input"].(domain.Row)["properties"].(domain.Row)
	input["receivedAt"] = timestamp
	input["appliedAt"] = timestamp
	admission := props("HarnessTextRunAdmission")
	admission["kind"] = constant("harness-text-run-admission")
	admission["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	admission["state"] = constant("rejected")
	admission["request"] = ref("HarnessTextRunRequest")
	admission["requestHash"] = digest
	admission["recordedAt"] = timestamp
	schemas["HarnessTextProposalList"] = obj(domain.Row{"runId": UUIDSchema(), "proposals": arr(ref("HarnessTextProposalSummary"))}, "runId", "proposals")
	schemas["HarnessTextError"] = obj(domain.Row{"error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}, "error")
	operation := func(summary, body, response, status string) domain.Row {
		responses := domain.Row{status: domain.Row{"description": "Fresh original-actor authorization; private no-store. Proposal/bind do not execute a business command.", "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}}
		for _, code := range []string{"400", "401", "403", "404", "409", "413", "503"} {
			responses[code] = domain.Row{"description": "Unconfirmed or rejected operation; preserve original identity. Never infer a business result from this error.", "content": domain.Row{"application/json": domain.Row{"schema": ref("HarnessTextError")}}}
		}
		op := domain.Row{"summary": summary, "responses": responses}
		if body != "" {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return op
	}
	paths["/runtime/projects/{projectID}/text-revision-runs"] = domain.Row{"post": operation("Freeze authorized exact text selection and create a proposal-only Run", "HarnessTextRunRequest", "HarnessTextRun", "202")}
	schemas["HarnessTextCreateRejected"] = obj(domain.Row{"error": obj(domain.Row{"code": constant("TEXT_REVISION_CREATE_REJECTED"), "message": StringSchema(), "admission": ref("HarnessTextRunAdmission")}, "code", "message", "admission")}, "error")
	paths["/runtime/projects/{projectID}/text-revision-runs"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)["409"].(domain.Row)["content"] = domain.Row{"application/json": domain.Row{"schema": domain.Row{"oneOf": []domain.Row{ref("HarnessTextCreateRejected"), ref("HarnessTextError")}}}}
	paths["/runtime/projects/{projectID}/text-revision-run-admissions/{runID}"] = domain.Row{"get": operation("Read durable rejection of the original complete create request; 404 is unknown", "", "HarnessTextRunAdmission", "200")}
	base := "/runtime/runs/{runID}/text-revision-proposals"
	paths[base] = domain.Row{"get": operation("List the original actor's proposal summaries", "", "HarnessTextProposalList", "200")}
	paths[base+"/{proposalID}"] = domain.Row{"get": operation("Read original full frozen proposal and unapproved command", "", "HarnessTextProposal", "200")}
	paths[base+"/{proposalID}/binding"] = domain.Row{"put": operation("Record explicit approval of exactly proposedCommand; never execute it", "HarnessTextBindRequest", "HarnessTextProposal", "200")}
	paths[base+"/{proposalID}/result"] = domain.Row{"post": operation("Observe authoritative original CommandLog/admission including later undo", "HarnessTextResultRequest", "HarnessTextResult", "200")}
}
