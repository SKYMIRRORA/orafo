package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func agentMediaOpenAPIFixture() (domain.Row, domain.Row) {
	paths := domain.Row{}
	schemas := domain.Row{"Error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message"), "RuntimeRunRead": obj(domain.Row{"agentMedia": StringSchema()}), "RuntimeRun": obj(domain.Row{"agentMedia": StringSchema()})}
	registerCreativeTeamOpenAPI(paths, schemas)
	registerAgentMediaOpenAPI(paths, schemas)
	return paths, schemas
}

func agentMediaCopyRow(value domain.Row) domain.Row {
	out := domain.Row{}
	for key, item := range value {
		out[key] = item
	}
	return out
}

func TestAgentMediaOpenAPIMatchesFiveActualPrivateRoutes(t *testing.T) {
	paths, _ := agentMediaOpenAPIFixture()
	service := harness.NewService(nil, nil, nil)
	actual := map[string]bool{}
	if err := chi.Walk(service.Handler().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(route, "/developer-agent-media/v1/") {
			actual[method+" /runtime"+route] = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	count := 0
	for path, methods := range paths {
		if !strings.HasPrefix(path, "/runtime/developer-agent-media/v1/") {
			continue
		}
		for method, entry := range methods.(domain.Row) {
			key := strings.ToUpper(method) + " " + path
			if !actual[key] {
				t.Fatal("phantom media route", key)
			}
			delete(actual, key)
			count++
			op := entry.(domain.Row)
			unavailable, ok := op["responses"].(domain.Row)["503"].(domain.Row)
			if !ok || !strings.Contains(unavailable["description"].(string), "only GET") {
				t.Fatal("storage uncertainty must retain original identities without replacement", key)
			}
			security := op["security"].([]domain.Row)
			if len(security) != 1 || security[0]["sessionCookie"] == nil {
				t.Fatal("media route promises nondeveloper token access", key)
			}
			for _, variable := range []string{"commandID", "runID"} {
				if !strings.Contains(path, "{"+variable+"}") {
					continue
				}
				found := false
				for _, p := range op["parameters"].([]domain.Row) {
					if p["name"] == variable && p["in"] == "path" && p["required"] == true && domain.DecodeRow(p["schema"])["format"] == "uuid" {
						found = true
					}
				}
				if !found {
					t.Fatal("missing actual UUID path parameter", key, variable)
				}
			}
			route := strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(path, "/runtime"), "{commandID}", "11111111-1111-4111-8111-111111111111"), "{runID}", "22222222-2222-4222-8222-222222222222")
			request := httptest.NewRequest(strings.ToUpper(method), route, strings.NewReader(`{}`))
			response := httptest.NewRecorder()
			service.Handler().ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("unauthorized media route reached storage %s: %d", key, response.Code)
			}
		}
	}
	if count != 5 || len(actual) != 0 {
		t.Fatalf("route discovery mismatch count=%d remaining=%v", count, actual)
	}
	policy := paths["/runtime/developer-agent-media/v1/policy"].(domain.Row)["get"].(domain.Row)
	for _, parameter := range policy["parameters"].([]domain.Row) {
		if parameter["name"] == "personaId" {
			roles := parameter["schema"].(domain.Row)["enum"].([]string)
			if len(roles) != 36 {
				t.Fatal("read-only policy must describe every registered role, including no-media empty capability lists")
			}
		}
	}
	prepare := paths["/runtime/developer-agent-media/v1/prepare"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)
	admit := paths["/runtime/developer-agent-media/v1/admit"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)
	if prepare["200"] == nil || prepare["201"] == nil || admit["200"] == nil || admit["202"] == nil {
		t.Fatal("new/replay actual success status omitted")
	}
}

func agentMediaSchemaIntent(modality, role string) domain.Row {
	const id = "11111111-1111-4111-8111-111111111111"
	value := domain.Row{"schemaVersion": 1, "kind": harness.AgentMediaKindV1, "commandId": id, "runId": "22222222-2222-4222-8222-222222222222", "personaId": role, "projectId": id, "targetObjectId": id, "expectedRevision": 1, "modality": modality, "goal": "明确制作要求"}
	if modality == "speech" {
		value["speech"] = domain.Row{"text": "明确配音原文", "voice": "Cherry", "language": "Chinese"}
	}
	if modality == "video" {
		value["video"] = domain.Row{"durationSeconds": 6, "resolution": "768P", "ratio": "16:9"}
	}
	return value
}

