package httpapi

import "orafo/internal/domain"

func registerRuntimeReferenceFenceOpenAPI(paths, schemas domain.Row) {
	version := domain.Row{"type": "integer", "format": "int64", "minimum": 1, "maximum": 9007199254740991}
	source := obj(domain.Row{"entityRevision": version, "takeRevision": version, "sha256": domain.Row{"type": "string", "pattern": "^[0-9a-fA-F]{64}$"}, "bindingId": UUIDSchema(), "bindingRevision": version, "legacyBoardItemId": UUIDSchema(), "legacyBoardItemRevision": version}, "entityRevision", "takeRevision", "sha256")
	source["dependentRequired"] = domain.Row{"bindingId": []string{"bindingRevision"}, "bindingRevision": []string{"bindingId"}, "legacyBoardItemId": []string{"legacyBoardItemRevision"}, "legacyBoardItemRevision": []string{"legacyBoardItemId"}}
	source["not"] = domain.Row{"required": []string{"bindingId", "legacyBoardItemId"}}
	schemas["RuntimeReferenceSourceVersion"] = source
	schemas["RuntimeProjectReferenceFence"] = obj(domain.Row{"entityId": UUIDSchema(), "takeId": UUIDSchema(), "assetId": UUIDSchema(), "sourceVersion": ref("RuntimeReferenceSourceVersion")}, "entityId", "takeId", "assetId", "sourceVersion")
	schemas["RuntimeShotPropBindingFence"] = obj(domain.Row{"bindingId": UUIDSchema(), "bindingRevision": version}, "bindingId", "bindingRevision")
	schemas["RuntimeShotReferenceTargetFence"] = obj(domain.Row{"entityId": UUIDSchema(), "entityRevision": version, "propBindings": domain.Row{"type": "array", "maxItems": 3, "items": ref("RuntimeShotPropBindingFence")}}, "entityId", "entityRevision", "propBindings")
	schemas["RuntimeReferenceFence"] = obj(domain.Row{"references": domain.Row{"type": "array", "maxItems": 3, "items": ref("RuntimeProjectReferenceFence")}, "target": ref("RuntimeShotReferenceTargetFence")}, "references")
	schemas["RuntimeReferenceFence"].(domain.Row)["description"] = "Optional strict image-reference admission fence, in exactly the sent referenceAssetIds order. Current entity/Take revisions, original asset SHA and a supplied fixed confirmed project binding are verified under the same transaction locks as Run/outbox insertion, then again before the first attempt/budget record. Without bindingId the Take must be currently selected; legacyBoardItemId also pins the original legacy reference placement and is mutually exclusive with bindingId. Changes/revocation before Run acceptance reject without a Run or hold; changes before first dispatch reject without a new attempt/hold. Accepted Runs retain the original fence; later changes never rewrite a dispatched original or authorize unknown retries. Legacy requests omitting this field retain their existing asset-id contract. This scope covers project-wide fixed bindings, legacy project reference placements and selected recipe Takes; specialized asset-use/rights records retain their separate existing admission gates. This neither adopts a Take nor grants generation or billing authority."
	schemas["RuntimeReferenceFence"].(domain.Row)["description"] = schemas["RuntimeReferenceFence"].(domain.Row)["description"].(string) + " A shot target freezes its actual entity revision and the complete active object-role prop binding set, including an explicit empty array. Shot prop references require their exact target-specific confirmed fixed whole include binding, current selected accepted Take and original source snapshot. All character, location and prop images share the existing three-image limit. Current novel source/canon/review note pins are checked for consumed props. Target/source changes are also checked at the last local gate before a newly owned provider dispatch; already dispatched unknown operations retain their original recovery identity."
	for _, name := range []string{"RuntimeCreateRun", "RuntimeRun", "RuntimeRunRead"} {
		if schema, ok := schemas[name].(domain.Row); ok {
			if properties, ok := schema["properties"].(domain.Row); ok {
				properties["referenceFence"] = nullable(ref("RuntimeReferenceFence"))
			}
		}
	}
}
