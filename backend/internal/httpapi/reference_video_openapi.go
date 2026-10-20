package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/media"
	"reflect"
)

func registerReferenceVideoOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{"ReferenceVideoMethodSelectionV1": harness.ReferenceVideoMethodSelectionV1{}, "ReferenceVideoHistoryV1": harness.ReferenceVideoHistoryV1{}, "ReferenceVideoHistoryEntryV1": harness.ReferenceVideoHistoryEntryV1{}, "ReferenceVideoOperationEntryV1": harness.ReferenceVideoOperationEntryV1{}, "ReferenceVideoOperationsV1": harness.ReferenceVideoOperationsV1{}, "ReferenceVideoSourceSelectionV1": domain.ReferenceVideoSourceSelectionV1{}, "ReferenceVideoSourceV1": domain.ReferenceVideoSourceV1{}, "ReferenceVideoBudgetV1": domain.ReferenceVideoBudgetV1{}, "ReferenceVideoAnalysisRequestV1": domain.ReferenceVideoAnalysisRequestV1{}, "ReferenceVideoInspectionV1": media.ReferenceVideoInspectionV1{}, "ReferenceVideoAnalysisV1": media.ReferenceVideoAnalysisV1{}, "CreateReferenceVideoAnalysisV1": harness.CreateReferenceVideoAnalysisV1{}, "ReferenceVideoAdmissionV1": harness.ReferenceVideoAdmissionV1{}, "ReferenceVideoViewV1": harness.ReferenceVideoViewV1{}, "ReferenceVideoControlV1": harness.ReferenceVideoControlV1{}, "ReferenceVideoControlReceiptV1": harness.ReferenceVideoControlReceiptV1{}, "ReferenceVideoPurposeV1": domain.ReferenceVideoPurposeV1{}, "ReferenceVideoBoundaryInputV1": harness.ReferenceVideoBoundaryInputV1{}, "ReferenceVideoBoundariesV1": domain.ReferenceVideoBoundariesV1{}, "ReferenceVideoSelectionV1": media.ReferenceVideoSelectionV1{},
		"ReferenceVideoFramePinV1": domain.ReferenceVideoFramePinV1{}, "ReferenceVideoObservationFieldV1": domain.ReferenceVideoObservationFieldV1{}, "ReferenceVideoObservationV1": domain.ReferenceVideoObservationV1{}, "ReferenceVideoShotDraftV1": domain.ReferenceVideoShotDraftV1{}, "ReferenceVideoReviewSegmentV1": domain.ReferenceVideoReviewSegmentV1{}, "ReferenceVideoReviewDocumentV1": domain.ReferenceVideoReviewDocumentV1{}, "ReferenceVideoReviewViewV1": harness.ReferenceVideoReviewViewV1{}, "ReferenceVideoReviewWriteV1": domain.ReferenceVideoReviewWriteV1{}, "ReferenceVideoReviewReceiptV1": data.ReferenceVideoReviewReceiptV1{},
		"ReferenceVideoShotPlacementV1": domain.ReferenceVideoShotPlacementV1{}, "ReferenceVideoAdoptionRequestV1": domain.ReferenceVideoAdoptionRequestV1{}, "ReferenceVideoAdoptionItemV1": domain.ReferenceVideoAdoptionItemV1{}, "ReferenceVideoAdoptionPlanV1": domain.ReferenceVideoAdoptionPlanV1{}, "ReferenceVideoAdoptionSubmitV1": domain.ReferenceVideoAdoptionSubmitV1{}, "ReferenceVideoAdoptionReceiptV1": data.ReferenceVideoAdoptionReceiptV1{}, "ReferenceVideoSoundRequestV1": domain.ReferenceVideoSoundRequestV1{}, "ReferenceVideoSoundStartV1": domain.ReferenceVideoSoundStartV1{}, "ReferenceVideoSoundCorrectV1": domain.ReferenceVideoSoundCorrectV1{}, "ReferenceVideoSoundRangeV1": domain.ReferenceVideoSoundRangeV1{}, "ReferenceVideoSoundPlanV1": domain.ReferenceVideoSoundPlanV1{}, "ReferenceVideoSoundSubmitV1": domain.ReferenceVideoSoundSubmitV1{}, "ReferenceVideoSoundReceiptV1": data.ReferenceVideoSoundReceiptV1{}, "ReferenceVideoSoundJobV1": data.ReferenceVideoSoundJobV1{}, "ReferenceVideoSoundViewV1": harness.ReferenceVideoSoundViewV1{}} {
		schemas[name] = characterTypeSchema(reflect.TypeOf(value))
	}
	for name, values := range map[string][]string{"ReferenceVideoAdmissionV1": {"accepted", "rejected", "not_found"}, "ReferenceVideoReviewReceiptV1": {"accepted", "rejected", "not_found"}, "ReferenceVideoAdoptionReceiptV1": {"accepted", "rejected", "not_found"}, "ReferenceVideoControlReceiptV1": {"accepted", "not_found"}} {
		schemas[name].(domain.Row)["properties"].(domain.Row)["state"] = domain.Row{"type": "string", "enum": values}
	}
	schemas["ReferenceVideoControlV1"].(domain.Row)["properties"].(domain.Row)["kind"] = domain.Row{"type": "string", "enum": []string{"pause", "resume", "cancel"}}
	put := func(path, method, input, output string) {
		entry, _ := paths[path].(domain.Row)
		if entry == nil {
			entry = domain.Row{}
		}
		op := domain.Row{"summary": "Fixed authorized local reference video analysis; algorithm candidates are not human confirmation", "responses": domain.Row{"200": domain.Row{"description": "Exact original receipt or current read projection", "content": domain.Row{"application/json": domain.Row{"schema": ref(output)}}}, "400": domain.Row{"description": "Invalid strict request"}, "403": domain.Row{"description": "Current access denied"}, "404": domain.Row{"description": "Not visible"}, "409": domain.Row{"description": "Conflict; retain original identity"}, "503": domain.Row{"description": "Temporary dependency; query the same original identity"}}}
		if method == "post" {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(input)}}}
		} else {
			op["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": domain.Row{"type": "string", "format": "uuid"}}}
		}
		entry[method] = op
		paths[path] = entry
	}
	b := "/projects/{projectID}/reference-video-methods"
	put(b+"/history", "get", "", "ReferenceVideoHistoryV1")
	put(b+"/source-preview", "post", "ReferenceVideoSourceSelectionV1", "ReferenceVideoInspectionV1")
	put(b+"/analyses", "post", "CreateReferenceVideoAnalysisV1", "ReferenceVideoAdmissionV1")
	p := b + "/analyses/{analysisID}"
	put(p+"/admission", "get", "", "ReferenceVideoAdmissionV1")
	put(p, "get", "", "ReferenceVideoViewV1")
	put(p+"/controls", "post", "ReferenceVideoControlV1", "ReferenceVideoControlReceiptV1")
	put(p+"/controls/{messageID}", "get", "", "ReferenceVideoControlReceiptV1")
	registerReferenceVideoReviewSchemas(schemas)
	registerReferenceVideoSoundSchemas(schemas)
	put(p+"/operations", "get", "", "ReferenceVideoOperationsV1")
	for path, maximum := range map[string]int{b + "/history": 20, p + "/operations": 50} {
		op := paths[path].(domain.Row)["get"].(domain.Row)
		op["parameters"] = append(op["parameters"].([]domain.Row), domain.Row{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": maximum}}, domain.Row{"name": "cursor", "in": "query", "schema": domain.Row{"type": "string"}})
	}
	put(p+"/review", "get", "", "ReferenceVideoReviewViewV1")
	put(p+"/review", "post", "ReferenceVideoReviewWriteV1", "ReferenceVideoReviewReceiptV1")
	put(p+"/review-operations/{operationID}", "get", "", "ReferenceVideoReviewReceiptV1")
	put(p+"/adoption-preview", "post", "ReferenceVideoAdoptionRequestV1", "ReferenceVideoAdoptionPlanV1")
	put(p+"/adoptions", "post", "ReferenceVideoAdoptionSubmitV1", "ReferenceVideoAdoptionReceiptV1")
	put(p+"/adoptions/{commandID}", "get", "", "ReferenceVideoAdoptionReceiptV1")
	put(p+"/sounds", "get", "", "ReferenceVideoSoundViewV1")
	put(p+"/sound-preview", "post", "ReferenceVideoSoundRequestV1", "ReferenceVideoSoundPlanV1")
	put(p+"/sounds", "post", "ReferenceVideoSoundSubmitV1", "ReferenceVideoSoundReceiptV1")
	put(p+"/sounds/{commandID}", "get", "", "ReferenceVideoSoundReceiptV1")
	put(p+"/frames/{frameIndex}", "get", "", "ReferenceVideoAnalysisV1")
	paths[p+"/frames/{frameIndex}"].(domain.Row)["get"].(domain.Row)["responses"].(domain.Row)["200"] = domain.Row{"description": "Actual immutable PNG bytes; ETag is their SHA256; private no-store", "content": domain.Row{"image/png": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}
}

func registerReferenceVideoReviewSchemas(schemas domain.Row) {
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	enum := func(values ...string) domain.Row { return domain.Row{"type": "string", "enum": values} }
	props("ReferenceVideoObservationFieldV1")["state"] = enum("observed", "inferred", "uncertain")
	for _, key := range []string{"picture", "peopleAction", "composition", "soundRhythm"} {
		props("ReferenceVideoObservationV1")[key] = ref("ReferenceVideoObservationFieldV1")
	}
	props("ReferenceVideoObservationV1")["confirmed"] = domain.Row{"type": "boolean", "const": true}
	props("ReferenceVideoPurposeV1")["dimensions"] = domain.Row{"type": "array", "items": enum("narrative", "composition-camera", "people-action", "sound-rhythm"), "minItems": 1, "maxItems": 4, "uniqueItems": true}
	props("ReferenceVideoPurposeV1")["goal"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 500}
	props("ReferenceVideoHistoryV1")["entries"] = arr(ref("ReferenceVideoHistoryEntryV1"))
	props("ReferenceVideoHistoryEntryV1")["admission"] = ref("ReferenceVideoAdmissionV1")
	props("ReferenceVideoOperationsV1")["entries"] = arr(ref("ReferenceVideoOperationEntryV1"))
	props("ReferenceVideoAdmissionV1")["request"] = nullable(ref("CreateReferenceVideoAnalysisV1"))
	props("ReferenceVideoViewV1")["admission"] = ref("ReferenceVideoAdmissionV1")
	props("ReferenceVideoControlReceiptV1")["request"] = nullable(ref("ReferenceVideoControlV1"))
	props("CreateReferenceVideoAnalysisV1")["method"] = ref("ReferenceVideoMethodSelectionV1")
	props("CreateReferenceVideoAnalysisV1")["purpose"] = ref("ReferenceVideoPurposeV1")
	props("CreateReferenceVideoAnalysisV1")["boundary"] = ref("ReferenceVideoBoundaryInputV1")
	props("ReferenceVideoBoundaryInputV1")["selection"] = ref("ReferenceVideoBoundariesV1")
	props("ReferenceVideoReviewSegmentV1")["evidence"] = ref("ReferenceVideoFramePinV1")
	props("ReferenceVideoReviewSegmentV1")["observation"] = nullable(ref("ReferenceVideoObservationV1"))
	props("ReferenceVideoReviewSegmentV1")["draft"] = nullable(ref("ReferenceVideoShotDraftV1"))
	props("ReferenceVideoReviewSegmentV1")["sourceSegmentIds"] = arr(domain.Row{"type": "string", "format": "uuid"})
	props("ReferenceVideoReviewDocumentV1")["segments"] = arr(ref("ReferenceVideoReviewSegmentV1"))
	props("ReferenceVideoReviewViewV1")["document"] = ref("ReferenceVideoReviewDocumentV1")
	props("ReferenceVideoReviewViewV1")["currentUseState"] = enum("current", "source_changed")
	props("ReferenceVideoViewV1")["selection"] = ref("ReferenceVideoSelectionV1")
	props("ReferenceVideoViewV1")["appliedReview"] = ref("ReferenceVideoReviewDocumentV1")
	raw := props("ReferenceVideoReviewWriteV1")
	choices := []domain.Row{}
	for _, kind := range []string{"observation", "draft"} {
		p := domain.Row{}
		required := []string{"schemaVersion", "operationId", "branchId", "expectedRevision", "expectedDigest", "segmentId", "kind", kind}
		for _, key := range required {
			p[key] = raw[key]
		}
		p["kind"] = domain.Row{"type": "string", "const": kind}
		typ := "ReferenceVideoObservationV1"
		if kind == "draft" {
			typ = "ReferenceVideoShotDraftV1"
		}
		p[kind] = ref(typ)
		choices = append(choices, obj(p, required...))
	}
	schemas["ReferenceVideoReviewWriteV1"] = domain.Row{"oneOf": choices}
	raw = props("ReferenceVideoAdoptionRequestV1")
	choices = []domain.Row{}
	for _, kind := range []string{"adopt", "undo"} {
		p := domain.Row{}
		required := []string{"schemaVersion", "commandId", "branchId", "expectedReviewRevision", "expectedReviewDigest", "kind", "reason"}
		for _, key := range required {
			p[key] = raw[key]
		}
		p["kind"] = domain.Row{"type": "string", "const": kind}
		if kind == "adopt" {
			p["shots"] = domain.Row{"type": "array", "minItems": 1, "maxItems": 32, "items": ref("ReferenceVideoShotPlacementV1")}
			required = append(required, "shots")
		} else {
			p["originalCommandId"] = raw["originalCommandId"]
			required = append(required, "originalCommandId")
		}
		choices = append(choices, obj(p, required...))
	}
	schemas["ReferenceVideoAdoptionRequestV1"] = domain.Row{"oneOf": choices}
	props("ReferenceVideoAdoptionItemV1")["segment"] = ref("ReferenceVideoReviewSegmentV1")
	props("ReferenceVideoAdoptionPlanV1")["items"] = arr(ref("ReferenceVideoAdoptionItemV1"))
	props("ReferenceVideoAdoptionPlanV1")["request"] = ref("ReferenceVideoAdoptionRequestV1")
	props("ReferenceVideoAdoptionSubmitV1")["request"] = ref("ReferenceVideoAdoptionRequestV1")
	props("ReferenceVideoAdoptionSubmitV1")["confirmed"] = domain.Row{"type": "boolean", "const": true}
	props("ReferenceVideoAdoptionReceiptV1")["request"] = nullable(ref("ReferenceVideoAdoptionSubmitV1"))
	props("ReferenceVideoAdoptionReceiptV1")["plan"] = nullable(ref("ReferenceVideoAdoptionPlanV1"))
	props("ReferenceVideoReviewReceiptV1")["request"] = nullable(ref("ReferenceVideoReviewWriteV1"))
	props("ReferenceVideoReviewReceiptV1")["document"] = nullable(ref("ReferenceVideoReviewDocumentV1"))
}

func registerReferenceVideoSoundSchemas(schemas domain.Row) {
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	props("ReferenceVideoSoundStartV1")["granularity"] = domain.Row{"type": "string", "enum": []string{"sentence", "word"}}
	raw := props("ReferenceVideoSoundRequestV1")
	choices := []domain.Row{}
	for _, kind := range []string{"start", "correct"} {
		p := domain.Row{}
		required := []string{"schemaVersion", "commandId", "branchId", "expectedReviewRevision", "expectedReviewDigest", "kind", "reason", kind}
		for _, k := range required {
			p[k] = raw[k]
		}
		p["kind"] = domain.Row{"type": "string", "const": kind}
		typ := "ReferenceVideoSoundStartV1"
		if kind == "correct" {
			typ = "ReferenceVideoSoundCorrectV1"
		}
		p[kind] = ref(typ)
		choices = append(choices, obj(p, required...))
	}
	schemas["ReferenceVideoSoundRequestV1"] = domain.Row{"oneOf": choices}
	raw = props("ReferenceVideoSoundCorrectV1")
	choices = []domain.Row{}
	for _, kind := range []string{"patches", "resegment"} {
		p := domain.Row{"transcriptId": raw["transcriptId"], "expectedRevision": raw["expectedRevision"], kind: raw[kind]}
		if kind == "resegment" {
			p[kind] = ref("TranscriptResegmentV1")
		}
		choices = append(choices, obj(p, "transcriptId", "expectedRevision", kind))
	}
	schemas["ReferenceVideoSoundCorrectV1"] = domain.Row{"oneOf": choices}
	props("ReferenceVideoSoundPlanV1")["request"] = ref("ReferenceVideoSoundRequestV1")
	props("ReferenceVideoSoundPlanV1")["sourceRange"] = ref("ReferenceVideoSoundRangeV1")
	props("ReferenceVideoSoundSubmitV1")["request"] = ref("ReferenceVideoSoundRequestV1")
	props("ReferenceVideoSoundSubmitV1")["confirmed"] = domain.Row{"type": "boolean", "const": true}
	props("ReferenceVideoSoundReceiptV1")["request"] = nullable(ref("ReferenceVideoSoundSubmitV1"))
	props("ReferenceVideoSoundReceiptV1")["plan"] = nullable(ref("ReferenceVideoSoundPlanV1"))
	props("ReferenceVideoSoundReceiptV1")["state"] = domain.Row{"type": "string", "enum": []string{"accepted", "rejected", "not_found"}}
	props("ReferenceVideoSoundViewV1")["jobs"] = arr(ref("ReferenceVideoSoundJobV1"))
	props("ReferenceVideoSoundViewV1")["sourceRange"] = nullable(ref("ReferenceVideoSoundRangeV1"))
}