func TestAgentMediaOpenAPIPrepareOnlyPublicIntentAndExactRoleChannels(t *testing.T) {
	_, schemas := agentMediaOpenAPIFixture()
	validator := dramaProductionValidator(t, schemas, ref("AgentMediaPrepareRequest"))
	for _, c := range []struct{ modality, role string }{{"image", "art"}, {"image", "scene_designer"}, {"image", "prop_designer"}, {"image", "storyboard_artist"}, {"image", "shot_execution"}, {"speech", "sound"}, {"speech", "voice_director"}, {"speech", "localization_editor"}, {"speech", "accessibility_editor"}, {"video", "shot_execution"}} {
		if err := validator.Validate(dramaProductionJSON(t, agentMediaSchemaIntent(c.modality, c.role))); err != nil {
			t.Fatal(c, err)
		}
	}
	for _, change := range []func(domain.Row){
		func(v domain.Row) { v["agentMedia"] = domain.Row{} }, func(v domain.Row) { v["binding"] = domain.Row{} }, func(v domain.Row) { v["definition"] = domain.Row{} }, func(v domain.Row) { v["source"] = domain.Row{} }, func(v domain.Row) { v["budget"] = domain.Row{} }, func(v domain.Row) { v["modelConfigurationId"] = strings.Repeat("a", 64) },
		func(v domain.Row) { v["personaId"] = "producer" }, func(v domain.Row) { v["personaId"] = "image_prompt_compiler" }, func(v domain.Row) { v["modality"] = "music" }, func(v domain.Row) { v["expectedRevision"] = 0 }, func(v domain.Row) { v["goal"] = " " }, func(v domain.Row) { v["imageProvider"] = "other" }, func(v domain.Row) { v["speech"] = domain.Row{} }, func(v domain.Row) { v["referenceAssetIds"] = []string{"11111111-1111-4111-8111-111111111111"} },
	} {
		value := agentMediaSchemaIntent("image", "art")
		change(value)
		if validator.Validate(dramaProductionJSON(t, value)) == nil {
			t.Fatal("private, unsupported or cross-role intent accepted", value)
		}
	}
	for _, modality := range []string{"speech", "video"} {
		role, key := "sound", "speech"
		if modality == "video" {
			role, key = "shot_execution", "video"
		}
		v := agentMediaSchemaIntent(modality, role)
		delete(v, key)
		if validator.Validate(dramaProductionJSON(t, v)) == nil {
			t.Fatal("required actual media controls absent", modality)
		}
	}
	v := agentMediaSchemaIntent("video", "animation_designer")
	if validator.Validate(dramaProductionJSON(t, v)) == nil {
		t.Fatal("generic video pretends animation implementation")
	}
}

func TestAgentMediaOpenAPILimitsAndConfirmationStayClosed(t *testing.T) {
	_, schemas := agentMediaOpenAPIFixture()
	limits := dramaProductionValidator(t, schemas, ref("AgentMediaLimits"))
	for _, v := range []creativeteam.MediaLimits{{}, {MaxImages: 1, MaxDurationSeconds: 1800}, {MaxSpeechCharacters: 600, MaxDurationSeconds: 60}, {MaxVideoSeconds: 30, MaxDurationSeconds: 1}} {
		if err := limits.Validate(dramaProductionJSON(t, v)); err != nil {
			t.Fatal(err)
		}
	}
	for key, max := range map[string]int{"maxImages": 1, "maxSpeechCharacters": 600, "maxVideoSeconds": 30, "maxDurationSeconds": 1800} {
		for _, value := range []int{-1, max + 1} {
			v := domain.Row{"maxImages": 0, "maxSpeechCharacters": 0, "maxVideoSeconds": 0, "maxDurationSeconds": 0}
			v[key] = value
			if limits.Validate(dramaProductionJSON(t, v)) == nil {
				t.Fatal("hard media cap omitted", key, value)
			}
		}
	}
	confirm := dramaProductionValidator(t, schemas, ref("AgentMediaAdmitRequest"))
	v := domain.Row{"prepareCommandId": "11111111-1111-4111-8111-111111111111", "inputDigest": strings.Repeat("a", 64), "quoteDigest": strings.Repeat("b", 64)}
	if err := confirm.Validate(dramaProductionJSON(t, v)); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"inputDigest", "quoteDigest", "prepareCommandId"} {
		bad := agentMediaCopyRow(v)
		delete(bad, key)
		if confirm.Validate(dramaProductionJSON(t, bad)) == nil {
			t.Fatal("confirmation not bound to original input and quote", key)
		}
	}
	v["confirmed"] = true
	if confirm.Validate(dramaProductionJSON(t, v)) == nil {
		t.Fatal("boolean confirmation replaced exact receipt")
	}
}

