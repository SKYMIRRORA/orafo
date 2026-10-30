package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/harness"
)

func dramaProductionOpenAPIFixture() (domain.Row, domain.Row) {
	paths, schemas := domain.Row{}, domain.Row{"Error": obj(domain.Row{"code": StringSchema(), "message": StringSchema()}, "code", "message")}
	registerDramaProductionOpenAPI(paths, schemas)
	return paths, schemas
}

func dramaProductionValidator(t *testing.T, schemas domain.Row, schema domain.Row) *jsonschema.Schema {
	t.Helper()
	raw, err := json.Marshal(domain.Row{"$schema": "https://json-schema.org/draft/2020-12/schema", "components": domain.Row{"schemas": schemas}, "allOf": []domain.Row{schema}})
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	const url = "https://orafo.invalid/drama-production-test.json"
	if err = compiler.AddResource(url, doc); err != nil {
		t.Fatal(err)
	}
	compiled, err := compiler.Compile(url)
	if err != nil {
		t.Fatal(err)
	}
	return compiled
}

func dramaProductionJSON(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result any
	if err = json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestDramaProductionOpenAPIRoutesMatchAuthenticatedHandlers(t *testing.T) {
	paths, _ := dramaProductionOpenAPIFixture()
	// The source/preview/usage family is registered beside the original drama
	// contract in the real API and shares the same authenticated route prefix.
	registerDramaKnowledgeOpenAPI(paths, domain.Row{})
	service := harness.NewService(nil, nil, nil)
	actual := map[string]bool{}
	if err := chi.Walk(service.Handler().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(route, "/drama-agents/v1/") {
			actual[method+" /runtime"+route] = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	actualCount := len(actual)
	count := 0
	for path, item := range paths {
		for method, value := range item.(domain.Row) {
			count++
			key := strings.ToUpper(method) + " " + path
			if !actual[key] {
				t.Fatalf("phantom operation %s", key)
			}
			delete(actual, key)
			op := value.(domain.Row)
			if len(op["security"].([]domain.Row)) != 2 {
				t.Fatalf("missing platform authentication %s", key)
			}
			for _, name := range []string{"commandID", "planID", "artifactID"} {
				if !strings.Contains(path, "{"+name+"}") {
					continue
				}
				n := 0
				for _, parameter := range op["parameters"].([]domain.Row) {
					if parameter["name"] == name && parameter["in"] == "path" && parameter["required"] == true && domain.DecodeRow(parameter["schema"])["format"] == "uuid" {
						n++
					}
				}
				if n != 1 {
					t.Fatalf("path variable %s declared %d times on %s", name, n, path)
				}
			}
			url := strings.TrimPrefix(path, "/runtime")
			url = strings.ReplaceAll(strings.ReplaceAll(url, "{planID}", "11111111-1111-4111-8111-111111111111"), "{commandID}", "11111111-1111-4111-8111-111111111111")
			url = strings.ReplaceAll(url, "{artifactID}", "11111111-1111-4111-8111-111111111111")
			w := httptest.NewRecorder()
			service.Handler().ServeHTTP(w, httptest.NewRequest(strings.ToUpper(method), url, strings.NewReader("{invalid")))
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("identity must be checked before malformed input: %s: %d %s", key, w.Code, w.Body.String())
			}
		}
	}
	if count != actualCount || len(actual) != 0 {
		t.Fatalf("actual authenticated routes=%d, documented=%d, missing=%v", actualCount, count, actual)
	}
	if paths["/runtime/drama-agents/v1/plans"].(domain.Row)["get"] != nil {
		t.Fatal("invented collection GET")
	}
}

func TestDramaProductionOpenAPIParameterListsSerializeAsArrays(t *testing.T) {
	paths, _ := dramaProductionOpenAPIFixture()
	wire := dramaProductionJSON(t, paths).(map[string]any)
	for path, item := range wire {
		for method, raw := range item.(map[string]any) {
			parameters, present := raw.(map[string]any)["parameters"]
			if !present {
				continue
			}
			if _, ok := parameters.([]any); !ok {
				t.Fatalf("OpenAPI operation parameters must be omitted or an array: %s %s: %v", method, path, parameters)
			}
		}
	}
}

func TestDramaProductionOpenAPIRecheckAndCandidateRecoveryContracts(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	const id = "11111111-1111-4111-8111-111111111111"
	prepare := paths["/runtime/drama-agents/v1/plans/prepare"].(domain.Row)["post"].(domain.Row)["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	validator := dramaProductionValidator(t, schemas, prepare["schema"].(domain.Row))
	validate := func(value any) error { return validator.Validate(dramaProductionJSON(t, value)) }
	v := dramaProductionJSON(t, prepare["example"]).(map[string]any)
	v["recheckFindingIds"] = []string{id}
	if validate(v) == nil {
		t.Fatal("finding inputs admitted for ordinary draft")
	}
	v["taskType"], v["planId"], v["expectedPlanRevision"], v["candidateArtifactId"] = "script.recheck", id, 1, id
	if err := validate(v); err != nil {
		t.Fatal("fixed candidate recheck rejected", err)
	}
	v["recheckFindingIds"] = []string{id, id}
	if validate(v) == nil {
		t.Fatal("duplicate recheck finding admitted")
	}
	for _, suffix := range []string{"/commands/{commandID}", "/prepares/{commandID}"} {
		op := paths["/runtime/drama-agents/v1"+suffix].(domain.Row)["get"].(domain.Row)
		seenProject, seenBranch := false, false
		for _, p := range op["parameters"].([]domain.Row) {
			seenProject = seenProject || p["name"] == "projectId" && p["in"] == "query" && p["required"] == true
			seenBranch = seenBranch || p["name"] == "branchId" && p["in"] == "query" && p["required"] == false
		}
		if !seenProject || !seenBranch {
			t.Fatal("original receipt scope missing", suffix)
		}
	}
	response := map[string]any{"candidate": harness.DramaMaterializedCandidate{}, "reviews": []any{}, "findingIds": []string{}}
	if err := dramaProductionValidator(t, schemas, ref("DramaProductionCandidateResponse")).Validate(dramaProductionJSON(t, response)); err != nil {
		t.Fatal("candidate envelope does not match HTTP", err)
	}
	response["adoption"] = nil
	if err := dramaProductionValidator(t, schemas, ref("DramaProductionCandidateResponse")).Validate(dramaProductionJSON(t, response)); err != nil {
		t.Fatal("unadopted candidate receipt marker", err)
	}
	response["adoption"] = harness.DramaCandidateAdoption{ArtifactID: id, CommandID: id, ReviewArtifactID: id, Result: domain.Result{CommandID: id, Revisions: map[string]int64{id: 2}}}
	if err := dramaProductionValidator(t, schemas, ref("DramaProductionCandidateResponse")).Validate(dramaProductionJSON(t, response)); err != nil {
		t.Fatal("persisted original adoption marker", err)
	}
	finding := map[string]any{"id": id, "taskId": id, "generation": 1, "artifactId": id, "finding": map[string]any{}, "resolved": true, "targetTaskId": "", "targetGeneration": 0, "targetInputDigest": ""}
	if err := dramaProductionValidator(t, schemas, ref("DramaProductionFindingsResponse")).Validate(dramaProductionJSON(t, map[string]any{"findings": []any{finding}})); err != nil {
		t.Fatal("unmapped historical finding must remain readable", err)
	}
	command := map[string]any{"method": "admit", "receipt": harness.DramaAdmissionReceipt{}, "planId": id}
	if err := dramaProductionValidator(t, schemas, ref("DramaProductionCommandReceipt")).Validate(dramaProductionJSON(t, command)); err != nil {
		t.Fatal("original command recovery receipt mismatch", err)
	}
}

func TestDramaProductionOpenAPIRequestExamplesAndAuthorityBoundary(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	count := 0
	for path, item := range paths {
		op, ok := item.(domain.Row)["post"].(domain.Row)
		if !ok {
			continue
		}
		t.Run(path, func(t *testing.T) {
			count++
			if op["x-orafo-request-body-max-bytes"] != 256<<10 {
				t.Fatal("strict HTTP body bound lost")
			}
			body := op["requestBody"].(domain.Row)
			if body["required"] != true {
				t.Fatal("request body must be explicit")
			}
			media := body["content"].(domain.Row)["application/json"].(domain.Row)
			validator := dramaProductionValidator(t, schemas, media["schema"].(domain.Row))
			value := dramaProductionJSON(t, media["example"])
			if err := validator.Validate(value); err != nil {
				t.Fatalf("published example invalid: %v", err)
			}
			var dest any
			switch {
			case strings.HasSuffix(path, "/plan-proposals/validate"):
				dest = &harness.DramaTaskPlanProposal{}
			case strings.HasSuffix(path, "/memory-commands"):
				dest = &harness.DramaMemoryCommandRequest{}
			case strings.HasSuffix(path, "/memory-preview"):
				dest = &harness.DramaMemoryPreviewRequest{}
			case strings.HasSuffix(path, "/plans/prepare"):
				dest = &struct {
					ProjectID string `json:"projectId"`
					BranchID  string `json:"branchId"`
					harness.DramaPrepareRequest
				}{}
			case path == "/runtime/drama-agents/v1/plans":
				dest = &struct {
					ProjectID string `json:"projectId"`
					BranchID  string `json:"branchId"`
					harness.DramaAdmitRequest
				}{}
			case strings.HasSuffix(path, "/handoffs"):
				dest = &harness.DramaHandoffCommand{}
			case strings.HasSuffix(path, "/reworks/prepare"):
				dest = &harness.DramaReworkCommand{}
			case strings.HasSuffix(path, "/inputs"):
				dest = &struct {
					MessageID             string           `json:"messageId"`
					Kind                  string           `json:"kind"`
					TaskIDs               []string         `json:"taskIds"`
					ExpectedPlanRevision  int64            `json:"expectedPlanRevision"`
					ExpectedTaskRevisions map[string]int64 `json:"expectedTaskRevisions"`
					Text                  string           `json:"text,omitempty"`
				}{}
			case strings.Contains(path, "/shot-candidates/") && strings.HasSuffix(path, "/adopt"):
				dest = &data.DramaDirectorAdoptionRequest{}
			case strings.HasSuffix(path, "/adopt"):
				dest = &data.DramaScriptAdoptionRequest{}
			default:
				t.Fatal("uncovered request DTO", path)
			}
			raw, _ := json.Marshal(value)
			if err := drama.StrictDecode(raw, dest); err != nil {
				t.Fatalf("example cannot decode into actual HTTP DTO: %v", err)
			}
			for _, field := range []string{"actorId", "workspaceId", "configurationId", "dispatchApproved", "receipt", "result"} {
				unsafe := dramaProductionJSON(t, value).(map[string]any)
				unsafe[field] = "forged"
				if validator.Validate(unsafe) == nil {
					t.Fatalf("schema admitted client authority: %s", field)
				}
				bad, _ := json.Marshal(unsafe)
				if drama.StrictDecode(bad, dest) == nil {
					t.Fatalf("actual DTO admitted client authority: %s", field)
				}
			}
			missing := dramaProductionJSON(t, value).(map[string]any)
			delete(missing, "commandId")
			delete(missing, "messageId")
			delete(missing, "id")
			if strings.HasSuffix(path, "/plan-proposals/validate") {
				// This POST only validates a proposal; a command identity would
				// falsely turn its report into a recoverable business operation.
				missing["commandId"] = "11111111-1111-4111-8111-111111111111"
				if validator.Validate(missing) == nil {
					t.Fatal("read-only proposal admitted a business command")
				}
				return
			}
			if validator.Validate(missing) == nil {
				t.Fatal("stable original command identity must be required")
			}
		})
	}
	if count == 0 {
		t.Fatal("missing strict write DTOs")
	}
}

func TestDramaProductionOpenAPIReadProjectionAndAvailability(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	for _, item := range []struct {
		name  string
		value any
	}{
		{"Prepared", harness.DramaPreparedPublic{}}, {"AdmissionReceipt", harness.DramaAdmissionReceipt{}},
		{"DirectorCandidate", data.DramaDirectorCandidate{}},
		{"Plan", harness.ProductionPlan{}}, {"HandoffReceipt", harness.DramaHandoffReceipt{}}, {"ReworkReceipt", harness.DramaReworkReceipt{}},
		{"MaterializedCandidate", harness.DramaMaterializedCandidate{}}, {"AdoptionResult", domain.Result{}},
	} {
		t.Run(item.name, func(t *testing.T) {
			validator := dramaProductionValidator(t, schemas, ref("DramaProduction"+item.name))
			if err := validator.Validate(dramaProductionJSON(t, item.value)); err != nil {
				t.Fatalf("actual encoding/json response shape rejected: %v", err)
			}
		})
	}
	service := harness.NewService(nil, nil, nil)
	service.SetAuthorize(func(*http.Request) (string, string, error) {
		return "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", nil
	})
	w := httptest.NewRecorder()
	service.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/drama-agents/v1/catalog", nil))
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	var catalog any
	if err := json.Unmarshal(w.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if err := dramaProductionValidator(t, schemas, ref("DramaProductionCatalog")).Validate(catalog); err != nil {
		t.Fatal("actual authenticated catalog projection rejected", err)
	}
	var typed drama.CatalogSnapshot
	if err := json.Unmarshal(w.Body.Bytes(), &typed); err != nil {
		t.Fatal(err)
	}
	available := []string{}
	for _, task := range typed.Tasks {
		if task.Available {
			available = append(available, task.TaskType)
		}
	}
	enum := rwfProps(schemas["DramaProductionPrepareRequest"].(domain.Row))["taskType"].(domain.Row)["enum"].([]string)
	if len(enum) != len(available) {
		t.Fatalf("schema availability differs from runtime: %v / %v", enum, available)
	}
	for _, task := range available {
		found := false
		for _, value := range enum {
			found = found || task == value
		}
		if !found {
			t.Fatal("implemented task missing from schema", task)
		}
	}
	for name := range schemas {
		if name == "RuntimeWorkflowSource_orafo_internal_harness_Run" {
			t.Fatal("a drama receipt must not expose the private Run DTO")
		}
	}
	responses := paths["/runtime/drama-agents/v1/plans"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)
	if responses["202"] == nil || responses["200"] != nil {
		t.Fatal("admission must return accepted original receipt, not synchronous completion")
	}
}

func TestDramaProductionOpenAPIRejectsUnimplementedAndGenericAuthority(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	prepare := paths["/runtime/drama-agents/v1/plans/prepare"].(domain.Row)["post"].(domain.Row)
	media := prepare["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	validator := dramaProductionValidator(t, schemas, media["schema"].(domain.Row))
	for _, test := range []struct {
		name string
		edit func(map[string]any)
	}{
		{"unavailable role", func(v map[string]any) { v["taskType"] = "producer.plan" }},
		{"media budget", func(v map[string]any) { v["budget"].(map[string]any)["maxImages"] = 1 }},
		{"incomplete limits", func(v map[string]any) { delete(v["limits"].(map[string]any), "maxContextBytes") }},
		{"observation expansion", func(v map[string]any) { v["limits"].(map[string]any)["maxObservationFrames"] = 1 }},
		{"existing plan without revision", func(v map[string]any) { v["planId"] = "11111111-1111-4111-8111-111111111111" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := dramaProductionJSON(t, media["example"]).(map[string]any)
			test.edit(v)
			if validator.Validate(v) == nil {
				t.Fatal("dedicated text admission contract accepted expanded authority")
			}
		})
	}
	for _, test := range []struct{ suffix, field, forbidden string }{
		{"/inputs", "kind", "correct"}, {"/inputs", "kind", "takeover"},
		{"/handoffs", "purpose", "adoption_input"}, {"/handoffs", "action", "adopt"},
	} {
		op := paths["/runtime/drama-agents/v1/plans/{planID}"+test.suffix].(domain.Row)["post"].(domain.Row)
		m := op["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
		v := dramaProductionJSON(t, m["example"]).(map[string]any)
		v[test.field] = test.forbidden
		if dramaProductionValidator(t, schemas, m["schema"].(domain.Row)).Validate(v) == nil {
			t.Fatalf("dedicated route admitted generic/adoption action %s %s", test.field, test.forbidden)
		}
	}
}

func TestDramaProductionOpenAPINullBodyDefaultsMatchStrictDecode(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	mediaAt := func(path string) domain.Row {
		return paths[path].(domain.Row)["post"].(domain.Row)["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	}
	prepare := mediaAt("/runtime/drama-agents/v1/plans/prepare")
	value := dramaProductionJSON(t, prepare["example"]).(map[string]any)
	for _, field := range []string{"branchId", "planId", "candidateArtifactId", "replaceTaskId", "reworkReceiptId", "expectedPlanRevision", "expectedTaskRevision"} {
		value[field] = nil
	}
	for _, field := range []string{"maxImages", "maxAudio", "maxVideos"} {
		value["budget"].(map[string]any)[field] = nil
	}
	for _, field := range []string{"maxObservationFrames", "maxAudioSeconds", "maxSchemaRepairRounds", "maxSemanticReworkRounds"} {
		value["limits"].(map[string]any)[field] = nil
	}
	validator := dramaProductionValidator(t, schemas, prepare["schema"].(domain.Row))
	if err := validator.Validate(value); err != nil {
		t.Fatal("valid new-plan/default-branch zero defaults rejected", err)
	}
	var request struct {
		ProjectID string `json:"projectId"`
		BranchID  string `json:"branchId"`
		harness.DramaPrepareRequest
	}
	raw, _ := json.Marshal(value)
	if err := drama.StrictDecode(raw, &request); err != nil {
		t.Fatal(err)
	}
	if request.BranchID != "" || request.PlanID != "" || request.CandidateArtifactID != "" || request.ReplaceTaskID != "" || request.ReworkReceiptID != "" || request.ExpectedPlanRevision != 0 || request.ExpectedTaskRevision != 0 {
		t.Fatalf("optional null scalar decoding changed: %+v", request)
	}
	if err := request.Budget.Validate(); err != nil || request.Budget.MaxImages != 0 || request.Budget.MaxAudio != 0 || request.Budget.MaxVideos != 0 {
		t.Fatalf("zero-media budget defaults are invalid: %+v %v", request.Budget, err)
	}
	for _, field := range []string{"maxObservationFrames", "maxAudioSeconds", "maxSchemaRepairRounds", "maxSemanticReworkRounds"} {
		if v, ok := request.Limits[field]; !ok || v != 0 {
			t.Fatal("required zero limit must remain present and decode as zero", field)
		}
	}
	// A real source binding changes which optional values are mandatory. Null
	// revisions are not permitted to stand in for the current plan/task version.
	const id = "11111111-1111-4111-8111-111111111111"
	value["planId"] = id
	if validator.Validate(value) == nil {
		t.Fatal("existing plan accepted a null expected revision")
	}
	value["expectedPlanRevision"] = 1
	if err := validator.Validate(value); err != nil {
		t.Fatal("explicit current plan revision rejected", err)
	}
	value["replaceTaskId"] = id
	if validator.Validate(value) == nil {
		t.Fatal("replacement accepted null rework receipt and task revision")
	}
	value["reworkReceiptId"], value["expectedTaskRevision"] = id, 1
	if err := validator.Validate(value); err != nil {
		t.Fatal("explicit current replacement references rejected", err)
	}

	admit := mediaAt("/runtime/drama-agents/v1/plans")
	admitValue := dramaProductionJSON(t, admit["example"]).(map[string]any)
	admitValue["branchId"] = nil
	if err := dramaProductionValidator(t, schemas, admit["schema"].(domain.Row)).Validate(admitValue); err != nil {
		t.Fatal("admission null default branch rejected", err)
	}
	var admission struct {
		ProjectID string `json:"projectId"`
		BranchID  string `json:"branchId"`
		harness.DramaAdmitRequest
	}
	raw, _ = json.Marshal(admitValue)
	if err := drama.StrictDecode(raw, &admission); err != nil || admission.BranchID != "" {
		t.Fatalf("admission default branch drift: %+v %v", admission, err)
	}
	control := mediaAt("/runtime/drama-agents/v1/plans/{planID}/inputs")
	controlValue := dramaProductionJSON(t, control["example"]).(map[string]any)
	controlValue["text"] = nil
	if err := dramaProductionValidator(t, schemas, control["schema"].(domain.Row)).Validate(controlValue); err != nil {
		t.Fatal("optional null control text rejected", err)
	}
	var input struct {
		MessageID             string           `json:"messageId"`
		Kind                  string           `json:"kind"`
		TaskIDs               []string         `json:"taskIds"`
		ExpectedPlanRevision  int64            `json:"expectedPlanRevision"`
		ExpectedTaskRevisions map[string]int64 `json:"expectedTaskRevisions"`
		Text                  string           `json:"text,omitempty"`
	}
	raw, _ = json.Marshal(controlValue)
	if err := drama.StrictDecode(raw, &input); err != nil || input.Text != "" {
		t.Fatalf("control null text drift: %+v %v", input, err)
	}
	for _, parameter := range paths["/runtime/drama-agents/v1/prepares/{commandID}"].(domain.Row)["get"].(domain.Row)["parameters"].([]domain.Row) {
		if parameter["name"] != "branchId" {
			continue
		}
		query := dramaProductionValidator(t, schemas, parameter["schema"].(domain.Row))
		if query.Validate(nil) == nil || query.Validate("") != nil || query.Validate(id) != nil {
			t.Fatal("body null defaults must not make query branchId nullable")
		}
	}
}

func TestDramaProductionOpenAPIRequiredValuesDoNotDefaultNull(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	for path, item := range paths {
		op, ok := item.(domain.Row)["post"].(domain.Row)
		if !ok {
			continue
		}
		media := op["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
		refName := strings.TrimPrefix(media["schema"].(domain.Row)["$ref"].(string), "#/components/schemas/")
		validator := dramaProductionValidator(t, schemas, media["schema"].(domain.Row))
		for _, field := range schemas[refName].(domain.Row)["required"].([]string) {
			t.Run(path+"/"+field, func(t *testing.T) {
				value := dramaProductionJSON(t, media["example"]).(map[string]any)
				value[field] = nil
				if validator.Validate(value) == nil {
					t.Fatal("required semantic value accepted null", field)
				}
			})
		}
	}
	prepare := paths["/runtime/drama-agents/v1/plans/prepare"].(domain.Row)["post"].(domain.Row)["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	validator := dramaProductionValidator(t, schemas, prepare["schema"].(domain.Row))
	for _, test := range []struct {
		object string
		fields []string
	}{
		{"budget", []string{"maxSteps", "maxOutputTokens", "maxDurationSeconds"}},
		{"limits", []string{"inputTokenLimit", "outputTokenLimit", "maxModelSteps", "maxToolCalls", "maxContextBytes", "maxContextItems", "deadlineMs"}},
	} {
		for _, field := range test.fields {
			t.Run(test.object+"/"+field, func(t *testing.T) {
				value := dramaProductionJSON(t, prepare["example"]).(map[string]any)
				value[test.object].(map[string]any)[field] = nil
				if validator.Validate(value) == nil {
					t.Fatal("positive semantic limit accepted null", field)
				}
			})
		}
	}
}

func TestDramaProductionOpenAPIHandoffRequiresOriginalOffer(t *testing.T) {
	paths, schemas := dramaProductionOpenAPIFixture()
	media := paths["/runtime/drama-agents/v1/plans/{planID}/handoffs"].(domain.Row)["post"].(domain.Row)["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
	validator := dramaProductionValidator(t, schemas, media["schema"].(domain.Row))
	const original = "11111111-1111-4111-8111-111111111111"
	for _, action := range []string{"offer", "validate", "accept_for_context", "reject"} {
		for _, state := range []string{"missing", "empty", "null", "uuid"} {
			t.Run(action+"/"+state, func(t *testing.T) {
				value := dramaProductionJSON(t, media["example"]).(map[string]any)
				value["action"] = action
				switch state {
				case "missing":
					delete(value, "offerId")
				case "empty":
					value["offerId"] = ""
				case "null":
					value["offerId"] = nil
				case "uuid":
					value["offerId"] = original
				}
				err := validator.Validate(value)
				valid := action == "offer" || state == "uuid"
				if (err == nil) != valid {
					t.Fatalf("handoff original identity boundary drift: valid=%t error=%v", valid, err)
				}
				if valid {
					var request harness.DramaHandoffCommand
					raw, _ := json.Marshal(value)
					if err := drama.StrictDecode(raw, &request); err != nil {
						t.Fatal("valid original offer DTO rejected", err)
					}
					if state == "uuid" && request.OfferID != original || state != "uuid" && request.OfferID != "" {
						t.Fatal("null/empty offer defaults differ from decoder", request)
					}
				}
			})
		}
	}
}


func TestDramaSpecialtySourcesOpenAPIRequiresPlatformAuth(t *testing.T) {
	paths, _ := dramaProductionOpenAPIFixture()
	item, ok := paths["/runtime/drama-agents/v1/specialty-sources"].(domain.Row)
	if !ok {
		t.Fatal("specialty-sources missing from OpenAPI")
	}
	op := item["get"].(domain.Row)
	security, ok := op["security"].([]domain.Row)
	if !ok || len(security) != 2 {
		t.Fatalf("specialty-sources GET must declare sessionCookie+bearerAuth, got %#v", op["security"])
	}
}
