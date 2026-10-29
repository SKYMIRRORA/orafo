package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// Register last: the ordinary Run defaults and specialized modules retain their
// original contracts; this adds one explicitly selected standalone modality.
func registerDecisionRuntimeOpenAPI(paths, schemas domain.Row) {
	question := obj(domain.Row{"type": rwfEnum("choice", "noul", "score"), "instructions": StringSchema(), "criteria": ref("RuntimeCoreJSONValue")}, "type")
	question["allOf"] = []domain.Row{
		{"if": domain.Row{"properties": domain.Row{"type": domain.Row{"const": "choice"}}}, "then": domain.Row{"required": []string{"criteria"}, "properties": domain.Row{"criteria": domain.Row{"type": "object", "minProperties": 1, "maxProperties": 255, "additionalProperties": StringSchema()}}}},
		{"if": domain.Row{"properties": domain.Row{"type": domain.Row{"const": "score"}}}, "then": domain.Row{"required": []string{"criteria"}, "properties": domain.Row{"criteria": domain.Row{"type": "array", "minItems": 2, "maxItems": 255, "items": StringSchema()}}}},
	}
	schemas["DecisionRuntimeQuestion"] = question
	inputs := domain.Row{"state": ref("RuntimeCoreJSONValue"), "questions": domain.Row{"type": "object", "minProperties": 1, "maxProperties": 16, "additionalProperties": ref("DecisionRuntimeQuestion")}, "configurationId": rwfHash(), "quoteCredits": rwfInt(1, 9007199254740991)}
	schemas["DecisionRuntimeInput"] = obj(inputs, "state", "questions", "configurationId", "quoteCredits")
	preview := domain.Row{}
	for k, v := range inputs {
		preview[k] = v
	}
	schemas["DecisionRuntimeQuoteInput"] = obj(preview, "state", "questions")
	schemas["DecisionRuntimeQuote"] = rwfResponse(schemas, gateway.DecisionRuntimeQuote{})
	schemas["DecisionRuntimeQuoteRequest"] = obj(domain.Row{"projectId": UUIDSchema(), "branchId": UUIDSchema(), "input": ref("DecisionRuntimeQuoteInput")}, "projectId", "input")
	jsonContent := func(s domain.Row) domain.Row { return domain.Row{"application/json": domain.Row{"schema": s}} }
	responses := domain.Row{"200": domain.Row{"description": "Explicit versioned quote only; no Run, provider request or reservation.", "content": jsonContent(ref("DecisionRuntimeQuote"))}}
	for _, code := range []string{"400", "401", "403", "404", "409", "503"} {
		responses[code] = domain.Row{"description": "Current identity, model, explicit tariff or configuration unavailable. Preserve original request identities.", "content": jsonContent(ref("RuntimeCoreError"))}
	}
	paths["/runtime/decision-quotes"] = domain.Row{"post": domain.Row{"summary": "Quote an explicit standalone SystemOne decision under current project authority; never auto-enable existing agent or Council requests", "requestBody": domain.Row{"required": true, "content": jsonContent(ref("DecisionRuntimeQuoteRequest"))}, "responses": responses}}
	create, ok := schemas["RuntimeCreateRun"].(domain.Row)
	if !ok {
		return
	}
	create["properties"].(domain.Row)["decision"] = nullable(ref("DecisionRuntimeInput"))
	create["properties"].(domain.Row)["modality"] = rwfEnum("", "text", "image", "speech", "video", "decision")
	if run, ok := schemas["RuntimeRun"].(domain.Row); ok {
		run["properties"].(domain.Row)["decision"] = nullable(ref("DecisionRuntimeInput"))
		run["properties"].(domain.Row)["decisionQuote"] = nullable(ref("DecisionRuntimeQuote"))
	}
	budget := obj(domain.Row{"maxSteps": domain.Row{"const": 1}, "maxImages": domain.Row{"const": 0}, "maxAudio": domain.Row{"const": 0}, "maxVideos": domain.Row{"const": 0}, "maxOutputTokens": rwfInt(1, 16384), "maxDurationSeconds": rwfInt(1, 86400)}, "maxSteps")
	conditions, _ := create["allOf"].([]domain.Row)
	conditions = append(conditions, domain.Row{"if": domain.Row{"required": []string{"modality"}, "properties": domain.Row{"modality": domain.Row{"const": "decision"}}}, "then": domain.Row{"required": []string{"id", "sessionId", "goal", "decision", "mode", "budget"}, "properties": domain.Row{"id": UUIDSchema(), "sessionId": UUIDSchema(), "mode": domain.Row{"const": "delegate"}, "decision": ref("DecisionRuntimeInput"), "budget": budget}}, "else": domain.Row{"properties": domain.Row{"decision": domain.Row{"type": "null"}}}})
	create["allOf"] = conditions
}
