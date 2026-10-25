package httpapi

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestRuntimeDependencyOpenAPIAllRuntimeOperations(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	list := paths["/runtime/runs"].(domain.Row)["get"].(domain.Row)
	if list["responses"].(domain.Row)["503"] == nil {
		t.Fatal("GET /runtime/runs omits dependency uncertainty and has no 503 contract")
	}
	var names []string
	for path := range paths {
		if strings.HasPrefix(path, "/runtime/") {
			names = append(names, path)
		}
	}
	sort.Strings(names)
	count := 0
	for _, path := range names {
		item := openAPIMap(paths[path])
		for _, method := range []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"} {
			op := openAPIMap(item[method])
			if op == nil {
				continue
			}
			count++
			response := openAPIMap(openAPIMap(op["responses"])["503"])
			if response == nil {
				t.Errorf("%s %s omits 503", method, path)
				continue
			}
			description, _ := response["description"].(string)
			for _, required := range []string{"RUNTIME_UNAVAILABLE", "original operation", "not establish", "not automatically"} {
				if !strings.Contains(description, required) {
					t.Errorf("%s %s 503 omits %q", method, path, required)
				}
			}
			content := openAPIMap(response["content"])
			schema := openAPIMap(openAPIMap(content["application/json"])["schema"])
			if schema == nil {
				t.Errorf("%s %s omits the structured 503 body", method, path)
				continue
			}
			body := domain.Row{"error": domain.Row{"code": "RUNTIME_UNAVAILABLE", "message": "Original operation result has not been verified; preserve the original ID."}}
			if err := runtimeCoreCheckSchema(schemas, schema, body); err != nil {
				t.Errorf("%s %s rejects the common dependency envelope: %v", method, path, err)
			}
		}
	}
	if count == 0 {
		t.Fatal("no actual Runtime operations checked")
	}
	t.Logf("%d Runtime operations retain structured dependency uncertainty", count)
}

func runtimeDependencyContractJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestRuntimeDependencyOpenAPIPreservesPublishedResponses(t *testing.T) {
	content := domain.Row{
		"application/json":         domain.Row{"schema": ref("RuntimeSandboxError"), "example": domain.Row{"error": domain.Row{"code": "SANDBOX_UNAVAILABLE", "message": "original module boundary"}}},
		"application/problem+json": domain.Row{"schema": domain.Row{"type": "object"}},
	}
	old503 := domain.Row{"description": "SANDBOX_UNAVAILABLE retains its original module boundary.", "content": content, "headers": domain.Row{"Retry-After": domain.Row{"schema": StringSchema()}}, "x-original": "keep"}
	responses := domain.Row{"503": old503}
	before := map[string]string{}
	for _, code := range []string{"200", "201", "202", "400", "401", "403", "404", "409", "413", "429", "default"} {
		responses[code] = domain.Row{"description": "original " + code, "content": domain.Row{"application/json": domain.Row{"schema": ref("RuntimeCoreError")}}}
		before[code] = runtimeDependencyContractJSON(t, responses[code])
	}
	oldContent := runtimeDependencyContractJSON(t, content)
	oldHeaders := runtimeDependencyContractJSON(t, old503["headers"])
	other503 := domain.Row{"description": "original text error", "content": domain.Row{"text/plain": domain.Row{"schema": StringSchema()}}}
	paths := domain.Row{
		"/runtime/module":       domain.Row{"post": domain.Row{"responses": responses, "security": []domain.Row{{"sessionCookie": []string{}}}}},
		"/projects/module":      domain.Row{"post": domain.Row{"responses": domain.Row{"503": old503}}},
		"/runtime/other-media":  domain.Row{"get": domain.Row{"responses": domain.Row{"503": other503}}},
		"/projects/other-media": domain.Row{"get": domain.Row{"responses": domain.Row{"503": other503}}},
	}
	outsideModule := runtimeDependencyContractJSON(t, paths["/projects/module"])
	outsideMedia := runtimeDependencyContractJSON(t, paths["/projects/other-media"])
	completeRuntimeDependencyErrorResponses(paths)
	if runtimeDependencyContractJSON(t, paths["/projects/module"]) != outsideModule || runtimeDependencyContractJSON(t, paths["/projects/other-media"]) != outsideMedia {
		t.Fatal("shared existing 503 response or media changed outside Runtime")
	}
	got := paths["/runtime/module"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)
	if len(got) != len(responses) {
		t.Fatal("existing statuses changed", got)
	}
	for code, raw := range before {
		if runtimeDependencyContractJSON(t, got[code]) != raw {
			t.Fatal("published response overwritten", code)
		}
	}
	updated := got["503"].(domain.Row)
	if runtimeDependencyContractJSON(t, updated["content"]) != oldContent || runtimeDependencyContractJSON(t, updated["headers"]) != oldHeaders || updated["x-original"] != "keep" {
		t.Fatal("existing 503 schema, media, example, header or extension overwritten", updated)
	}
	description := updated["description"].(string)
	if !strings.HasPrefix(description, "SANDBOX_UNAVAILABLE retains its original module boundary.") || !strings.Contains(description, "RUNTIME_UNAVAILABLE") {
		t.Fatal("module or common uncertainty description lost", description)
	}
	media := paths["/runtime/other-media"].(domain.Row)["get"].(domain.Row)["responses"].(domain.Row)["503"].(domain.Row)["content"].(domain.Row)
	if runtimeDependencyContractJSON(t, media["text/plain"]) != runtimeDependencyContractJSON(t, other503["content"].(domain.Row)["text/plain"]) || media["application/json"] == nil {
		t.Fatal("old media dropped or common structured body missing", media)
	}
	once := runtimeDependencyContractJSON(t, paths)
	completeRuntimeDependencyErrorResponses(paths)
	if runtimeDependencyContractJSON(t, paths) != once {
		t.Fatal("finalizer duplicates uncertainty on repeated composition")
	}
}

