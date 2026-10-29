package httpapi

import "orafo/internal/domain"

// A selected recipe is an explicit fixed single-slot input, never a team-wide
// schedule or an authority to expand the original task's registered tools.
func registerCreativeTeamRuntimeSelectionOpenAPI(paths, schemas domain.Row) {
	schemas["CreativeTeamRuntimeSelection"] = obj(domain.Row{"recipeRef": obj(domain.Row{"kind": rwfEnum("recipe"), "id": rwfNonblank(128), "revision": rwfInt(1, 9007199254740991), "digest": rwfHash()}, "kind", "id", "revision", "digest"), "slotId": rwfNonblank(128)}, "recipeRef", "slotId")
	for _, name := range []string{"DramaProductionPrepareRequest", "DramaKnowledgePreviewRequest", "DramaMemoryPreviewRequest"} {
		if row, ok := schemas[name].(domain.Row); ok {
			row["properties"].(domain.Row)["teamRecipeSelection"] = nullable(ref("CreativeTeamRuntimeSelection"))
		}
	}
	if row, ok := schemas["DramaKnowledgePreviewMetadata"].(domain.Row); ok {
		row["properties"].(domain.Row)["teamRecipeSelection"] = ref("CreativeTeamRuntimeSelection")
	}
	if row, ok := schemas["DramaPreparePolicy"].(domain.Row); ok {
		row["properties"].(domain.Row)["slotId"] = rwfNonblank(128)
	}
	for _, path := range []string{"/runtime/drama-agents/v1/prepare-policy", "/runtime/drama-agents/v1/knowledge-sources", "/runtime/drama-agents/v1/knowledge-previews/{previewID}", "/runtime/drama-agents/v1/memory-previews/{retrievalID}"} {
		methods, ok := paths[path].(domain.Row)
		if !ok {
			continue
		}
		op, ok := methods["get"].(domain.Row)
		if !ok {
			continue
		}
		params, _ := op["parameters"].([]domain.Row)
		op["parameters"] = append(params, domain.Row{"name": "teamRecipeSelection", "in": "query", "required": false, "schema": domain.Row{"type": "string", "minLength": 1, "maxLength": 4096}, "description": "Optional JSON encoding of one exact CreativeTeamRuntimeSelection. Omit for the original standalone/default path; never infer the latest recipe or another slot."})
	}
	if row, ok := schemas["DramaKnowledgeSourcePage"].(domain.Row); ok {
		row["description"] = "Eligible curated sources for the six original and explicitly registered professional text tasks under the exact current or explicitly selected fixed-slot policy. Professional developer authorization, current source/model-input permission, complete-group pins and original recovery remain required; no media grant or automatic source selection."
	}
}
