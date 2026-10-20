package httpapi

import "orafo/internal/domain"

// RuntimeCreateRun is a wire input, not a stored Run. Ordinary creation applies
// Budget.Defaults and fills identities. contextPolicy opts into a separate
// strict envelope; protected image admission has its own independent schema.
func registerRuntimeRequestDefaultsOpenAPI(schemas domain.Row) {
	schema := schemas["RuntimeCreateRun"].(domain.Row)
	schema["required"] = []string{"projectId", "goal"}
	p := schema["properties"].(domain.Row)
	p["goal"] = domain.Row{"type": "string", "minLength": 1, "pattern": `\S`, "description": "Non-blank goal. The handler additionally enforces at most 32000 UTF-8 bytes."}
	p["modality"] = domain.Row{"type": "string", "enum": []string{"", "text", "image", "speech", "video"}, "description": "Omitted or empty defaults to text."}
	p["mode"] = domain.Row{"type": "string", "enum": []string{"", "discuss", "delegate"}, "description": "Omitted or empty defaults to discuss."}
	p["text"] = nullable(obj(domain.Row{"thinking": domain.Row{"type": "string", "enum": []string{"disabled"}}}, "thinking"))
	p["text"].(domain.Row)["description"] = "Explicit ordinary text-Run override, supported only by the exact configured MiniMax-M3 model. Omission preserves the server environment default. Frozen method/prompt/context profiles reject this override."
	p["imageCapabilityId"] = domain.Row{"type": "string", "enum": []string{"image.generate", "image.multireference"}, "description": "Optional explicit ordinary single-image route. Omission preserves the original route. image.multireference accepts 0..3 actual project images and freezes the configured Seedream model/configuration server-side; zero references omits the provider image field. It cannot be combined with fixed reference inputs, imageEdit, imageProvider, or dedicated method/prompt/context controls. The server-owned provider plan is not an input."}
	p["imageProvider"] = domain.Row{"type": "string", "enum": []string{"image-01-live", "qwen-image-3.0-pro", "qwen-image-3.0", "qwen-image-2.1"}, "description": "Optional named image model. image-01-live needs one project reference. The Qwen 3.0 models accept up to three. The local Qwen-Image 2.1 accepts one. It cannot be combined with imageCapabilityId, imageEdit, or dedicated method/prompt/context controls."}
	if stored, ok := schemas["RuntimeRun"].(domain.Row); ok {
		for _, name := range []string{"imageReferencePlan", "imageCapabilityConfigurationId", "imageCapabilityModel", "imageProviderModel", "imageProviderConfigurationId"} {
			if field, ok := stored["properties"].(domain.Row)[name].(domain.Row); ok {
				field["readOnly"] = true
			}
		}
	}
	budget := p["budget"].(domain.Row)
	budget["required"] = []string{}
	for name, maximum := range map[string]int{"maxSteps": 32, "maxImages": 32, "maxAudio": 32, "maxVideos": 32, "maxOutputTokens": 16384, "maxDurationSeconds": 86400} {
		budget["properties"].(domain.Row)[name] = domain.Row{"type": "integer", "minimum": 0, "maximum": maximum}
	}
	budget["description"] = "Omitted fields decode as zero. Zero steps/output tokens/duration default to 6/4096/900; media quantities default to zero. Modality admission and account authorization are enforced separately."
	schema["allOf"] = []domain.Row{{
		"if": domain.Row{"required": []string{"contextPolicy"}},
		"then": domain.Row{
			"required": []string{"id", "sessionId", "projectId", "branchId", "goal", "modality", "mode", "budget", "contextPolicy"},
			"properties": domain.Row{
				"budget":            domain.Row{"required": []string{"maxSteps", "maxImages", "maxAudio", "maxVideos", "maxOutputTokens", "maxDurationSeconds"}},
				"referenceAssetIds": false,
			},
		},
	}, {
		"if":   domain.Row{"properties": domain.Row{"text": domain.Row{"type": "object"}}, "required": []string{"text"}},
		"then": domain.Row{"properties": domain.Row{"modality": domain.Row{"type": "string", "enum": []string{"", "text"}}}},
	}, {
		"if": domain.Row{"required": []string{"imageCapabilityId"}},
		"then": domain.Row{"required": []string{"modality", "budget"}, "properties": domain.Row{
			"modality":          domain.Row{"const": "image"},
			"mode":              domain.Row{"const": "delegate"},
			"budget":            domain.Row{"required": []string{"maxImages"}, "properties": domain.Row{"maxImages": domain.Row{"const": 1}}},
			"referenceAssetIds": domain.Row{"type": "array", "maxItems": 3, "items": domain.Row{"type": "string", "format": "uuid"}},
			"referenceInputs":   domain.Row{"type": "array", "maxItems": 0},
			"imageEdit":         domain.Row{"type": "null"}, "contextPolicy": domain.Row{"type": "null"}, "methodSelection": domain.Row{"type": "null"}, "promptSelection": domain.Row{"type": "null"},
			"speechSegment": domain.Row{"type": "null"}, "speech": domain.Row{"type": "null"}, "video": domain.Row{"type": "null"}, "text": domain.Row{"type": "null"},
			"skillRef": domain.Row{"const": ""}, "promptPreviewId": domain.Row{"const": ""}, "expectedBriefDigest": domain.Row{"const": ""}, "expectedReferenceModel": domain.Row{"const": ""},
		}},
	}, {
		"if":   domain.Row{"required": []string{"imageCapabilityId"}, "properties": domain.Row{"imageCapabilityId": domain.Row{"const": "image.generate"}}},
		"then": domain.Row{"properties": domain.Row{"referenceAssetIds": domain.Row{"type": "array", "maxItems": 0}}},
	}}
	schema["description"] = "Generic run creation. Defaults follow harness.CreateRunRequest/createRun and Budget.Defaults. contextPolicy uses the strict complete decoder; protected image requests are a distinct schema."
}