func TestRuntimeDependencyOpenAPIFinalizerScopeAndMethods(t *testing.T) {
	for _, method := range []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"} {
		t.Run(method, func(t *testing.T) {
			// Shared builder maps must not let a Runtime annotation mutate a
			// non-Runtime operation or path that reuses the original map.
			shared := domain.Row{method: domain.Row{"responses": domain.Row{"200": domain.Row{"description": "original success"}}}}
			paths := domain.Row{
				"/runtime/future":       shared,
				"/projects/future":      shared,
				"/runtime-other/future": domain.Row{method: domain.Row{"responses": domain.Row{"200": domain.Row{"description": "outside"}}}},
				"/runtime":              domain.Row{method: domain.Row{"responses": domain.Row{"200": domain.Row{"description": "outside exact prefix"}}}},
			}
			metadata := domain.Row{"parameters": []domain.Row{{"name": "projectId", "in": "query"}}, "summary": "path summary", "servers": []domain.Row{{"url": "/api/v1"}}, "x-extension": domain.Row{"responses": domain.Row{"200": domain.Row{}}}}
			for key, value := range metadata {
				shared[key] = value
			}
			outside := map[string]string{}
			for _, path := range []string{"/projects/future", "/runtime-other/future", "/runtime"} {
				outside[path] = runtimeDependencyContractJSON(t, paths[path])
			}
			beforeMetadata := runtimeDependencyContractJSON(t, metadata)
			completeRuntimeDependencyErrorResponses(paths)
			for path, raw := range outside {
				if runtimeDependencyContractJSON(t, paths[path]) != raw {
					t.Errorf("non-Runtime contract changed through shared maps: %s", path)
				}
			}
			item := paths["/runtime/future"].(domain.Row)
			responses := item[method].(domain.Row)["responses"].(domain.Row)
			if len(responses) != 2 || responses["200"] == nil {
				t.Fatal("success status changed", responses)
			}
			response := responses["503"].(domain.Row)
			schema := response["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
			if schema["$ref"] != "#/components/schemas/RuntimeCoreError" {
				t.Fatal("new 503 omits real inner/outer envelopes", schema)
			}
			for key := range metadata {
				metadata[key] = item[key]
			}
			if runtimeDependencyContractJSON(t, metadata) != beforeMetadata {
				t.Fatal("non-operation path metadata changed")
			}
		})
	}
}
