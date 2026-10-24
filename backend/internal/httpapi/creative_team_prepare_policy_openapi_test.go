package httpapi

import (
	"orafo/internal/creativeteam"
	"strings"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/harness"
)

func TestCreativeTeamPreparePolicyOpenAPIPublicCapsAndClosedReferences(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	path := "/runtime/drama-agents/v1/prepare-policy"
	paths[path] = domain.Row{"post": domain.Row{"summary": "existing method must survive"}}
	registerCreativeTeamPreparePolicyOpenAPI(paths, schemas)
	methods := paths[path].(domain.Row)
	if methods["post"] == nil {
		t.Fatal("registration replaced other method")
	}
	op := methods["get"].(domain.Row)
	security := op["security"].([]domain.Row)
	if len(security) != 2 || security[0]["sessionCookie"] == nil || security[1]["bearerAuth"] == nil {
		t.Fatal("creator policy must preserve both platform authentication alternatives", security)
	}
	parameters := op["parameters"].([]domain.Row)
	if len(parameters) != 4 {
		t.Fatal(parameters)
	}
	for _, p := range parameters {
		if p["in"] != "query" || p["required"] != true {
			t.Fatal("incomplete scoped query", p)
		}
	}
	for _, status := range []string{"200", "400", "401", "403", "404", "409", "424"} {
		if op["responses"].(domain.Row)[status] == nil {
			t.Fatal("missing error", status)
		}
	}
	schema := schemas["DramaPreparePolicy"].(domain.Row)
	properties := schema["properties"].(domain.Row)
	for _, private := range []string{"professionalPrompt", "document", "definition", "recipe", "creativeTeam", "configurationId", "workspaceId", "actorId"} {
		if properties[private] != nil {
			t.Fatal("creator policy reveals internal field", private)
		}
	}
	limits := properties["limits"].(domain.Row)
	if len(limits["properties"].(domain.Row)) != 11 || len(limits["required"].([]string)) != 11 {
		t.Fatal("not the full existing limit contract", limits)
	}
	value := harness.DramaPreparePolicy{ProjectID: "11111111-1111-4111-8111-111111111111", BranchID: "22222222-2222-4222-8222-222222222222", TargetObjectID: "33333333-3333-4333-8333-333333333333", TaskType: "episode.draft", RoleID: "episode_writer", RoleRevision: 1, Available: true, PolicyDigest: strings.Repeat("a", 64), DefinitionSource: "legacy_builtin", Limits: map[string]int{"inputTokenLimit": 200000, "outputTokenLimit": 16384, "maxModelSteps": 8, "maxToolCalls": 64, "maxContextBytes": 2097152, "maxContextItems": 16, "maxObservationFrames": 0, "maxAudioSeconds": 0, "deadlineMs": 86400000, "maxSchemaRepairRounds": 0, "maxSemanticReworkRounds": 4}}
	validator := dramaProductionValidator(t, schemas, ref("DramaPreparePolicy"))
	value.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "disabled"}
	if err := validator.Validate(dramaProductionJSON(t, value)); err != nil {
		t.Fatal("actual DTO rejected", err)
	}
	unsafe := dramaProductionJSON(t, value).(map[string]any)
	unsafe["professionalPrompt"] = "private"
	if validator.Validate(unsafe) == nil {
		t.Fatal("private field accepted")
	}
	// Compile every response reference, including the actual harness error shape.
	for _, response := range op["responses"].(domain.Row) {
		shape := response.(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
		dramaProductionValidator(t, schemas, shape)
	}
}
