package httpapi

import (
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestDecisionRuntimeOpenAPIValidJSONAndExplicitSingleStep(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	if paths["/runtime/decision-quotes"] == nil {
		t.Fatal("decision quote route not published")
	}
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	validate := dramaProductionValidator(t, schemas, ref("RuntimeCreateRun"))
	input := domain.Row{"configurationId": strings.Repeat("a", 64), "quoteCredits": 12, "state": domain.Row{"candidate": "original material", "accepted": false, "count": 0}, "questions": domain.Row{"q": domain.Row{"type": "noul"}}}
	request := domain.Row{"id": "11111111-1111-4111-8111-111111111111", "sessionId": "22222222-2222-4222-8222-222222222222", "projectId": "33333333-3333-4333-8333-333333333333", "branchId": "44444444-4444-4444-8444-444444444444", "goal": "Evaluate the original material", "mode": "delegate", "modality": "decision", "budget": domain.Row{"maxSteps": 1, "maxImages": 0, "maxAudio": 0, "maxVideos": 0, "maxOutputTokens": 128, "maxDurationSeconds": 600}, "decision": input}
	if err := validate.Validate(dramaProductionJSON(t, request)); err != nil {
		t.Fatal("real decision input rejected", err)
	}
	for _, mutate := range []func(domain.Row){func(v domain.Row) { delete(v, "sessionId") }, func(v domain.Row) { v["mode"] = "discuss" }, func(v domain.Row) { v["modality"] = "text" }, func(v domain.Row) { v["budget"] = domain.Row{"maxSteps": 2} }} {
		bad := domain.DecodeRow(dramaProductionJSON(t, request))
		mutate(bad)
		if validate.Validate(dramaProductionJSON(t, bad)) == nil {
			t.Fatal("decision schema admitted missing identity, mixed modality or multiple calls", bad)
		}
	}
	read := schemas["RuntimeRun"].(domain.Row)["properties"].(domain.Row)["decision"].(domain.Row)
	if read["anyOf"] == nil {
		t.Fatal("typed decision input must retain nullable response semantics")
	}
}
