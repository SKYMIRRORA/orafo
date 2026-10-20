package httpapi

import (
	"encoding/json"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// New routers must publish their contract before an API/CLI release. A catalog
// fallback is no longer sufficient proof that an operation is callable safely.
func TestCompleteOpenAPIRegisteredRouteParity(t *testing.T) {
	spec := OpenAPI()
	paths := spec["paths"].(domain.Row)
	variable := regexp.MustCompile(`\{[^}]+\}`)
	key := func(method, path string) string { return method + " " + variable.ReplaceAllString(path, "{}") }
	documented := map[string]bool{}
	for path, value := range paths {
		if !strings.HasPrefix(path, "/api/v1/") {
			path = "/api/v1" + path
		}
		item := domain.DecodeRow(value)
		for method, value := range item {
			if method == "parameters" {
				continue
			}
			op := domain.DecodeRow(value)
			responses := domain.DecodeRow(op["responses"])
			if len(responses) == 0 {
				t.Fatalf("Missing responses for %s %s", method, path)
			}
			declared := map[string]bool{}
			for _, source := range []domain.Row{item, op} {
				parameters, _ := source["parameters"].([]any)
				for _, value := range parameters {
					p := domain.DecodeRow(value)
					if p["in"] == "path" && p["required"] == true && p["schema"] != nil {
						declared[p["name"].(string)] = true
					}
				}
			}
			for _, match := range regexp.MustCompile(`\{([^}]+)\}`).FindAllStringSubmatch(path, -1) {
				if !declared[match[1]] {
					t.Fatalf("Undeclared typed path parameter %s %s: %s", method, path, match[1])
				}
			}
			documented[key(strings.ToUpper(method), path)] = true
		}
	}
	registered := map[string]bool{}
	walk := func(prefix string) chi.WalkFunc {
		return func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			if prefix == "" && (!strings.HasPrefix(path, "/api/v1/") || path == "/api/v1/runtime/*") {
				return nil
			}
			registered[key(method, prefix+path)] = true
			return nil
		}
	}
	if err := chi.Walk(New(nil, nil).Router, walk("")); err != nil {
		t.Fatal(err)
	}
	if err := chi.Walk((&harness.Service{}).Handler().(chi.Routes), walk("/api/v1/runtime")); err != nil {
		t.Fatal(err)
	}
	for route := range registered {
		if !documented[route] {
			t.Error("Registered route lacks an OpenAPI contract:", route)
		}
	}
	for route := range documented {
		if !registered[route] {
			t.Error("OpenAPI advertises an unregistered route:", route)
		}
	}
	t.Logf("%d registered operations and %d documented operations", len(registered), len(documented))
}

func TestRuntimeRequestDefaultsArePublishedWithoutWeakeningProtectedAdmission(t *testing.T) {
	schemas := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	ordinary := schemas["RuntimeCreateRun"].(domain.Row)
	if got, _ := json.Marshal(ordinary["required"]); string(got) != `["projectId","goal"]` {
		t.Fatal("Ordinary run defaults must be in the backend contract", string(got))
	}
	var request harness.CreateRunRequest
	if err := json.Unmarshal([]byte(`{"projectId":"11111111-1111-4111-8111-111111111111","goal":"A small draft"}`), &request); err != nil {
		t.Fatal("Published minimal ordinary input no longer decodes", err)
	}
	request.Budget.Defaults()
	if err := request.Budget.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"projectId":"11111111-1111-4111-8111-111111111111","goal":"A small draft","contextPolicy":{"schemaVersion":1,"algorithm":"context-extractive-v1"}}`), &request); err == nil {
		t.Fatal("contextPolicy must retain its complete strict decoder")
	}
	protected := schemas["ProtectedImageRunRequest"].(domain.Row)
	budget := protected["properties"].(domain.Row)["budget"].(domain.Row)
	if len(budget["required"].([]string)) != 6 || budget["additionalProperties"] != false {
		t.Fatal("Protected image budget must remain complete and closed")
	}
}

func TestCompletePathParametersPreservesExplicitWireTypesAndAvoidsDuplicates(t *testing.T) {
	name := domain.Row{"name": "memoryID", "in": "path", "required": true, "schema": StringSchema()}
	paths := domain.Row{
		"/memories/{memoryID}": domain.Row{
			"get":  domain.Row{"parameters": []domain.Row{name}},
			"post": domain.Row{},
		},
		"/projects/{projectID}/items/{itemID}": domain.Row{"get": domain.Row{}},
	}
	completeOpenAPIPathParameters(paths)
	item := paths["/memories/{memoryID}"].(domain.Row)
	if len(item["parameters"].([]domain.Row)) != 0 {
		t.Fatal("Operation path parameters must not be duplicated at path level")
	}
	get := item["get"].(domain.Row)["parameters"].([]domain.Row)
	if len(get) != 1 || get[0]["schema"].(domain.Row)["format"] != nil {
		t.Fatal("Legacy named memory ID must remain text")
	}
	post := item["post"].(domain.Row)["parameters"].([]domain.Row)
	if len(post) != 1 || post[0]["schema"].(domain.Row)["format"] != "uuid" {
		t.Fatal("A missing independent operation declaration must be filled")
	}
	project := paths["/projects/{projectID}/items/{itemID}"].(domain.Row)["parameters"].([]domain.Row)
	if len(project) != 2 || project[0]["name"] != "projectID" || project[1]["name"] != "itemID" {
		t.Fatal("All remaining path variables require deterministic declaration")
	}
	before, _ := json.Marshal(paths)
	completeOpenAPIPathParameters(paths)
	after, _ := json.Marshal(paths)
	if string(before) != string(after) {
		t.Fatal("Repeated completion duplicated parameters")
	}
}
