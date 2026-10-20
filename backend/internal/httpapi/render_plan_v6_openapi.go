package httpapi

import (
	"encoding/json"
	"maps"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
	"slices"
	"strings"
)

func registerRenderPlanV6OpenAPI(paths, schemas domain.Row) {
	clone := func(v any) domain.Row {
		b, _ := json.Marshal(v)
		var out domain.Row
		_ = json.Unmarshal(b, &out)
		return out
	}
	props := func(s domain.Row) map[string]any {
		switch p := s["properties"].(type) {
		case domain.Row:
			return p
		default:
			return p.(map[string]any)
		}
	}
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	source := briefTypeSchema(reflect.TypeOf(domain.GraphicSourceAnchorV1{}))
	props(source)["kind"] = constant("transcript-segment-usage")
	schemas["GraphicSourceAnchorV1"] = source
	absolute := briefTypeSchema(reflect.TypeOf(domain.GraphicAbsoluteAnchorV1{}))
	props(absolute)["kind"], props(absolute)["previousSource"] = constant("absolute"), ref("GraphicSourceAnchorV1")
	schemas["GraphicAnchorV1"] = domain.Row{"oneOf": []domain.Row{source, absolute}}
	schemas["GraphicDesignDocumentV1"] = briefTypeSchema(reflect.TypeOf(domain.DesignDocumentV1{}))
	clip := briefTypeSchema(reflect.TypeOf(domain.GraphicClipV1{}))
	props(clip)["anchor"] = ref("GraphicAnchorV1")
	props(clip)["version"], props(clip)["motionModel"] = domain.Row{"type": "integer", "const": 1}, constant(domain.GraphicMotionModelV1)
	schemas["GraphicClipV1"] = clip
	schemas["ClipSnapshot"].(domain.Row)["properties"].(domain.Row)["graphic"] = nullable(ref("GraphicClipV1"))
	apply := briefTypeSchema(reflect.TypeOf(domain.GraphicClipApplyV1{}))
	props(apply)["anchor"], props(apply)["document"] = ref("GraphicAnchorV1"), ref("GraphicDesignDocumentV1")
	props(apply)["createTrack"] = domain.Row{"type": "boolean", "const": true}
	schemas["GraphicClipApplyV1"] = apply
	profile := clone(schemas["RenderExecutionProfileV5"])
	pp := props(profile)
	required := profile["required"].([]any)
	extra := props(briefTypeSchema(reflect.TypeOf(domain.RenderExecutionProfileV6{})))
	for _, k := range slices.Sorted(maps.Keys(extra)) {
		pp[k] = extra[k]
		required = append(required, k)
	}
	profile["required"] = required
	pp["id"], pp["rendererVersion"], pp["probeSchemaVersion"] = constant(domain.RenderProfileIDV6), constant(domain.RenderEngineVersionV6), domain.Row{"type": "integer", "const": 6}
	pp["graphicMotionModel"], pp["graphicPixelPolicy"] = constant(domain.GraphicMotionModelV1), constant(domain.GraphicPixelPolicyV6)
	canvas := briefTypeSchema(reflect.TypeOf(domain.GraphicCanvasProfileV6{}))
	props(canvas)["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	props(canvas)["rendererVersion"] = domain.Row{"type": "string", "enum": []string{"orafo-graphic-canvas-v1", "orafo-graphic-canvas-v2"}}
	schemas["GraphicCanvasProfileV6"] = canvas
	pp["graphicCanvas"] = ref("GraphicCanvasProfileV6")
	schemas["RenderExecutionProfileV6"] = profile
	graphic := briefTypeSchema(reflect.TypeOf(domain.RenderGraphicV6{}))
	props(graphic)["graphic"] = ref("GraphicClipV1")
	schemas["RenderGraphicV6"] = graphic
	plan := briefTypeSchema(reflect.TypeOf(domain.RenderPlanV6{}))
	p := props(plan)
	p["schemaVersion"], p["compilerVersion"] = domain.Row{"type": "integer", "const": 6}, constant(domain.RenderCompilerVersionV6)
	p["executionProfile"], p["graphics"], p["visuals"], p["audio"] = ref("RenderExecutionProfileV6"), arr(ref("RenderGraphicV6")), arr(ref("RenderVisualV5")), ref("RenderAudioV5")
	schemas["RenderPlanV6"] = plan
	limits := clone(schemas["RenderPlanLimitsV5"])
	props(limits)["maxGraphics"] = domain.Row{"type": "integer", "const": 32}
	limits["required"] = append(limits["required"].([]any), "maxGraphics")
	schemas["RenderPlanLimitsV6"] = limits
	response := briefTypeSchema(reflect.TypeOf(domain.RenderPlanResponseV6{}))
	props(response)["plan"], props(response)["limits"] = ref("RenderPlanV6"), ref("RenderPlanLimitsV6")
	schemas["RenderPlanResponseV6"] = response
	summary := clone(schemas["ProgramPreviewPlanV5"])
	sp := props(summary)
	sp["schemaVersion"], sp["compilerVersion"], sp["rendererVersion"] = domain.Row{"type": "integer", "const": 6}, constant(domain.RenderCompilerVersionV6), constant(domain.RenderEngineVersionV6)
	schemas["ProgramPreviewPlanV6"] = summary
	preview := clone(schemas["ProgramPreviewResponseV5"])
	pr := props(preview)
	pr["schemaVersion"], pr["kind"], pr["rendition"], pr["plan"] = domain.Row{"type": "integer", "const": 6}, constant(domain.ProgramPreviewKindV6), constant(domain.ProgramPreviewRenditionV6), ref("ProgramPreviewPlanV6")
	schemas["ProgramPreviewResponseV6"] = preview
	read := clone(paths["/projects/{projectID}/render-plan/v5"])
	read["get"].(map[string]any)["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"] = ref("RenderPlanResponseV6")
	read["get"].(map[string]any)["summary"] = "Compile exact V6 graphic and media layers through pinned transparent Canvas; no admission or published asset"
	paths["/projects/{projectID}/render-plan/v6"] = read
	for _, suffix := range []string{"/prepare", "/requests/{requestID}", "/tickets/{ticketID}", "/tickets/{ticketID}/file"} {
		b, _ := json.Marshal(paths["/projects/{projectID}/render-preview/program-v5"+suffix])
		var v domain.Row
		// Only this response name changes; all legacy definitions remain byte-compatible.
		b = bytesReplaceV6Preview(b)
		_ = json.Unmarshal(b, &v)
		paths["/projects/{projectID}/render-preview/program-v6"+suffix] = v
	}
	render := paths["/projects/{projectID}/render"].(domain.Row)["post"].(domain.Row)
	content := render["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	arms := content["schema"].(domain.Row)["oneOf"].([]any)
	request := clone(arms[len(arms)-1])
	props(request)["schemaVersion"] = domain.Row{"type": "integer", "const": 6}
	content["schema"] = domain.Row{"oneOf": append(arms, request)}
	render["summary"] = "Accept explicitly versioned V2–V6 immutable plans; V6 uses its own transparent graphic profile, worker queue and publication fence"
	report := briefTypeSchema(reflect.TypeOf(media.Report{}))
	rp := props(report)
	rr := report["required"].([]string)
	planReport := props(briefTypeSchema(reflect.TypeOf(media.PlanReportV6{})))
	for _, k := range slices.Sorted(maps.Keys(planReport)) {
		rp[k] = planReport[k]
		rr = append(rr, k)
	}
	rp["renderPlan"], rp["toolchain"] = ref("ProgramPreviewPlanV6"), ref("RenderExecutionProfileV6")
	report["required"] = rr
	schemas["RenderReportV6"] = report
	schemas["RenderRequestIdentityV6"] = clone(schemas["RenderRequestIdentityV5"])
	rejection := briefTypeSchema(reflect.TypeOf(data.RenderAdmissionRejectionV6{}))
	jp := props(rejection)
	jp["kind"], jp["state"], jp["schemaVersion"], jp["request"] = constant(data.RenderKindV6), constant("rejected"), domain.Row{"type": "integer", "const": 6}, ref("RenderRequestIdentityV6")
	schemas["RenderAdmissionRejectionV6"] = rejection
	rejected := clone(schemas["RenderAdmissionRejectedErrorV5"])
	props(rejected)["details"] = obj(domain.Row{"renderAdmission": ref("RenderAdmissionRejectionV6")}, "renderAdmission")
	schemas["RenderAdmissionRejectedErrorV6"] = rejected
	receipt := clone(schemas["RenderReceiptV5"])
	cp := props(receipt)
	cp["kind"], cp["schemaVersion"], cp["request"], cp["report"] = constant(data.RenderKindV6), domain.Row{"type": "integer", "const": 6}, ref("RenderRequestIdentityV6"), nullable(ref("RenderReportV6"))
	schemas["RenderReceiptV6"] = receipt
	schemas["RenderCancelRequestV6"] = briefTypeSchema(reflect.TypeOf(data.RenderCancelRequestV6{}))
	cancel := clone(paths["/projects/{projectID}/render/{exportID}/cancel"])
	post := cancel["post"].(map[string]any)
	post["summary"] = "Cancel only original actor V6 export with exact current scope and pinned plan; no old-version cancellation"
	post["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"] = ref("RenderCancelRequestV6")
	post["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"] = ref("RenderReceiptV6")
	paths["/projects/{projectID}/render-v6/{exportID}/cancel"] = cancel
	status := paths["/projects/{projectID}/render/{exportID}"].(domain.Row)["get"].(domain.Row)
	status["summary"] = "Read exact original-actor V5/V6 receipt after current authorization; older response shapes remain unchanged"
	success := status["responses"].(domain.Row)["200"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
	success["anyOf"] = append(success["anyOf"].([]domain.Row), ref("RenderReceiptV6"))
	both := domain.Row{"description": "Only an exact durable rejection ends an uncertain request; availability and permission failures remain unknown", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RenderAdmissionRejectedErrorV5"), ref("RenderAdmissionRejectedErrorV6"), ref("Error")}}}}}
	render["responses"].(domain.Row)["409"], status["responses"].(domain.Row)["409"] = both, both
}

func bytesReplaceV6Preview(b []byte) []byte {
	// Schema names are ASCII; keep every other original endpoint constraint.
	return []byte(strings.ReplaceAll(string(b), "ProgramPreviewResponseV5", "ProgramPreviewResponseV6"))
}
