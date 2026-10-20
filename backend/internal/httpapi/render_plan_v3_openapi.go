package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

func clipVisualSchema() domain.Row {
	integer := func(min, max int) domain.Row { return domain.Row{"type": "integer", "minimum": min, "maximum": max} }
	return obj(domain.Row{"version": domain.Row{"type": "integer", "const": 1}, "crop": obj(domain.Row{"leftBP": integer(0, 9900), "rightBP": integer(0, 9900), "topBP": integer(0, 9900), "bottomBP": integer(0, 9900)}, "leftBP", "rightBP", "topBP", "bottomBP"), "position": obj(domain.Row{"xBP": integer(-10000, 10000), "yBP": integer(-10000, 10000)}, "xBP", "yBP"), "scaleBP": integer(2500, 40000), "opacityBP": integer(0, 10000)}, "version", "crop", "position", "scaleBP", "opacityBP")
}
func registerClipVisualPayloadSchemas(m map[string]domain.Row) {
	visual := nullable(clipVisualSchema())
	m["clip.visual.set"] = obj(domain.Row{"usageId": UUIDSchema(), "visual": visual}, "usageId", "visual")
	m["clip.visual.set"]["description"] = "Sets or clears one current visual/video usage. scope.usageIds must contain payload.usageId, expectedRevisions must carry that usage's current revision, and a valid timeline edit lease is required. Locked tracks reject edits. Crop leftBP+rightBP and topBP+bottomBP must each be below 10000. Null restores legacy V2 padding; does not mutate originals."
	m["clip.upsert"]["properties"].(domain.Row)["visual"] = visual
}
func registerRenderPlanV3OpenAPI(paths, schemas domain.Row) {
	schemas["ClipVisual"] = clipVisualSchema()
	schemas["ClipVisual"].(domain.Row)["description"] = "Identity orientation only. Basis points: 10000=100%. Crop leftBP+rightBP and topBP+bottomBP must each be below 10000. Server resolves exact integer geometry and enforces raster budgets."
	positive := domain.Row{"type": "integer", "minimum": 1}
	nonnegative := domain.Row{"type": "integer", "minimum": 0}
	schemas["ClipVisualGeometry"] = obj(domain.Row{"sourceWidth": positive, "sourceHeight": positive, "cropPixels": obj(domain.Row{"x": nonnegative, "y": nonnegative, "width": positive, "height": positive}, "x", "y", "width", "height"), "scaledPixels": obj(domain.Row{"width": positive, "height": positive}, "width", "height"), "overlayPixels": obj(domain.Row{"x": intSchema(), "y": intSchema()}, "x", "y")}, "sourceWidth", "sourceHeight", "cropPixels", "scaledPixels", "overlayPixels")
	// Snapshot rows remain forward compatible, but visual has an explicit nullable
	// contract. Absence/null keeps the existing opaque V2 behavior.
	schemas["ClipSnapshot"] = domain.Row{"type": "object", "additionalProperties": true, "properties": domain.Row{"visual": nullable(ref("ClipVisual"))}}
	schemas["Snapshot"].(domain.Row)["properties"].(domain.Row)["clips"] = arr(ref("ClipSnapshot"))
	identity := func(t, v string) domain.Row { return domain.Row{"type": t, "const": v} }
	profile := briefTypeSchema(reflect.TypeOf(domain.RenderExecutionProfile{}))
	pp := profile["properties"].(domain.Row)
	pp["id"] = identity("string", domain.RenderProfileIDV3)
	pp["rendererVersion"] = identity("string", domain.RenderEngineVersionV3)
	pp["probeSchemaVersion"] = domain.Row{"type": "integer", "const": 3}
	schemas["RenderExecutionProfileV3"] = profile
	layers := []domain.Row{}
	for _, mode := range []string{domain.RenderLegacyLayerV3, domain.RenderStaticLayerV3} {
		layer := briefTypeSchema(reflect.TypeOf(domain.RenderVisualV3{}))
		lp := layer["properties"].(domain.Row)
		lp["layerMode"] = identity("string", mode)
		lp["streamIndex"] = domain.Row{"type": "integer", "minimum": 0}
		if mode == domain.RenderLegacyLayerV3 {
			lp["visual"], lp["geometry"] = domain.Row{"type": "null"}, domain.Row{"type": "null"}
		} else {
			lp["visual"], lp["geometry"] = ref("ClipVisual"), ref("ClipVisualGeometry")
		}
		layers = append(layers, layer)
	}
	schemas["RenderVisualV3"] = domain.Row{"oneOf": layers}
	plan := briefTypeSchema(reflect.TypeOf(domain.RenderPlanV3{}))
	p := plan["properties"].(domain.Row)
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 3}
	p["compilerVersion"] = identity("string", domain.RenderCompilerVersionV3)
	p["executionProfile"] = ref("RenderExecutionProfileV3")
	p["visuals"] = arr(ref("RenderVisualV3"))
	// The shared reflection helper predates fixed arrays. Keep V2 documentation
	// unchanged and accurately describe the fixed V3 audio policy tuple here.
	p["audio"].(domain.Row)["properties"].(domain.Row)["gainRange"] = domain.Row{"type": "array", "minItems": 2, "maxItems": 2, "prefixItems": []domain.Row{{"type": "integer", "const": 0}, {"type": "integer", "const": 4}}}
	p["capabilities"] = obj(domain.Row{"audioPreview": identity("string", "server-proxy"), "visualPreview": identity("string", "server-program-proxy"), "fullPreviewExportParity": domain.Row{"type": "boolean", "const": true}}, "audioPreview", "visualPreview", "fullPreviewExportParity")
	schemas["RenderPlanV3"] = plan
	response := briefTypeSchema(reflect.TypeOf(domain.RenderPlanResponseV3{}))
	response["properties"].(domain.Row)["plan"] = ref("RenderPlanV3")
	schemas["RenderPlanResponseV3"] = response
	summary := briefTypeSchema(reflect.TypeOf(domain.AudioPreviewPlan{}))
	sp := summary["properties"].(domain.Row)
	sp["schemaVersion"] = domain.Row{"type": "integer", "const": 3}
	sp["compilerVersion"] = identity("string", domain.RenderCompilerVersionV3)
	sp["rendererVersion"] = identity("string", domain.RenderEngineVersionV3)
	schemas["ProgramPreviewPlanV3"] = summary
	clone := func(v any, old, new string) domain.Row {
		b, _ := json.Marshal(v)
		var out domain.Row
		_ = json.Unmarshal([]byte(strings.ReplaceAll(string(b), old, new)), &out)
		return out
	}
	schemas["ProgramPreviewResponseV3"] = clone(schemas["ProgramPreviewResponse"], "program-mp4-original-v1", domain.ProgramPreviewRenditionV3)
	props := schemas["ProgramPreviewResponseV3"].(domain.Row)["properties"].(map[string]any)
	props["schemaVersion"] = domain.Row{"type": "integer", "const": 3}
	props["kind"] = domain.Row{"type": "string", "const": domain.ProgramPreviewKindV3}
	props["plan"] = ref("ProgramPreviewPlanV3")
	paths["/projects/{projectID}/render-plan/v3"] = clone(paths["/projects/{projectID}/render-plan"], "RenderPlanResponse", "RenderPlanResponseV3")
	paths["/projects/{projectID}/render-plan/v3"].(domain.Row)["get"].(map[string]any)["summary"] = "Compile read-only V3 static picture plan from verified originals; requires at least one explicit visual; identity orientation only"
	for _, suffix := range []string{"/prepare", "/requests/{requestID}", "/tickets/{ticketID}", "/tickets/{ticketID}/file"} {
		base := "/projects/{projectID}/render-preview/"
		paths[base+"program-v3"+suffix] = clone(paths[base+"program"+suffix], "ProgramPreviewResponse", "ProgramPreviewResponseV3")
	}
	branch := domain.Row{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}
	receipt := obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "commandId": UUIDSchema(), "type": domain.Row{"type": "string", "const": "clip.visual.set"}, "workspaceId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "actorId": UUIDSchema(), "usageId": UUIDSchema(), "visual": nullable(ref("ClipVisual")), "result": ref("CommandResult")}, "schemaVersion", "commandId", "type", "workspaceId", "projectId", "branchId", "actorId", "usageId", "visual", "result")
	schemas["ClipVisualCommandReceipt"] = receipt
	paths["/projects/{projectID}/clips/{usageID}/visual/commands/{commandID}"] = domain.Row{"get": domain.Row{"summary": "Read original same-actor clip.visual.set receipt; deleted current clip does not hide a committed receipt; never submits/retries", "parameters": []domain.Row{branch, {"name": "usageID", "in": "path", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Original command result; current snapshot must be read separately", "content": domain.Row{"application/json": domain.Row{"schema": ref("ClipVisualCommandReceipt")}}}, "404": domain.Row{"description": "Original command not visible in exact actor/workspace/project/branch/usage scope; unknown request remains unknown"}}}}
	// Keep the V2 path schema intact and explicitly advertise the independent V3 arm.
	render := paths["/projects/{projectID}/render"].(domain.Row)["post"].(domain.Row)
	render["summary"] = "Accept immutable V2 legacy or explicit V3 static picture plan after source validation and transactional CAS; versions keep separate workflows"
	content := render["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	v2 := content["schema"]
	v3 := clone(v2, "\"const\":2", "\"const\":3")
	v3["required"] = []string{"id", "schemaVersion", "branchId", "expectedPlanDigest"}
	content["schema"] = domain.Row{"oneOf": []any{v2, v3}}
}
