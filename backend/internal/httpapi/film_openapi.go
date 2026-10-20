package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerFilmPayloads(m map[string]domain.Row) {
	m[domain.FilmStepApply] = obj(domain.Row{"request": ref("FilmStepRequestV1"), "plan": ref("FilmStepPlanV1")}, "request", "plan")
}
func registerFilmOpenAPI(paths, schemas domain.Row) {
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	version := domain.Row{"type": "integer", "const": 1}
	digest := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	for name, v := range map[string]any{
		"FilmEntityRefV1": domain.FilmEntityRefV1{}, "FilmRevisionRefV1": domain.FilmRevisionRefV1{}, "FilmUsageRefV1": domain.FilmUsageRefV1{}, "FilmSpeechSelectionV1": domain.FilmSpeechSelectionV1{}, "FilmSourceSelectionV1": domain.FilmSourceSelectionV1{}, "FilmSourceDependenciesV1": domain.FilmSourceDependenciesV1{}, "FilmIdentityV1": domain.FilmIdentityV1{}, "FrozenFilmSourceV1": domain.FrozenFilmSourceV1{}, "FilmStepRequestV1": domain.FilmStepRequestV1{}, "FilmStepPlanV1": domain.FilmStepPlanV1{}, "FilmStepPreviewV1": domain.FilmStepPreviewV1{}, "FilmContextV1": domain.FilmContextV1{}, "FilmStepAcceptedReceiptV1": domain.FilmStepAcceptedReceiptV1{}, "FilmStepRejectedReceiptV1": domain.FilmStepRejectedReceiptV1{}, "FilmStepNotFoundReceiptV1": domain.FilmStepNotFoundReceiptV1{}, "FilmCommandIdentityV1": domain.FilmCommandIdentityV1{}, "FilmResourceVersionV1": domain.FilmResourceVersionV1{}, "HarnessFilmRequest": harness.CreateFilmRunRequest{}, "HarnessFilmSelection": harness.FilmSelectionV1{},
	} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(v))
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	for _, name := range []string{"FilmSourceSelectionV1", "FrozenFilmSourceV1", "FilmStepRequestV1", "FilmStepPlanV1", "FilmContextV1", "FilmStepAcceptedReceiptV1", "FilmStepRejectedReceiptV1", "FilmStepNotFoundReceiptV1", "HarnessFilmRequest", "HarnessFilmSelection"} {
		props(name)["schemaVersion"] = version
	}
	s := props("FilmSourceSelectionV1")
	s["shot"] = nullable(ref("FilmEntityRefV1"))
	s["usage"] = nullable(ref("FilmUsageRefV1"))
	variants := []domain.Row{}
	for _, kind := range domain.FilmOperationKinds() {
		input, _ := domain.FilmOperationInput(kind)
		in := briefTypeSchema(reflect.TypeOf(input).Elem())
		if kind == "reference-confirm" {
			in["properties"].(domain.Row)["decision"] = domain.Row{"type": "string", "enum": []string{"confirmed", "rejected"}}
		}
		if kind == "transcript-start" {
			ip := in["properties"].(domain.Row)
			ip["granularity"] = domain.Row{"type": "string", "enum": []string{"sentence", "word"}}
			ip["sourceRange"].(domain.Row)["properties"].(domain.Row)["timebase"] = domain.Row{"type": "integer", "const": 1000}
		}
		if kind == "transcript-correct" {
			in = transcriptCorrectionSchema("transcriptId", true)
			schemas["FilmTranscriptCorrectInputV1"] = in
		}
		variants = append(variants, obj(domain.Row{"kind": constant(kind), "target": ref("FilmEntityRefV1"), "input": in}, "kind", "target", "input"))
	}
	schemas["FilmStepOperationV1"] = domain.Row{"oneOf": variants}
	request := props("FilmStepRequestV1")
	request["source"] = ref("FilmSourceSelectionV1")
	request["operation"] = ref("FilmStepOperationV1")
	plan := props("FilmStepPlanV1")
	plan["kind"] = constant("film-step-plan")
	plan["compilerVersion"] = constant(domain.FilmStepCompiler)
	plan["request"] = ref("FilmStepRequestV1")
	plan["source"] = ref("FrozenFilmSourceV1")
	plan["digest"] = digest
	plan["expectedRevisions"] = domain.Row{"type": "object", "additionalProperties": intSchema()}
	plan["changes"] = schemas["CommandResult"].(domain.Row)["properties"].(domain.Row)["changes"]
	plan["readResources"] = arr(ref("FilmResourceVersionV1"))
	preview := props("FilmStepPreviewV1")
	preview["request"] = ref("FilmStepRequestV1")
	preview["plan"] = ref("FilmStepPlanV1")
	preview["expectedRevisions"] = plan["expectedRevisions"]
	semantic := []domain.Row{}
	for _, v := range CommandSchema()["oneOf"].([]domain.Row) {
		p := v["properties"].(domain.Row)
		if p["type"].(domain.Row)["const"] == domain.FilmStepApply {
			delete(p, "editLeases")
			semantic = append(semantic, v)
		}
	}
	schemas["FilmSemanticCommandV1"] = domain.Row{"oneOf": semantic}
	for _, name := range []string{"FilmStepAcceptedReceiptV1", "FilmStepRejectedReceiptV1", "FilmStepNotFoundReceiptV1"} {
		p := props(name)
		p["kind"] = constant("film-step-command")
		if name == "FilmStepNotFoundReceiptV1" {
			p["state"] = constant("not_found")
			p["identity"] = ref("FilmCommandIdentityV1")
			continue
		}
		p["request"] = ref("FilmSemanticCommandV1")
		p["requestHash"] = digest
		if name == "FilmStepAcceptedReceiptV1" {
			p["state"] = constant("accepted")
			p["result"] = ref("CommandResult")
			p["undoneBy"] = nullable(UUIDSchema())
		} else {
			p["state"] = constant("rejected")
			p["code"] = domain.Row{"type": "string", "enum": []string{"film_source_changed", "film_step_conflict", "film_step_invalid"}}
			p["retryable"] = domain.Row{"type": "boolean", "const": false}
		}
	}
	schemas["FilmStepReceiptV1"] = domain.Row{"oneOf": []domain.Row{ref("FilmStepAcceptedReceiptV1"), ref("FilmStepRejectedReceiptV1"), ref("FilmStepNotFoundReceiptV1")}}
	schemas["FilmStepRejectedErrorV1"] = obj(domain.Row{"code": constant("film_step_rejected"), "message": StringSchema(), "retryable": domain.Row{"type": "boolean", "const": false}, "requestId": StringSchema(), "details": obj(domain.Row{"filmStepAdmission": ref("FilmStepRejectedReceiptV1")}, "filmStepAdmission")}, "code", "message", "retryable", "requestId", "details")
	ctx := props("FilmContextV1")
	ctx["identity"] = ref("FilmIdentityV1")
	readiness := ctx["readiness"].(domain.Row)["properties"].(domain.Row)
	readiness["items"].(domain.Row)["items"].(domain.Row)["properties"].(domain.Row)["code"] = domain.Row{"type": "string", "enum": []string{"missing_shot", "source_changed", "missing_picture", "missing_usage", "human_review_required", "voice_unadopted", "unknown_run", "pending_run", "caption_review_required", "usage_review_required", "unknown_transcription", "pending_transcription"}}
	ctx["renderHint"] = domain.Row{"oneOf": []domain.Row{obj(domain.Row{"renderVersion": domain.Row{"type": "integer", "const": 2}, "previewKind": constant("program")}, "renderVersion", "previewKind"), obj(domain.Row{"renderVersion": domain.Row{"type": "integer", "const": 3}, "previewKind": constant("program-v3")}, "renderVersion", "previewKind"), obj(domain.Row{"renderVersion": domain.Row{"type": "integer", "const": 4}, "previewKind": constant("program-v4")}, "renderVersion", "previewKind"), obj(domain.Row{"renderVersion": domain.Row{"type": "integer", "const": 5}, "previewKind": constant("program-v5")}, "renderVersion", "previewKind")}}
	op := func(summary, body, response, status string) domain.Row {
		r := domain.Row{status: domain.Row{"description": summary, "content": domain.Row{"application/json": domain.Row{"schema": ref(response)}}}}
		for _, code := range []string{"400", "401", "403", "404", "409", "500", "503"} {
			r[code] = domain.Row{"description": "Ordinary error, never inferred as durable rejection or permission to resend", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}
		}
		v := domain.Row{"summary": summary, "responses": r}
		if body != "" {
			v["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return v
	}
	contextOp := op("Read current film source and existing objects without mutation", "", "FilmContextV1", "200")
	contextOp["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/scripts/{scriptID}/film-context"] = domain.Row{"get": contextOp}
	paths["/projects/{projectID}/film/step-preview"] = domain.Row{"post": op("Rollback-only deterministic preview of one bounded operation; no command/event/provider dispatch", "FilmStepRequestV1", "FilmStepPreviewV1", "200")}
	receiptOp := op("Read exact original semantic receipt; explicit not_found never auto-resends", "", "FilmStepReceiptV1", "200")
	receiptOp["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/film/commands/{commandID}"] = domain.Row{"get": receiptOp}
	registerHarnessFilmOpenAPI(paths, schemas, op)
}

func registerHarnessFilmOpenAPI(paths, schemas domain.Row, op func(string, string, string, string) domain.Row) {
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	version := domain.Row{"type": "integer", "const": 1}
	digest := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	video := obj(domain.Row{"durationSeconds": intSchema(), "resolution": StringSchema(), "ratio": StringSchema(), "model": StringSchema()}, "durationSeconds", "resolution", "ratio")
	generation := []domain.Row{obj(domain.Row{"kind": constant("direction-image"), "target": ref("FilmEntityRefV1"), "prompt": StringSchema(), "size": StringSchema()}, "kind", "target", "prompt", "size"), obj(domain.Row{"kind": constant("shot-image"), "prompt": StringSchema(), "size": StringSchema(), "imageBinding": ref("FilmRevisionRefV1")}, "kind", "prompt", "size"), obj(domain.Row{"kind": constant("shot-video"), "prompt": StringSchema(), "imageBinding": ref("FilmRevisionRefV1"), "video": video}, "kind", "prompt", "imageBinding", "video"), obj(domain.Row{"kind": constant("speech-segment"), "target": ref("FilmEntityRefV1"), "speech": ref("FilmSpeechSelectionV1"), "readingId": StringSchema(), "expectedAudioDigest": digest}, "kind", "target", "speech", "readingId", "expectedAudioDigest"), obj(domain.Row{"kind": constant("speech-assembly"), "target": ref("FilmEntityRefV1"), "document": ref("FilmRevisionRefV1")}, "kind", "target", "document")}
	schemas["HarnessFilmGenerationV1"] = domain.Row{"oneOf": generation}
	props("HarnessFilmRequest")["source"] = ref("FilmSourceSelectionV1")
	props("HarnessFilmRequest")["generation"] = ref("HarnessFilmGenerationV1")
	s := props("HarnessFilmSelection")
	s["kind"] = constant("harness-film-selection")
	s["request"] = ref("HarnessFilmRequest")
	s["source"] = ref("FrozenFilmSourceV1")
	s["scope"] = ref("HarnessStoryOutlineIdentity")
	delete(s, "configurationId")
	required := schemas["HarnessFilmSelection"].(domain.Row)["required"].([]string)
	next := []string{}
	for _, k := range required {
		if k != "configurationId" {
			next = append(next, k)
		}
	}
	schemas["HarnessFilmSelection"].(domain.Row)["required"] = next
	variants := []domain.Row{}
	for _, state := range []string{"accepted", "rejected", "not_found"} {
		p := domain.Row{"kind": constant("harness-film-run-admission"), "schemaVersion": version, "state": constant(state), "scope": ref("HarnessStoryOutlineIdentity"), "runId": UUIDSchema(), "request": ref("HarnessFilmRequest"), "requestHash": digest, "inputDigest": digest, "code": StringSchema(), "message": StringSchema(), "recordedAt": domain.Row{"type": "string", "format": "date-time"}}
		if state == "accepted" {
			p["code"] = constant("FILM_RUN_ACCEPTED")
		}
		if state == "rejected" {
			p["code"] = domain.Row{"type": "string", "enum": []string{"FILM_SOURCE_CHANGED", "FILM_GENERATION_INVALID"}}
			p["inputDigest"] = constant("")
		}
		if state == "not_found" {
			p["request"] = domain.Row{"type": "null"}
			p["requestHash"] = constant("")
			p["inputDigest"] = constant("")
			p["recordedAt"] = domain.Row{"type": "null"}
			p["code"] = constant("FILM_RUN_NOT_FOUND")
		}
		name := "HarnessFilmAdmission" + map[string]string{"accepted": "Accepted", "rejected": "Rejected", "not_found": "NotFound"}[state]
		schemas[name] = obj(p, "kind", "schemaVersion", "state", "scope", "runId", "request", "requestHash", "inputDigest", "code", "message", "recordedAt")
		variants = append(variants, ref(name))
	}
	schemas["HarnessFilmAdmission"] = domain.Row{"oneOf": variants}
	base := schemas["HarnessStoryOutlineRun"].(domain.Row)
	run := obj(domain.Row{}, "id", "sessionId", "scope", "goal", "modality", "mode", "state", "revision", "planRevision", "budget", "step", "result", "prompt", "createdAt", "updatedAt", "filmSelection")
	for k, v := range base["properties"].(domain.Row) {
		run["properties"].(domain.Row)[k] = v
	}
	delete(run["properties"].(domain.Row), "storyOutlineSelection")
	rp := run["properties"].(domain.Row)
	rp["filmSelection"] = ref("HarnessFilmSelection")
	rp["modality"] = domain.Row{"type": "string", "enum": []string{"image", "video", "speech", "audio_assembly"}}
	rp["mode"] = StringSchema()
	rp["budget"] = props("HarnessFilmRequest")["budget"]
	rp["size"] = StringSchema()
	for _, key := range []string{"video", "speech", "speechSegment", "speechAssembly", "imageEdit"} {
		rp[key] = domain.Row{"type": "object", "additionalProperties": true}
	}
	rp["referenceInputs"] = domain.Row{"type": "array", "items": domain.Row{"type": "object", "additionalProperties": true}}
	rp["prompt"] = domain.Row{"type": "object", "additionalProperties": true}
	rp["result"] = domain.Row{"type": "object", "additionalProperties": true}
	rp["createdAt"] = domain.Row{"type": "string", "format": "date-time"}
	rp["updatedAt"] = rp["createdAt"]
	schemas["HarnessFilmRun"] = run
	schemas["HarnessFilmCreated"] = obj(domain.Row{"run": ref("HarnessFilmRun"), "admission": ref("HarnessFilmAdmissionAccepted")}, "run", "admission")
	schemas["HarnessFilmError"] = obj(domain.Row{"error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}, "error")
	schemas["HarnessFilmCreateRejected"] = obj(domain.Row{"error": obj(domain.Row{"code": constant("FILM_CREATE_REJECTED"), "message": StringSchema(), "admission": ref("HarnessFilmAdmissionRejected")}, "code", "message", "admission")}, "error")
	create := op("Freeze one actual film source and reuse the existing Run/outbox/Temporal admission", "HarnessFilmRequest", "HarnessFilmCreated", "202")
	get := op("Read original film Run admission in current scope; no automatic retry", "", "HarnessFilmAdmission", "200")
	for _, operation := range []domain.Row{create, get} {
		for code, r := range operation["responses"].(domain.Row) {
			if code != "200" && code != "202" {
				r.(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"] = ref("HarnessFilmError")
			}
		}
	}
	create["responses"].(domain.Row)["409"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"] = domain.Row{"oneOf": []domain.Row{ref("HarnessFilmError"), ref("HarnessFilmCreateRejected")}}
	paths["/runtime/projects/{projectID}/film-runs"] = domain.Row{"post": create}
	paths["/runtime/projects/{projectID}/branches/{branchID}/film-run-admissions/{runID}"] = domain.Row{"get": get}
}
