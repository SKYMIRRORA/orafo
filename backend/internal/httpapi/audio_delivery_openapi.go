package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
)

func registerAudioDeliveryOpenAPI(paths, schemas domain.Row) {
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	digest := func() domain.Row { return domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"} }
	revision := func() domain.Row { return domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991} }
	targets := briefTypeSchema(reflect.TypeOf(data.AudioDeliveryTargets{}))
	tp := targets["properties"].(domain.Row)
	for key, bounds := range map[string][2]float64{"integratedLufs": {-70, 0}, "toleranceLu": {0, 10}, "maxTruePeakDbtp": {-20, 0}} {
		tp[key] = nullable(domain.Row{"type": "number", "minimum": bounds[0], "maximum": bounds[1]})
	}
	targets["description"] = "Fixed user checks only; never normalization. All three keys are required and nullable. integratedLufs and toleranceLu must both be numbers or both null; no NaN/Infinity. A selected targetSource identifies the exact Brief revision and requirement."
	targets["oneOf"] = []domain.Row{{"properties": domain.Row{"integratedLufs": domain.Row{"type": "null"}, "toleranceLu": domain.Row{"type": "null"}}}, {"properties": domain.Row{"integratedLufs": domain.Row{"type": "number"}, "toleranceLu": domain.Row{"type": "number"}}}}
	schemas["AudioDeliveryTargets"] = targets
	request := briefTypeSchema(reflect.TypeOf(data.AudioDeliveryRequest{}))
	rp := request["properties"].(domain.Row)
	for _, key := range []string{"id", "actorId", "workspaceId", "branchId"} {
		rp[key] = UUIDSchema()
	}
	for _, key := range []string{"projectRevision", "branchHeadRevision", "timelineRevision"} {
		rp[key] = revision()
	}
	rp["expectedPlanDigest"] = digest()
	rp["expectedProfileDigest"] = digest()
	rp["targets"] = ref("AudioDeliveryTargets")
	schemas["AudioDeliveryTargetSource"] = obj(domain.Row{"kind": constant("brief"), "briefId": UUIDSchema(), "briefRevision": revision(), "requirementId": UUIDSchema()}, "kind", "briefId", "briefRevision", "requirementId")
	rp["targetSource"] = ref("AudioDeliveryTargetSource")
	request["description"] = "Maximum 16 KiB. All fields except targetSource required; duplicate/unknown/null identity keys rejected. Persist this exact semantic request before POST. Replay never recompiles a newer timeline."
	schemas["AudioDeliveryRequest"] = request
	profile := briefTypeSchema(reflect.TypeOf(domain.AudioRenderProfile{}))
	pp := profile["properties"].(domain.Row)
	pp["id"] = constant(domain.AudioRenderProfileV1)
	pp["rendererVersion"] = constant(domain.AudioRenderEngineV1)
	pp["probeSchemaVersion"] = domain.Row{"type": "integer", "const": 1}
	pp["measurementVersion"] = constant("orafo-ebur128-measure-v1")
	pp["encodingPolicy"] = constant("pcm-s24le-no-dither-v1")
	schemas["AudioDeliveryProfileV1"] = profile
	output := briefTypeSchema(reflect.TypeOf(domain.AudioRenderOutputV1{}))
	op := output["properties"].(domain.Row)
	for key, v := range map[string]string{"mode": "final", "container": "wav", "codec": "pcm_s24le", "channelLayout": "stereo", "normalization": "none", "ditherPolicy": "none-v1", "durationPolicy": "timeline-program-exact-ms-v1"} {
		op[key] = constant(v)
	}
	for key, v := range map[string]int{"sampleRate": 48000, "channels": 2, "bitsPerSample": 24, "timebase": 1000} {
		op[key] = domain.Row{"type": "integer", "const": v}
	}
	op["programDurationTick"] = domain.Row{"type": "integer", "minimum": 1, "maximum": 3600000}
	op["audioSampleCount"] = domain.Row{"type": "integer", "minimum": 48, "maximum": 172800000}
	schemas["AudioDeliveryOutputV1"] = output
	bus := briefTypeSchema(reflect.TypeOf(domain.RenderAudioV4{}))
	bp := bus["properties"].(domain.Row)
	bp["policyVersion"] = constant(domain.AudioRenderPolicyV1)
	bp["contributors"] = arr(ref("RenderAudioContributorV4"))
	// [2]float64 is serialized as a fixed pair, not an open JSON object.
	bp["gainRange"] = domain.Row{"type": "array", "items": numberSchema(), "minItems": 2, "maxItems": 2}
	bus["description"] = "Sample-exact independent audio bus. Envelopes may all be null; no video/V4 fade-admission requirement."
	schemas["AudioDeliveryBusV1"] = bus
	plan := briefTypeSchema(reflect.TypeOf(domain.AudioRenderPlanV1{}))
	pl := plan["properties"].(domain.Row)
	pl["kind"] = constant(domain.AudioRenderKindV1)
	pl["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	pl["compilerVersion"] = constant(domain.AudioRenderCompilerV1)
	pl["executionProfile"] = ref("AudioDeliveryProfileV1")
	pl["output"] = ref("AudioDeliveryOutputV1")
	pl["audio"] = ref("AudioDeliveryBusV1")
	schemas["AudioRenderPlanV1"] = plan
	response := briefTypeSchema(reflect.TypeOf(AudioDeliveryPlanResponse{}))
	pr := response["properties"].(domain.Row)
	pr["kind"] = constant(domain.AudioRenderKindV1)
	pr["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	pr["plan"] = ref("AudioRenderPlanV1")
	schemas["AudioDeliveryPlanResponse"] = response
	report := briefTypeSchema(reflect.TypeOf(media.AudioDeliveryReportV1{}))
	reportProperties := report["properties"].(domain.Row)
	reportProperties["profile"] = ref("AudioDeliveryProfileV1")
	reportProperties["kind"] = constant("audio-delivery-report")
	reportProperties["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	loudness := reportProperties["loudness"].(domain.Row)["properties"].(domain.Row)
	loudness["version"] = constant("orafo-ebur128-measure-v1")
	for _, field := range []string{"state", "integratedStatus", "rangeStatus"} {
		loudness[field] = domain.Row{"type": "string", "enum": []string{"measured", "silent", "too-short", "below-gate"}}
	}
	loudness["peakStatus"] = domain.Row{"type": "string", "enum": []string{"measured", "silent"}}
	schemas["AudioDeliveryReportV1"] = report
	check := briefTypeSchema(reflect.TypeOf(data.AudioDeliveryTargetCheck{}))
	checkProperties := check["properties"].(domain.Row)
	checkState := domain.Row{"type": "string", "enum": []string{"not-configured", "pending", "indeterminate", "pass", "fail"}}
	checkProperties["overall"] = checkState
	for _, field := range []string{"integratedLufs", "truePeakDbtp"} {
		checkProperties[field].(domain.Row)["properties"].(domain.Row)["status"] = checkState
	}
	check["description"] = "Compare raw measurement decimals with fixed request targets. pending/indeterminate/not-configured are never pass. Does not certify third-party platform compliance."
	schemas["AudioDeliveryTargetCheck"] = check
	receipt := briefTypeSchema(reflect.TypeOf(data.AudioDeliveryReceipt{}))
	rec := receipt["properties"].(domain.Row)
	rec["kind"] = constant(domain.AudioRenderKindV1)
	rec["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	rec["status"] = domain.Row{"type": "string", "enum": []string{"queued", "running", "succeeded", "failed", "cancelled"}}
	rec["request"] = ref("AudioDeliveryRequest")
	rec["output"] = ref("AudioDeliveryOutputV1")
	rec["report"] = nullable(ref("AudioDeliveryReportV1"))
	rec["targetCheck"] = ref("AudioDeliveryTargetCheck")
	schemas["AudioDeliveryReceipt"] = receipt
	rejected := briefTypeSchema(reflect.TypeOf(data.AudioDeliveryAdmissionRejection{}))
	rejectedProperties := rejected["properties"].(domain.Row)
	rejectedProperties["kind"] = constant("audio-render")
	rejectedProperties["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	rejectedProperties["state"] = constant("rejected")
	rejectedProperties["projectId"] = UUIDSchema()
	rejectedProperties["request"] = ref("AudioDeliveryRequest")
	rejectedProperties["code"] = domain.Row{"type": "string", "enum": []string{"audio_render_changed", "audio_render_unsupported", "invalid_argument"}}
	rejectedProperties["recordedAt"] = domain.Row{"type": "string", "format": "date-time"}
	schemas["AudioDeliveryAdmissionRejection"] = rejected
	schemas["AudioDeliveryAdmissionRejectedError"] = obj(domain.Row{"code": constant("audio_render_rejected"), "message": StringSchema(), "details": obj(domain.Row{"audioAdmission": ref("AudioDeliveryAdmissionRejection")}, "audioAdmission"), "requestId": StringSchema(), "retryable": domain.Row{"type": "boolean", "const": false}}, "code", "message", "details", "requestId", "retryable")
	cancel := briefTypeSchema(reflect.TypeOf(data.AudioDeliveryCancelRequest{}))
	cp := cancel["properties"].(domain.Row)
	cp["actorId"] = UUIDSchema()
	cp["workspaceId"] = UUIDSchema()
	cp["expectedPlanDigest"] = digest()
	schemas["AudioDeliveryCancelRequest"] = cancel
	success := func(schema string) domain.Row {
		return domain.Row{"description": "Original fixed audio identity; private no-store", "content": domain.Row{"application/json": domain.Row{"schema": ref(schema)}}}
	}
	operation := func(summary, successCode, schema string, body string) domain.Row {
		responses := domain.Row{successCode: success(schema)}
		for _, code := range []string{"400", "401", "403", "404", "409", "422", "503"} {
			responses[code] = domain.Row{"description": "Structured error; no implicit replacement request", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}
		}
		responses["409"] = domain.Row{"description": "Conflict or durable rejection. Only a matching audioAdmission rejection proves the exact request cannot be admitted; 404/network/5xx remain unknown.", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("Error"), ref("AudioDeliveryAdmissionRejectedError")}}}}}
		o := domain.Row{"summary": summary, "responses": responses}
		if body != "" {
			o["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(body)}}}
		}
		return o
	}
	get := operation("Compile read-only sample-exact audio plan from authorized SHA-verified originals; no video/font dependencies", "200", "AudioDeliveryPlanResponse", "")
	params := []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	for _, key := range []string{"projectRevision", "branchHeadRevision", "timelineRevision"} {
		params = append(params, domain.Row{"name": key, "in": "query", "schema": revision()})
	}
	get["parameters"] = params
	paths["/projects/{projectID}/audio-render-plan"] = domain.Row{"get": get}
	paths["/projects/{projectID}/audio-renders"] = domain.Row{"post": operation("Accept stable actor/workspace UUID with fixed snapshot, revisions, profile and explicit targets; repeat returns original receipt", "202", "AudioDeliveryReceipt", "AudioDeliveryRequest")}
	read := operation("Read the original actor's audio record only; 404 does not prove an in-flight submission failed", "200", "AudioDeliveryReceipt", "")
	read["parameters"] = []domain.Row{{"name": "exportID", "in": "path", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/audio-renders/{exportID}"] = domain.Row{"get": read}
	cancelOperation := operation("Cancel only this exact fixed audio request; terminal states are preserved and repeated cancellation is idempotent", "200", "AudioDeliveryReceipt", "AudioDeliveryCancelRequest")
	cancelOperation["parameters"] = []domain.Row{{"name": "exportID", "in": "path", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/audio-renders/{exportID}/cancel"] = domain.Row{"post": cancelOperation}
	proof := briefTypeSchema(reflect.TypeOf(domain.DeliveryAudioProof{}))
	proofProperties := proof["properties"].(domain.Row)
	proofProperties["report"] = ref("AudioDeliveryReportV1")
	proofProperties["targetSource"] = ref("AudioDeliveryTargetSource")
	proofProperties["targets"] = ref("AudioDeliveryTargets")
	proofProperties["targetCheck"] = ref("AudioDeliveryTargetCheck")
	schemas["DeliveryAudioProof"] = proof
	schemas["AudioDeliverySourceVerification"] = obj(domain.Row{"verified": domain.Row{"type": "boolean", "const": true}, "source": ref("DeliverySourceSummary"), "checkedAt": domain.Row{"type": "string", "format": "date-time"}, "note": StringSchema()}, "verified", "source", "checkedAt", "note")
	sourceOperation := operation("Verify actual source SHA and fixed audio input graph for delivery without creating a ZIP or revision", "200", "AudioDeliverySourceVerification", "")
	sourceOperation["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "audioRenderID", "in": "path", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/delivery/audio-source/{audioRenderID}"] = domain.Row{"get": sourceOperation}
	refineAudioBindingSchemas(paths)
	refineAudioBindingSchemas(schemas)
}

// Refine only newly introduced fields, including the command payload's inline
// copy of BriefDocument, without changing historical video contracts.
func refineAudioBindingSchemas(value any) {
	switch v := value.(type) {
	case domain.Row:
		if p, ok := v["properties"].(domain.Row); ok {
			if p["audioTargets"] != nil {
				p["audioTargets"] = nullable(ref("AudioDeliveryTargets"))
			}
			if p["audioRenderId"] != nil {
				p["audioRenderId"] = UUIDSchema()
				if p["audio"] != nil {
					p["audio"] = nullable(ref("DeliveryAudioProof"))
				}
			}
		}
		for _, child := range v {
			refineAudioBindingSchemas(child)
		}
	case []domain.Row:
		for _, child := range v {
			refineAudioBindingSchemas(child)
		}
	case []any:
		for _, child := range v {
			refineAudioBindingSchemas(child)
		}
	}
}
