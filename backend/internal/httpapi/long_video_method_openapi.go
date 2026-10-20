package httpapi

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerLongVideoMethodOpenAPI(paths, schemas domain.Row) {
	b := researchSchemaBuilder{schemas: schemas}
	for name, v := range map[string]any{
		"LongVideoMethodExecutionV1": domain.LongVideoMethodExecutionV1{}, "LongVideoMethodTranscriptRefV1": domain.LongVideoMethodTranscriptRefV1{}, "LongVideoMethodSourceSelectionV1": domain.LongVideoMethodSourceSelectionV1{}, "LongVideoMethodSourceV1": domain.LongVideoMethodSourceV1{}, "LongVideoMethodSourcePreviewRequestV1": domain.LongVideoMethodSourcePreviewRequestV1{}, "LongVideoMethodInputV1": domain.LongVideoMethodInputV1{}, "LongVideoMethodProtectedRangeV1": domain.LongVideoMethodProtectedRangeV1{}, "LongVideoMethodEntryV1": domain.LongVideoMethodEntryV1{}, "LongVideoMethodVariantV1": domain.LongVideoMethodVariantV1{}, "LongVideoMethodShortV1": domain.LongVideoMethodShortV1{}, "LongVideoMethodProposalV1": domain.LongVideoMethodProposalV1{}, "LongVideoMethodReviewV1": domain.LongVideoMethodReviewV1{}, "LongVideoMethodActionV1": domain.LongVideoMethodActionV1{}, "LongVideoMethodInvocationRequestV1": harness.LongVideoMethodInvocationRequestV1{}, "CreateLongVideoMethodInvocationV1": harness.CreateLongVideoMethodInvocationV1{}, "LongVideoMethodSelectionV1": harness.LongVideoMethodSelectionV1{}, "LongVideoMethodPreviewV1": harness.LongVideoMethodPreviewV1{}, "LongVideoMethodAdmissionV1": harness.LongVideoMethodAdmissionV1{}, "LongVideoMethodCandidateV1": harness.LongVideoMethodCandidateV1{}, "LongVideoMethodRecordV1": data.LongVideoMethodRecordV1{}, "LongVideoMethodScopeV1": data.LongVideoMethodScopeV1{}, "LongVideoMethodReceiptV1": data.LongVideoMethodReceiptV1{}, "LongVideoMethodAdoptionPlanV1": data.LongVideoMethodAdoptionPlanV1{}, "LongVideoMethodAdoptHTTPV1": LongVideoMethodAdoptHTTPV1{}, "LongVideoMethodDraftPreviewV1": data.LongVideoMethodDraftPreviewV1{}, "LongVideoPlanV1": domain.LongVideoPlanV1{}, "LongVideoPayloadV1": domain.LongVideoPayloadV1{},
	} {
		schemas[name] = b.structure(reflect.TypeOf(v))
	}
	props := func(n string) domain.Row { return schemas[n].(domain.Row)["properties"].(domain.Row) }
	constant := func(v any) domain.Row { return domain.Row{"const": v} }
	enum := func(v ...string) domain.Row { return domain.Row{"type": "string", "enum": v} }
	integer := func(min, max int) domain.Row { return domain.Row{"type": "integer", "minimum": min, "maximum": max} }
	array := func(item domain.Row, min, max int) domain.Row {
		return domain.Row{"type": "array", "items": item, "minItems": min, "maxItems": max}
	}
	sha := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	text := func(max int) domain.Row { return domain.Row{"type": "string", "minLength": 1, "maxLength": max} }
	for _, n := range []string{"LongVideoMethodExecutionV1", "LongVideoMethodSourcePreviewRequestV1", "LongVideoMethodProposalV1", "LongVideoMethodInvocationRequestV1", "LongVideoMethodSelectionV1", "LongVideoMethodPreviewV1", "LongVideoMethodAdmissionV1", "LongVideoMethodCandidateV1", "LongVideoMethodRecordV1", "LongVideoMethodReceiptV1", "LongVideoMethodAdoptionPlanV1", "LongVideoMethodDraftPreviewV1", "LongVideoPlanV1"} {
		props(n)["schemaVersion"] = constant(1)
	}
	props("LongVideoMethodExecutionV1")["adapter"] = constant(domain.LongVideoMethodProfileV1)
	props("LongVideoMethodExecutionV1")["packageSHA256"] = sha
	props("LongVideoMethodSourceSelectionV1")["transcripts"] = array(ref("LongVideoMethodTranscriptRefV1"), 1, 16)
	props("LongVideoMethodSourcePreviewRequestV1")["transcriptIds"] = array(UUIDSchema(), 1, 16)
	props("LongVideoMethodTranscriptRefV1")["revision"] = domain.Row{"type": "integer", "minimum": 1}
	props("LongVideoMethodTranscriptRefV1")["contentSHA256"] = sha
	input := props("LongVideoMethodInputV1")
	input["count"] = integer(1, 3)
	input["minDurationTick"] = integer(5000, 180000)
	input["maxDurationTick"] = integer(5000, 180000)
	input["formats"] = array(enum("horizontal", "vertical"), 1, 2)
	input["protectedRanges"] = array(ref("LongVideoMethodProtectedRangeV1"), 0, 20)
	input["maxOutputTokens"] = integer(1024, 16384)
	input["maxDurationSeconds"] = integer(60, 14400)
	input["goal"], input["targetAudience"] = text(2000), text(500)
	input["formats"].(domain.Row)["uniqueItems"] = true
	props("LongVideoMethodProtectedRangeV1")["startTick"] = integer(0, 3600000)
	props("LongVideoMethodProtectedRangeV1")["endTick"] = integer(1, 3600000)
	props("LongVideoMethodProtectedRangeV1")["reason"] = text(500)
	props("LongVideoMethodProposalV1")["shorts"] = array(ref("LongVideoMethodShortV1"), 1, 3)
	props("LongVideoMethodProposalV1")["title"] = text(120)
	short := props("LongVideoMethodShortV1")
	short["key"] = domain.Row{"type": "string", "pattern": "^s[1-3]$"}
	short["title"], short["coverTitle"], short["hook"], short["reason"] = text(120), text(120), text(500), text(1000)
	short["coverSourceTick"] = integer(0, 3600000)
	short["entries"] = array(ref("LongVideoMethodEntryV1"), 1, 40)
	short["variants"] = array(ref("LongVideoMethodVariantV1"), 1, 2)
	short["bRollSuggestions"] = array(text(500), 0, 5)
	entry := props("LongVideoMethodEntryV1")
	entry["key"] = domain.Row{"type": "string", "pattern": "^e([1-9]|[1-3][0-9]|40)$"}
	entry["segmentId"] = UUIDSchema()
	entry["sourceStartTick"], entry["sourceEndTick"] = integer(0, 3600000), integer(1, 3600000)
	entry["captionText"], entry["reason"] = text(4000), text(500)
	props("LongVideoMethodVariantV1")["format"] = enum("vertical", "horizontal")
	for _, n := range []string{"sourceDigest", "previewDigest"} {
		props("LongVideoMethodReviewV1")[n] = sha
	}
	for _, n := range []string{"cutListeningConfirmed", "contextConfirmed"} {
		props("LongVideoMethodReviewV1")[n] = constant(true)
	}
	props("LongVideoMethodRecordV1")["candidate"] = nullable(ref("LongVideoMethodCandidateV1"))
	props("LongVideoMethodRecordV1")["runState"] = enum("queued", "running", "waiting_input", "waiting_approval", "waiting_external", "pausing", "paused", "interrupted", "cancel_requested", "succeeded", "failed", "cancelled")
	props("LongVideoMethodReceiptV1")["state"] = enum("applied", "rejected", "not_found")
	props("LongVideoMethodAdmissionV1")["state"] = enum("accepted", "rejected", "not_found")
	props("LongVideoMethodRecordV1")["control"] = enum("", "pause", "cancel")
	// This complete method command is accepted only by the dedicated reviewed
	// adoption transaction. Keep the public generic Command schema closed.
	for _, variant := range CommandSchema()["oneOf"].([]domain.Row) {
		if variant["properties"].(domain.Row)["type"].(domain.Row)["const"] != "entity.create" {
			continue
		}
		raw, _ := json.Marshal(variant)
		var command map[string]any
		if e := json.Unmarshal(raw, &command); e != nil {
			panic(e)
		}
		p := command["properties"].(map[string]any)
		p["type"] = constant("longVideo.program.apply")
		p["payload"] = ref("LongVideoPayloadV1")
		schemas["LongVideoProgramCommandV1"] = command
	}
	props("LongVideoPlanV1")["command"] = ref("LongVideoProgramCommandV1")
	props("LongVideoMethodReceiptV1")["command"] = ref("LongVideoProgramCommandV1")
	common := domain.Row{"schemaVersion": constant(1), "invocationId": UUIDSchema(), "branchId": UUIDSchema(), "messageId": UUIDSchema(), "expectedRevision": domain.Row{"type": "integer", "minimum": 1}, "draftRevision": domain.Row{"type": "integer", "minimum": 0}, "draftDigest": StringSchema()}
	variants := []domain.Row{}
	for _, kind := range []string{"save", "review", "adopt", "pause", "resume", "cancel"} {
		p := domain.Row{}
		req := []string{}
		for _, k := range []string{"schemaVersion", "invocationId", "branchId", "messageId", "expectedRevision", "draftRevision", "draftDigest"} {
			p[k] = common[k]
			req = append(req, k)
		}
		p["kind"] = constant(kind)
		req = append(req, "kind")
		if kind == "save" {
			p["origin"] = enum("model-candidate", "manual-after-failed")
			p["draft"] = ref("LongVideoMethodProposalV1")
			req = append(req, "origin", "draft")
		}
		if kind == "review" || kind == "adopt" {
			p["draftRevision"] = domain.Row{"type": "integer", "minimum": 1}
			p["draftDigest"] = sha
		}
		if kind == "review" {
			p["review"] = ref("LongVideoMethodReviewV1")
			req = append(req, "review")
		}
		variants = append(variants, obj(p, req...))
	}
	schemas["LongVideoMethodActionV1"] = domain.Row{"oneOf": variants}
	lock := methodDependencyLockSchemaLongVideo()
	schemas["LongVideoMethodDependencyLockV1"] = lock
	props("LongVideoMethodSelectionV1")["dependencyLock"] = ref("LongVideoMethodDependencyLockV1")
	post := func(path, in, out string) {
		paths[path] = domain.Row{"post": domain.Row{"requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(in)}}}, "responses": domain.Row{"200": domain.Row{"description": "Original typed preview or durable receipt; inspect state", "content": domain.Row{"application/json": domain.Row{"schema": ref(out)}}}, "403": domain.Row{"description": "Current authority denied"}, "409": domain.Row{"description": "Source, saved draft or method changed"}}}}
	}
	get := func(path, out string) {
		paths[path] = domain.Row{"get": domain.Row{"parameters": []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Original typed record; not_found does not prove non-submission", "content": domain.Row{"application/json": domain.Row{"schema": ref(out)}}}, "403": domain.Row{"description": "Current authority denied"}}}}
	}
	const base = "/projects/{projectID}/long-video-methods"
	const inv = base + "/invocations/{invocationID}"
	post(base+"/source-preview", "LongVideoMethodSourcePreviewRequestV1", "LongVideoMethodSourceV1")
	post(base+"/preview", "LongVideoMethodInvocationRequestV1", "LongVideoMethodPreviewV1")
	post(base+"/invocations", "CreateLongVideoMethodInvocationV1", "LongVideoMethodAdmissionV1")
	get(inv+"/admission", "LongVideoMethodAdmissionV1")
	get(inv, "LongVideoMethodRecordV1")
	get(inv+"/receipts/{messageID}", "LongVideoMethodReceiptV1")
	post(inv+"/actions", "LongVideoMethodActionV1", "LongVideoMethodReceiptV1")
	post(inv+"/adoption-preview", "LongVideoMethodActionV1", "LongVideoMethodAdoptionPlanV1")
	post(inv+"/adopt", "LongVideoMethodAdoptHTTPV1", "LongVideoMethodReceiptV1")
	registerLongVideoCoverOpenAPI(paths, schemas)
	registerLongVideoPackageOpenAPI(paths, schemas)
	registerLongVideoHistoryOpenAPI(paths, schemas)
}
func methodDependencyLockSchemaLongVideo() domain.Row {
	lock := methodLockLongVideoSchemaBase()
	return lock
}
func methodLockLongVideoSchemaBase() domain.Row {
	lock := characterTypeSchema(reflect.TypeOf(harness.MethodDependencyLock{}))
	skill := lock["properties"].(domain.Row)["skill"].(domain.Row)
	props := skill["properties"].(domain.Row)
	delete(props, "execution")
	props["domainExecution"] = obj(domain.Row{"schemaVersion": domain.Row{"const": 1}, "kind": domain.Row{"const": "long-video-recut"}, "longVideo": ref("LongVideoMethodExecutionV1")}, "schemaVersion", "kind", "longVideo")
	skill["required"] = append(skill["required"].([]string), "domainExecution")
	return lock
}
