package httpapi

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
	"sort"
	"strings"
)

func registerRenderPlanV5OpenAPI(paths, schemas domain.Row) {
	clone := func(v any, old, new string) domain.Row {
		b, _ := json.Marshal(v)
		var out domain.Row
		_ = json.Unmarshal([]byte(strings.ReplaceAll(string(b), old, new)), &out)
		return out
	}
	identity := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	profile := briefTypeSchema(reflect.TypeOf(domain.RenderExecutionProfile{}))
	pp := profile["properties"].(domain.Row)
	required := profile["required"].([]string)
	extra := briefTypeSchema(reflect.TypeOf(domain.RenderExecutionProfileV5{}))
	for k, v := range extra["properties"].(domain.Row) {
		pp[k] = v
		required = append(required, k)
	}
	sort.Strings(required)
	profile["required"] = required
	pp["id"] = identity(domain.RenderProfileIDV5)
	pp["rendererVersion"] = identity(domain.RenderEngineVersionV5)
	pp["probeSchemaVersion"] = domain.Row{"type": "integer", "const": 5}
	pp["motionSamplingPolicy"] = identity(domain.PictureMotionSamplingPolicy)
	pp["motionExecutor"] = identity(domain.PictureMotionExecutorV1)
	pp["motionPixelPolicy"] = identity(domain.PictureMotionPixelPolicyV1)
	pp["maxMotionSamples"] = domain.Row{"type": "integer", "const": domain.MaxPictureMotionSamples}
	pp["maxMotionGraphBytes"] = domain.Row{"type": "integer", "const": domain.MaxPictureMotionGraphBytes}
	schemas["RenderExecutionProfileV5"] = profile
	sampling := briefTypeSchema(reflect.TypeOf(domain.PictureMotionSamplingV1{}))
	sampling["properties"].(domain.Row)["policy"] = identity(domain.PictureMotionSamplingPolicy)
	schemas["PictureMotionSamplingV1"] = sampling
	layers := []domain.Row{}
	for _, mode := range []string{domain.RenderLegacyLayerV5, domain.RenderStaticLayerV5, domain.RenderMotionLayerV5} {
		layer := briefTypeSchema(reflect.TypeOf(domain.RenderVisualV5{}))
		p := layer["properties"].(domain.Row)
		p["layerMode"] = identity(mode)
		p["streamIndex"] = domain.Row{"type": "integer", "minimum": 0}
		p["visual"], p["geometry"], p["pictureMotion"], p["motionSampling"] = domain.Row{"type": "null"}, domain.Row{"type": "null"}, domain.Row{"type": "null"}, domain.Row{"type": "null"}
		if mode != domain.RenderLegacyLayerV5 {
			p["visual"] = ref("ClipVisual")
		}
		if mode == domain.RenderStaticLayerV5 {
			p["geometry"] = ref("ClipVisualGeometry")
		}
		if mode == domain.RenderMotionLayerV5 {
			p["pictureMotion"] = ref("ClipPictureMotion")
			p["motionSampling"] = ref("PictureMotionSamplingV1")
		}
		layers = append(layers, layer)
	}
	schemas["RenderVisualV5"] = domain.Row{"oneOf": layers}
	audio := clone(schemas["RenderAudioV4"], "#unused", "#unused")
	audio["description"] = "Fixed V4 bus and optional envelopes; V5 requires image motion, not an envelope."
	schemas["RenderAudioV5"] = audio
	plan := briefTypeSchema(reflect.TypeOf(domain.RenderPlanV5{}))
	p := plan["properties"].(domain.Row)
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 5}
	p["compilerVersion"] = identity(domain.RenderCompilerVersionV5)
	p["executionProfile"] = ref("RenderExecutionProfileV5")
	p["visuals"] = arr(ref("RenderVisualV5"))
	p["audio"] = ref("RenderAudioV5")
	schemas["RenderPlanV5"] = plan
	limits := briefTypeSchema(reflect.TypeOf(domain.RenderPlanLimits{}))
	lp := limits["properties"].(domain.Row)
	lp["maxMotionSamples"] = pp["maxMotionSamples"]
	lp["maxMotionGraphBytes"] = pp["maxMotionGraphBytes"]
	limits["required"] = append(limits["required"].([]string), "maxMotionSamples", "maxMotionGraphBytes")
	schemas["RenderPlanLimitsV5"] = limits
	response := briefTypeSchema(reflect.TypeOf(domain.RenderPlanResponseV5{}))
	response["properties"].(domain.Row)["plan"] = ref("RenderPlanV5")
	response["properties"].(domain.Row)["limits"] = ref("RenderPlanLimitsV5")
	schemas["RenderPlanResponseV5"] = response
	summary := clone(schemas["ProgramPreviewPlanV4"], domain.RenderCompilerVersionV4, domain.RenderCompilerVersionV5)
	sp := summary["properties"].(map[string]any)
	sp["schemaVersion"] = domain.Row{"type": "integer", "const": 5}
	sp["rendererVersion"] = identity(domain.RenderEngineVersionV5)
	schemas["ProgramPreviewPlanV5"] = summary
	preview := clone(schemas["ProgramPreviewResponseV4"], "V4", "V5")
	pr := preview["properties"].(map[string]any)
	pr["schemaVersion"] = domain.Row{"type": "integer", "const": 5}
	pr["kind"] = identity(domain.ProgramPreviewKindV5)
	pr["rendition"] = identity(domain.ProgramPreviewRenditionV5)
	schemas["ProgramPreviewResponseV5"] = preview
	paths["/projects/{projectID}/render-plan/v5"] = clone(paths["/projects/{projectID}/render-plan"], "RenderPlanResponse", "RenderPlanResponseV5")
	paths["/projects/{projectID}/render-plan/v5"].(domain.Row)["get"].(map[string]any)["summary"] = "Compile read-only V5 plan with exact global frame motion samples and immutable original snapshot; no writes or version substitution"
	for _, suffix := range []string{"/prepare", "/requests/{requestID}", "/tickets/{ticketID}", "/tickets/{ticketID}/file"} {
		base := "/projects/{projectID}/render-preview/"
		paths[base+"program-v5"+suffix] = clone(paths[base+"program"+suffix], "ProgramPreviewResponse", "ProgramPreviewResponseV5")
	}
	render := paths["/projects/{projectID}/render"].(domain.Row)["post"].(domain.Row)
	content := render["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	arms := content["schema"].(domain.Row)["oneOf"].([]any)
	v5 := clone(arms[1], "\"const\":3", "\"const\":5")
	content["schema"] = domain.Row{"oneOf": append(arms, v5)}
	render["summary"] = "Accept immutable explicitly versioned V2/V3/V4/V5 plans; V5 requires live workflow/activity pollers, fixed sources, atomic admission and publication fences"
	report := briefTypeSchema(reflect.TypeOf(media.Report{}))
	rp := report["properties"].(domain.Row)
	rr := report["required"].([]string)
	for k, v := range briefTypeSchema(reflect.TypeOf(media.PlanReportV5{}))["properties"].(domain.Row) {
		rp[k] = v
		rr = append(rr, k)
	}
	rp["renderPlan"] = ref("ProgramPreviewPlanV5")
	rp["toolchain"] = ref("RenderExecutionProfileV5")
	sort.Strings(rr)
	report["required"] = rr
	schemas["RenderReportV5"] = report
	requestIdentity := briefTypeSchema(reflect.TypeOf(data.RenderRequestIdentity{}))
	requestIdentity["required"] = append(requestIdentity["required"].([]string), "expectedPlanDigest")
	requestIdentity["properties"].(domain.Row)["mode"] = domain.Row{"type": "string", "enum": []string{"final", "animatic"}}
	schemas["RenderRequestIdentityV5"] = requestIdentity
	rejection := briefTypeSchema(reflect.TypeOf(data.RenderAdmissionRejectionV5{}))
	jp := rejection["properties"].(domain.Row)
	jp["kind"], jp["state"] = identity(data.RenderKindV5), identity("rejected")
	jp["schemaVersion"] = domain.Row{"type": "integer", "const": 5}
	jp["request"] = ref("RenderRequestIdentityV5")
	schemas["RenderAdmissionRejectionV5"] = rejection
	schemas["RenderAdmissionRejectedErrorV5"] = obj(domain.Row{"code": identity("render_plan_rejected"), "message": StringSchema(), "details": obj(domain.Row{"renderAdmission": ref("RenderAdmissionRejectionV5")}, "renderAdmission"), "requestId": StringSchema(), "retryable": domain.Row{"type": "boolean", "const": false}}, "code", "message", "details", "requestId", "retryable")
	rejectedResponse := domain.Row{"description": "A persisted rejection under the same canonical ID lock as acceptance. Only a complete matching admission proof ends a pending V5 request; generic errors and 404 remain unknown.", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RenderAdmissionRejectedErrorV5"), ref("Error")}}}}}
	render["responses"].(domain.Row)["409"] = rejectedResponse
	receipt := obj(domain.Row{"id": UUIDSchema(), "status": domain.Row{"type": "string", "enum": []string{"queued", "running", "succeeded", "failed", "cancelled"}}, "kind": identity(data.RenderKindV5), "schemaVersion": domain.Row{"type": "integer", "const": 5}, "actorId": UUIDSchema(), "workspaceId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "snapshotRevision": intSchema(), "planDigest": StringSchema(), "request": ref("RenderRequestIdentityV5"), "error": StringSchema(), "report": nullable(ref("RenderReportV5")), "assetId": UUIDSchema(), "url": StringSchema()}, "id", "status", "kind", "schemaVersion", "actorId", "workspaceId", "projectId", "branchId", "snapshotRevision", "planDigest", "request", "error", "report")
	schemas["RenderReceiptV5"] = receipt
	cancel := briefTypeSchema(reflect.TypeOf(data.RenderCancelRequestV5{}))
	for _, key := range []string{"actorId", "workspaceId", "branchId"} {
		cancel["properties"].(domain.Row)[key] = UUIDSchema()
	}
	cancel["properties"].(domain.Row)["expectedPlanDigest"] = domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}
	schemas["RenderCancelRequestV5"] = cancel
	responseV5 := domain.Row{"description": "Original actor receipt after fresh current membership verification; terminal states are preserved", "content": domain.Row{"application/json": domain.Row{"schema": ref("RenderReceiptV5")}}}
	paths["/projects/{projectID}/render/{exportID}/cancel"] = domain.Row{"post": domain.Row{"summary": "Cancel only the original actor's V5 export with exact scope and plan; transaction wins against stale publication; no legacy job mutation", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("RenderCancelRequestV5")}}}, "responses": domain.Row{"200": responseV5, "404": domain.Row{"description": "No visible original V5 identity; unknown remains unknown"}, "409": domain.Row{"description": "Original scope or plan differs"}}}}
	paths["/projects/{projectID}/render/{exportID}"] = domain.Row{"get": domain.Row{"summary": "Read fixed export receipt. Schema5 uses the typed V5 original-actor receipt; older versions preserve their original response.", "responses": domain.Row{"200": domain.Row{"description": "Versioned receipt", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"anyOf": []domain.Row{ref("RenderReceiptV5"), {"type": "object", "description": "Existing V2/V3/V4 receipt"}}}}}}}}}
	paths["/projects/{projectID}/render/{exportID}"].(domain.Row)["get"].(domain.Row)["responses"].(domain.Row)["409"] = rejectedResponse
}