func TestAgentMediaOpenAPIPublicMetadataAndConfigurationSchema(t *testing.T) {
	_, schemas := agentMediaOpenAPIFixture()
	validator := dramaProductionValidator(t, schemas, ref("AgentMediaMetadata"))
	hash := strings.Repeat("a", 64)
	metadata := domain.Row{"schemaVersion": 1, "kind": harness.AgentMediaKindV1, "personaId": "art", "operationId": "drama.media.image.create", "definitionRef": creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: "art", Revision: 1, Digest: hash}, "prepareCommandId": "11111111-1111-4111-8111-111111111111", "inputDigest": hash, "sourceDigest": hash, "quoteDigest": hash}
	if err := validator.Validate(dramaProductionJSON(t, metadata)); err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"definition", "source", "modelConfigurationId", "referenceConfigurationId", "references", "quote"} {
		bad := agentMediaCopyRow(metadata)
		bad[private] = domain.Row{}
		if validator.Validate(dramaProductionJSON(t, bad)) == nil {
			t.Fatal("private binding documented as public metadata", private)
		}
	}
	for _, name := range []string{"RuntimeRun", "RuntimeRunRead"} {
		raw, _ := json.Marshal(schemas[name])
		if !strings.Contains(string(raw), "AgentMediaMetadata") {
			t.Fatal("ordinary public Run schema misses safe media view", name)
		}
	}
	shape := schemas["RuntimeWorkflowSource_orafo_internal_creativeteam_MediaLimits"].(domain.Row)
	if rwfProps(shape)["maxSpeechCharacters"].(domain.Row)["maximum"] != 600 {
		t.Fatal("creative team media caps lost in reflected configuration schema")
	}
}

func TestAgentMediaOpenAPIPreparedUsesPublicLowercaseQuote(t *testing.T) {
	_, schemas := agentMediaOpenAPIFixture()
	validator := dramaProductionValidator(t, schemas, ref("AgentMediaPrepared"))
	const id = "11111111-1111-4111-8111-111111111111"
	hash := strings.Repeat("a", 64)
	quote := domain.Row{"version": "fixed-test-price", "sku": "fixed-test-sku", "model": "fixed-test-model", "credits": 1}
	value := domain.Row{"schemaVersion": 1, "kind": harness.AgentMediaKindV1, "commandId": id, "runId": id, "personaId": "art", "inputDigest": hash, "quoteDigest": hash, "sourceDigest": hash, "definitionRef": creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: "art", Revision: 1, Digest: hash}, "model": "fixed-test-model", "configurationId": hash, "quote": quote, "request": harness.CreateRunRequest{ID: id, SessionID: id, ProjectID: id, TargetObjectID: id, Goal: "fixed test source and intent", Modality: "image", Mode: "delegate", Budget: harness.Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}, "recordedAt": "2026-10-25T00:00:00Z"}
	if err := validator.Validate(dramaProductionJSON(t, value)); err != nil {
		t.Fatal(err)
	}
	value["quote"] = domain.Row{"Version": "fixed-test-price", "SKU": "fixed-test-sku", "Model": "fixed-test-model", "Credits": 1}
	if validator.Validate(dramaProductionJSON(t, value)) == nil {
		t.Fatal("private pricelist persistence casing accepted as public quote")
	}
}
