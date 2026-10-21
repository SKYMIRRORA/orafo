package httpapi

import "orafo/internal/domain"

func registerCouncilObservationOpenAPI(schemas domain.Row) {
	version := domain.Row{"type": "integer", "enum": []int{1, 2, 3}, "description": "Missing/zero input preserves current config, missing old report means v1. v2 requires an explicit at-least23 model step ceiling; old reports never gain tools. v3 is the product team and does not replace a saved v1 or v2 report."}
	tier := domain.Row{"type": "string", "enum": []string{"duty", "full"}, "description": "Product team only. duty is the six-function day roster. full is all fourteen seats. Empty on versions 1 and 2."}
	for _, name := range []string{"CouncilConfig", "CouncilConfigInput"} {
		props := openAPIMap(openAPIMap(schemas[name])["properties"])
		props["observationVersion"] = version
		props["productTeamTier"] = tier
	}
	array := func(name string) domain.Row { return domain.Row{"type": "array", "items": ref(name)} }
	strings := domain.Row{"type": "array", "items": StringSchema()}
	stamp := domain.Row{"type": "string", "format": "date-time"}
	schemas["CouncilObservationLimits"] = obj(domain.Row{"maxIndependentSteps": domain.Row{"type": "integer", "const": 2}, "maxToolsPerTurn": domain.Row{"type": "integer", "const": 4}, "baseModelCalls": domain.Row{"type": "integer", "const": 21}, "maxRepairs": domain.Row{"type": "integer", "const": 2}, "minimumModelCalls": domain.Row{"type": "integer", "const": 23}, "maxReceiptBytes": domain.Row{"type": "integer", "const": 16000}}, "maxIndependentSteps", "maxToolsPerTurn", "baseModelCalls", "maxRepairs", "minimumModelCalls", "maxReceiptBytes")
	schemas["CouncilToolInfo"] = obj(domain.Row{"id": StringSchema(), "title": StringSchema(), "version": domain.Row{"type": "integer", "const": 2}, "effectClass": domain.Row{"type": "string", "const": "read"}, "availability": domain.Row{"type": "string", "enum": []string{"available", "unavailable"}}, "scope": StringSchema(), "description": StringSchema(), "gaps": strings}, "id", "title", "version", "effectClass", "availability", "scope", "description", "gaps")
	schemas["CouncilExternalSource"] = obj(domain.Row{"id": StringSchema(), "title": StringSchema(), "url": domain.Row{"type": "string", "format": "uri"}, "sourceType": StringSchema(), "format": StringSchema(), "enabled": boolSchema(), "coverage": StringSchema()}, "id", "title", "url", "sourceType", "format", "enabled", "coverage")
	schemas["CouncilObservationReceipt"] = obj(domain.Row{"id": UUIDSchema(), "toolName": StringSchema(), "toolVersion": domain.Row{"type": "integer", "const": 2}, "runId": UUIDSchema(), "callId": StringSchema(), "step": domain.Row{"type": "integer", "const": 1}, "status": domain.Row{"type": "string", "enum": []string{"observed", "unavailable", "denied", "failed"}}, "observedAt": stamp, "sourceType": StringSchema(), "sourceUrl": domain.Row{"type": "string", "format": "uri"}, "publishedAt": stamp, "fetchedAt": stamp, "coverage": StringSchema(), "gaps": strings, "data": domain.Row{"type": "object", "additionalProperties": true, "description": "Bounded actual read result, untrusted. External data.status may be ok/no_content/no_matches/unavailable; observed only proves the call happened."}, "contentHash": domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$", "description": "SHA256 of canonical final returned data JSON, including empty data on overflow; not provider media integrity."}}, "id", "toolName", "toolVersion", "runId", "callId", "step", "status", "observedAt", "sourceType", "coverage", "gaps", "data", "contentHash")
	props := openAPIMap(openAPIMap(schemas["CouncilOverview"])["properties"])
	props["productTeam"] = array("CouncilAgent")
	props["tools"] = array("CouncilToolInfo")
	props["sources"] = array("CouncilExternalSource")
	props["observationLimits"] = ref("CouncilObservationLimits")
	props = openAPIMap(openAPIMap(schemas["CouncilReport"])["properties"])
	props["observationVersion"] = version
	props["observations"] = array("CouncilObservationReceipt")
	openAPIMap(openAPIMap(schemas["CouncilCapabilities"])["properties"])["observationToolsSupported"] = boolSchema()
}
