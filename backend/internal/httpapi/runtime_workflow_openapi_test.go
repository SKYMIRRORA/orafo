package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func rwfFixture() (domain.Row, domain.Row) {
	paths, schemas := domain.Row{}, domain.Row{"RuntimeRun": obj(domain.Row{}), "Error": obj(domain.Row{"code": StringSchema(), "message": StringSchema(), "retryable": boolSchema(), "requestId": StringSchema(), "details": domain.Row{}, "currentRevision": intSchema()}, "code", "message", "retryable", "requestId")}
	registerRuntimeWorkflowOpenAPI(paths, schemas)
	return paths, schemas
}

func TestRuntimeWorkflowOpenAPIRoutesAreActualRegisteredOperations(t *testing.T) {
	paths, _ := rwfFixture()
	router := harness.NewService(nil, nil, nil).Handler().(chi.Routes)
	actual := map[string]bool{}
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		actual[method+" /runtime"+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	count := 0
	placeholder := regexp.MustCompile(`\{([^}]+)\}`)
	for path, value := range paths {
		for method, raw := range value.(domain.Row) {
			count++
			if !actual[strings.ToUpper(method)+" "+path] {
				t.Fatalf("phantom operation %s %s", method, path)
			}
			op := raw.(domain.Row)
			params := op["parameters"].([]domain.Row)
			for _, match := range placeholder.FindAllStringSubmatch(path, -1) {
				found := 0
				for _, p := range params {
					if p["name"] == match[1] && p["in"] == "path" && p["required"] == true {
						found++
					}
				}
				if found != 1 {
					t.Fatalf("path parameter %s declared %d times on %s", match[1], found, path)
				}
			}
			if len(op["security"].([]domain.Row)) != 2 {
				t.Fatalf("authentication missing: %s", path)
			}
			responses := op["responses"].(domain.Row)
			for _, status := range []string{"400", "401", "403", "404", "409"} {
				if responses[status] == nil {
					t.Fatalf("missing %s on %s", status, path)
				}
			}
		}
	}
	if count != 22 {
		t.Fatalf("expected 22 source-verified operations, got %d", count)
	}
	// These source files are the complete delegated families, not a selected list.
	for operation := range actual {
		parts := strings.SplitN(operation, " ", 2)
		path := parts[1]
		if !strings.HasPrefix(path, "/runtime/experiments") && !strings.HasPrefix(path, "/runtime/prompt-authoring") && !strings.HasPrefix(path, "/runtime/plans") && path != "/runtime/production/roles" {
			continue
		}
		if paths[path] == nil || paths[path].(domain.Row)[strings.ToLower(parts[0])] == nil {
			t.Fatalf("undocumented registered operation: %s", operation)
		}
	}
}

func TestRuntimeWorkflowOpenAPIExamplesStrictlyDecodeAndPreserveDefaults(t *testing.T) {
	paths, _ := rwfFixture()
	requests := 0
	for path, value := range paths {
		raw := value.(domain.Row)["post"]
		if raw == nil {
			continue
		}
		requests++
		op := raw.(domain.Row)
		media := op["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
		data, err := json.Marshal(media["example"])
		if err != nil {
			t.Fatal(err)
		}
		if media["example"] == nil {
			t.Fatalf("missing validated fixture on %s", path)
		}
		var dest any
		switch path {
		case "/runtime/experiments/plans":
			dest = &harness.ExperimentPrepare{}
		case "/runtime/experiments/accept":
			dest = &harness.ExperimentAccept{}
		case "/runtime/experiments/stop":
			dest = &harness.ExperimentStop{}
		case "/runtime/experiments/reviews/commands":
			dest = &harness.ExperimentReviewCommand{}
		case "/runtime/experiments/transfers":
			dest = &harness.ExperimentTransfer{}
		case "/runtime/prompt-authoring/commands":
			dest = &harness.PromptCommand{}
		case "/runtime/prompt-authoring/previews":
			dest = &harness.PromptCompileRequest{}
		case "/runtime/plans":
			dest = &struct {
				RequestID string                 `json:"requestId"`
				ProjectID string                 `json:"projectId"`
				BranchID  string                 `json:"branchId"`
				ObjectIDs []string               `json:"objectIds"`
				Spec      harness.ProductionSpec `json:"spec"`
			}{}
		case "/runtime/plans/{planID}/inputs":
			dest = &harness.ProductionInput{}
		default:
			t.Fatalf("new request %s requires a real Go decode fixture", path)
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(dest); err != nil {
			t.Fatalf("%s example does not match actual handler input: %v", path, err)
		}
		if path == "/runtime/plans" {
			var in struct {
				Spec harness.ProductionSpec `json:"spec"`
			}
			if err := json.Unmarshal(data, &in); err != nil {
				t.Fatal(err)
			}
			if err := in.Spec.Validate(); err != nil {
				t.Fatalf("production example violates actual semantic validation: %v", err)
			}
		}
		if in, ok := dest.(*harness.PromptCompileRequest); ok {
			if in.UseMemories || in.BranchID != "" {
				t.Fatal("preview fixture lost actual optional defaults")
			}
			_, diagnostics := harness.CompilePromptAuthor(in.Prompt, in.Goal, map[string]harness.Binding{}, nil)
			if len(diagnostics) != 0 {
				t.Fatalf("preview fixture has compiler diagnostics: %+v", diagnostics)
			}
		}
	}
	if requests != 9 {
		t.Fatalf("expected nine typed JSON request bodies, got %d", requests)
	}
}

func TestRuntimeWorkflowOpenAPIRefClosureAndNoRecursivePlaceholder(t *testing.T) {
	paths, schemas := rwfFixture()
	var inspect func(any)
	inspect = func(value any) {
		switch v := value.(type) {
		case domain.Row:
			if name, ok := v["$ref"].(string); ok {
				if !strings.HasPrefix(name, "#/components/schemas/") || schemas[strings.TrimPrefix(name, "#/components/schemas/")] == nil {
					t.Fatalf("unclosed schema ref %s", name)
				}
			}
			if description, ok := v["description"].(string); ok && strings.Contains(description, "Recursive source structure") {
				t.Fatal("recursive source replaced with untyped object")
			}
			for _, field := range v {
				inspect(field)
			}
		case []domain.Row:
			for _, field := range v {
				inspect(field)
			}
		case []any:
			for _, field := range v {
				inspect(field)
			}
		}
	}
	inspect(paths)
	inspect(schemas)
	// The source reflection must retain recursive prompt value schemas and the
	// actual JSON encodings rather than expanding to an unbounded empty object.
	if schemas["RuntimeWorkflowSource_orafo_internal_harness_PromptValueSchema"] == nil {
		t.Fatal("recursive schema source missing")
	}
	segment := schemas["RuntimeWorkflowSource_orafo_internal_harness_FrozenSpeechSegment"].(domain.Row)
	for _, field := range []string{"documentId", "segmentId", "voiceVersionId", "expectedContentRevision"} {
		if rwfProps(segment)[field] == nil {
			t.Fatalf("embedded JSON field %s lost", field)
		}
	}
	for _, item := range []struct{ schema, field string }{{"RuntimeWorkflowSource_orafo_internal_gateway_ProviderJob", "configurationId"}, {"RuntimeWorkflowSource_orafo_internal_gateway_ProviderJob", "downloadUrl"}, {"RuntimeWorkflowSource_orafo_internal_harness_FilmSelectionV1", "configurationId"}, {"RuntimeWorkflowSource_orafo_internal_harness_FrozenSpeechSegment", "configurationId"}, {"RuntimeWorkflowSource_orafo_internal_harness_Run", "referenceConfigurationId"}} {
		if rwfProps(schemas[item.schema].(domain.Row))[item.field] != nil {
			t.Fatalf("private HTTP projection field %s.%s advertised", item.schema, item.field)
		}
	}
}

func TestRuntimeWorkflowOpenAPINoClientRequiredServerFields(t *testing.T) {
	_, schemas := rwfFixture()
	input := schemas["RuntimeWorkflowProductionInput"].(domain.Row)
	required := strings.Join(input["required"].([]string), ",")
	for _, field := range []string{"planId", "actorId", "receipt", "result", "receivedAt", "appliedAt"} {
		if strings.Contains(","+required+",", ","+field+",") {
			t.Fatalf("server-owned %s incorrectly required", field)
		}
		if rwfProps(input)[field].(domain.Row)["readOnly"] != true {
			t.Fatalf("server-owned %s missing readOnly", field)
		}
	}
	compile := schemas["RuntimeWorkflowPromptCompileRequest"].(domain.Row)
	if strings.Join(compile["required"].([]string), ",") != "id,projectId" {
		t.Fatal("compiler defaults have become required client fields")
	}
	task := schemas["RuntimeWorkflowProductionTaskSpec"].(domain.Row)
	if len(task["allOf"].([]domain.Row)) < 4 {
		t.Fatal("role/recipe and per-task budget contracts lost")
	}
	for _, name := range []string{"RuntimeWorkflowPromptCommand", "RuntimeWorkflowExperimentReviewCommand"} {
		if len(schemas[name].(domain.Row)["oneOf"].([]domain.Row)) != 3 {
			t.Fatalf("%s kind discriminator not precise", name)
		}
	}
}

func TestRuntimeWorkflowHandlerMalformedJSONAndIdentityStaySeparated(t *testing.T) {
	handler := harness.NewService(nil, nil, nil).Handler()
	for _, path := range []string{"/experiments/plans", "/experiments/accept", "/experiments/stop", "/experiments/transfers", "/experiments/reviews/commands", "/prompt-authoring/commands", "/prompt-authoring/previews", "/plans"} {
		for _, tc := range []struct {
			body   string
			status int
			code   string
		}{{`{"unknown":true}`, 400, "INVALID_JSON"}, {`{}`, 401, "UNAUTHORIZED"}} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.code) {
				t.Fatalf("%s expected %d/%s, got %d: %s", path, tc.status, tc.code, res.Code, res.Body.String())
			}
		}
	}
}

func TestRuntimeWorkflowOpenAPIIncludesOuterAuthenticationAndCSRFErrors(t *testing.T) {
	paths, schemas := rwfFixture()
	union := schemas["RuntimeWorkflowError"].(domain.Row)["oneOf"].([]domain.Row)
	if len(union) != 2 || union[1]["$ref"] != "#/components/schemas/Error" {
		t.Fatal("outer platform Error missing from runtime error union")
	}
	// Exercise the actual outer authenticate middleware with an empty token. It
	// returns before touching PostgreSQL, so this runs without a fixture database.
	api := New(&data.Store{}, nil)
	api.Runtime = harness.NewService(nil, nil, nil).Handler()
	for path, methods := range paths {
		for method, raw := range methods.(domain.Row) {
			req := httptest.NewRequest(strings.ToUpper(method), "/api/v1"+path, nil)
			res := httptest.NewRecorder()
			api.ServeHTTP(res, req)
			if res.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s bypassed outer identity check: %d", method, path, res.Code)
			}
			var body map[string]any
			if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			for _, field := range []string{"code", "message", "retryable", "requestId"} {
				if _, ok := body[field]; !ok {
					t.Fatalf("outer error lost field %s", field)
				}
			}
			if _, nested := body["error"]; nested {
				t.Fatal("outer middleware unexpectedly changed to the harness envelope")
			}
			errorRef := raw.(domain.Row)["responses"].(domain.Row)["401"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
			if errorRef["$ref"] != "#/components/schemas/RuntimeWorkflowError" {
				t.Fatal("operation lost the actual error union")
			}
		}
	}
	// CSRF and revoked/forbidden responses use this same outer fail projection.
	for _, code := range []string{"csrf_failed", "forbidden"} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/runtime/plans", nil)
		res := httptest.NewRecorder()
		fail(res, req, domain.E(code, "fixture rejection"))
		if res.Code != http.StatusForbidden {
			t.Fatalf("%s status differs from documented outer 403", code)
		}
		var body map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["code"] != code || body["retryable"] != false || body["requestId"] == nil || body["error"] != nil {
			t.Fatalf("outer %s is not the direct platform Error", code)
		}
	}
}
