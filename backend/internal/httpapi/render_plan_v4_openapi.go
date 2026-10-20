package httpapi

import (
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

func registerRenderPlanV4OpenAPI(paths, schemas domain.Row) {
	clone := func(v any, old, new string) domain.Row {
		b, _ := json.Marshal(v)
		var out domain.Row
		_ = json.Unmarshal([]byte(strings.ReplaceAll(string(b), old, new)), &out)
		return out
	}
	identity := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	profile := briefTypeSchema(reflect.TypeOf(domain.RenderExecutionProfile{}))
	pp := profile["properties"].(domain.Row)
	pp["id"] = identity(domain.RenderProfileIDV4)
	pp["rendererVersion"] = identity(domain.RenderEngineVersionV4)
	pp["probeSchemaVersion"] = domain.Row{"type": "integer", "const": 4}
	schemas["RenderExecutionProfileV4"] = profile
	schemas["RenderVisualV4"] = clone(schemas["RenderVisualV3"], "#unused", "#unused")
	samples := briefTypeSchema(reflect.TypeOf(domain.ClipAudioFadesSamples{}))
	for _, v := range samples["properties"].(domain.Row) {
		r := v.(domain.Row)
		r["minimum"] = 0
		r["maximum"] = 172800000
	}
	schemas["RenderAudioEnvelopeV4"] = obj(domain.Row{"audioFades": ref("ClipAudioFades"), "samples": samples}, "audioFades", "samples")
	contributor := briefTypeSchema(reflect.TypeOf(domain.RenderAudioContributor{}))
	contributor["properties"].(domain.Row)["envelope"] = nullable(ref("RenderAudioEnvelopeV4"))
	// Anonymous Go embedding flattens JSON; describe the actual contributor
	// object explicitly rather than publishing the embedded type as a property.
	switch r := contributor["required"].(type) {
	case []string:
		contributor["required"] = append(r, "envelope")
	case []any:
		contributor["required"] = append(r, "envelope")
	}
	schemas["RenderAudioContributorV4"] = contributor
	audio := briefTypeSchema(reflect.TypeOf(domain.RenderAudioV4{}))
	ap := audio["properties"].(domain.Row)
	ap["policyVersion"] = identity(domain.RenderAudioPolicyVersionV4)
	ap["envelopeEngine"] = identity(domain.RenderAudioEnvelopeEngineV4)
	ap["gainRange"] = domain.Row{"type": "array", "minItems": 2, "maxItems": 2, "prefixItems": []domain.Row{{"type": "integer", "const": 0}, {"type": "integer", "const": 4}}}
	ap["contributors"] = arr(ref("RenderAudioContributorV4"))
	audio["description"] = "Fixed 48 kHz stereo float64 programme bus. At least one contributor must carry a non-null envelope, including muted/zero-gain contributions. Samples equal saved 1000-tick values times 48; local duration must equal the usage programme sample range. Envelope follows tempo, volume, and exact local padding; it precedes placement, mix, and limiter."
	schemas["RenderAudioV4"] = audio
	plan := briefTypeSchema(reflect.TypeOf(domain.RenderPlanV4{}))
	p := plan["properties"].(domain.Row)
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 4}
	p["compilerVersion"] = identity(domain.RenderCompilerVersionV4)
	p["executionProfile"] = ref("RenderExecutionProfileV4")
	p["visuals"] = arr(ref("RenderVisualV4"))
	p["audio"] = ref("RenderAudioV4")
	p["capabilities"] = obj(domain.Row{"audioPreview": identity("server-proxy"), "visualPreview": identity("server-program-proxy"), "fullPreviewExportParity": domain.Row{"type": "boolean", "const": true}}, "audioPreview", "visualPreview", "fullPreviewExportParity")
	schemas["RenderPlanV4"] = plan
	response := briefTypeSchema(reflect.TypeOf(domain.RenderPlanResponseV4{}))
	response["properties"].(domain.Row)["plan"] = ref("RenderPlanV4")
	schemas["RenderPlanResponseV4"] = response
	summary := briefTypeSchema(reflect.TypeOf(domain.AudioPreviewPlan{}))
	sp := summary["properties"].(domain.Row)
	sp["schemaVersion"] = domain.Row{"type": "integer", "const": 4}
	sp["compilerVersion"] = identity(domain.RenderCompilerVersionV4)
	sp["rendererVersion"] = identity(domain.RenderEngineVersionV4)
	schemas["ProgramPreviewPlanV4"] = summary
	preview := clone(schemas["ProgramPreviewResponse"], "program-mp4-original-v1", domain.ProgramPreviewRenditionV4)
	props := preview["properties"].(map[string]any)
	props["schemaVersion"] = domain.Row{"type": "integer", "const": 4}
	props["kind"] = identity(domain.ProgramPreviewKindV4)
	props["plan"] = ref("ProgramPreviewPlanV4")
	schemas["ProgramPreviewResponseV4"] = preview
	paths["/projects/{projectID}/render-plan/v4"] = clone(paths["/projects/{projectID}/render-plan"], "RenderPlanResponse", "RenderPlanResponseV4")
	paths["/projects/{projectID}/render-plan/v4"].(domain.Row)["get"].(map[string]any)["summary"] = "Compile read-only V4 plan from actual originals; requires saved audio fades; keeps V2/V3 visual modes and sample-exact windowed envelope"
	for _, suffix := range []string{"/prepare", "/requests/{requestID}", "/tickets/{ticketID}", "/tickets/{ticketID}/file"} {
		base := "/projects/{projectID}/render-preview/"
		paths[base+"program-v4"+suffix] = clone(paths[base+"program"+suffix], "ProgramPreviewResponse", "ProgramPreviewResponseV4")
	}
	render := paths["/projects/{projectID}/render"].(domain.Row)["post"].(domain.Row)
	content := render["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	arms := content["schema"].(domain.Row)["oneOf"].([]any)
	v4 := clone(arms[1], "\"const\":3", "\"const\":4")
	content["schema"] = domain.Row{"oneOf": append(arms, v4)}
	render["summary"] = "Accept immutable V2, V3, or explicit V4 plan after source validation and transactional CAS; independent fixed workflow versions"
	cancel := briefTypeSchema(reflect.TypeOf(data.RenderCancelRequest{}))
	cancelFields := cancel["properties"].(domain.Row)
	cancelFields["schemaVersion"] = domain.Row{"type": "integer", "enum": []int{2, 3, 4}}
	for _, key := range []string{"actorId", "workspaceId", "branchId"} {
		cancelFields[key] = UUIDSchema()
	}
	cancelFields["expectedPlanDigest"] = domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}
	schemas["LegacyRenderCancelRequest"] = cancel
	schemas["LegacyRenderIdentityReceipt"] = briefTypeSchema(reflect.TypeOf(data.ExistingRender{}))
	paths["/projects/{projectID}/render-legacy/{exportID}/cancel"] = domain.Row{"post": domain.Row{
		"summary":     "Cancel the original actor's fixed V2/V3/V4 export; serialize with publication and preserve terminal results, without promising immediate subprocess interruption",
		"requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("LegacyRenderCancelRequest")}}},
		"responses":   domain.Row{"200": domain.Row{"description": "Original identity and terminal state; read original render status for a completed artifact", "content": domain.Row{"application/json": domain.Row{"schema": ref("LegacyRenderIdentityReceipt")}}}},
	}}
	paths["/projects/{projectID}/render/{exportID}/subtitles"] = domain.Row{"get": domain.Row{
		"summary":    "Download original actor's succeeded fixed V2-V5 export SRT, preserving snapshot caption sources; order by startTick/endTick/id, never current branch rows",
		"parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "expectedPlanDigest", "in": "query", "required": true, "schema": domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}}},
		"responses":  domain.Row{"200": domain.Row{"description": "Fixed snapshot SRT in UTF-8; matching original export plan digest", "content": domain.Row{"text/plain": domain.Row{"schema": StringSchema()}}}, "409": domain.Row{"description": "Requested plan or branch differs from original export"}, "404": domain.Row{"description": "No original actor-owned export in the current workspace"}},
	}}
}
