package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func runtimeCoreTestDocument() (domain.Row, domain.Row) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	// Keep the registration independently testable before the central document
	// is wired, and prove that re-registration preserves other path methods.
	registerRuntimeCoreOpenAPI(paths, schemas)
	return paths, schemas
}

func TestRuntimeCoreOpenAPICompleteRoutesAndClosedReferences(t *testing.T) {
	paths, schemas := runtimeCoreTestDocument()
	routes := map[string][]string{
		"/runtime/tools": {"get"}, "/runtime/skills": {"get", "post"},
		"/runtime/skills/validate": {"post"}, "/runtime/skills/{skillID}/status": {"post"},
		"/runtime/memories": {"get", "post"}, "/runtime/memories/{memoryID}": {"patch"},
		"/runtime/memories/{memoryID}/usage": {"get"}, "/runtime/prompts": {"get", "post"},
		"/runtime/prompts/preview": {"post"}, "/runtime/runs/{runID}/attempts": {"get"},
		"/runtime/runs/{runID}/inputs": {"get", "post"}, "/runtime/reference-inputs": {"get"},
		"/runtime/pronunciation": {"get"}, "/runtime/pronunciation/commands/{commandID}": {"get"},
		"/runtime/speech-documents": {"get"}, "/runtime/speech-documents/commands/{commandID}": {"get"},
		"/runtime/speech-documents/assemble": {"post"},
	}
	for path, methods := range routes {
		for _, method := range methods {
			op, ok := paths[path].(domain.Row)[method].(domain.Row)
			if !ok || op["summary"] == "" {
				t.Fatalf("undocumented %s %s", method, path)
			}
			if path == "/runtime/runs/{runID}/inputs" && method == "get" {
				continue // Existing read registration must survive adding POST.
			}
			for _, code := range []string{"400", "401", "403", "404", "409"} {
				if op["responses"].(domain.Row)[code] == nil {
					t.Fatalf("missing typed error %s for %s %s", code, method, path)
				}
			}
		}
	}
	encoded, err := json.Marshal(schemas)
	if err != nil {
		t.Fatal(err)
	}
	for _, match := range regexp.MustCompile(`"\$ref":"#/components/schemas/([^"/]+)"`).FindAllSubmatch(encoded, -1) {
		if schemas[string(match[1])] == nil {
			t.Fatalf("unresolved schema %s", match[1])
		}
	}
	for name, value := range schemas {
		if strings.HasPrefix(name, "RuntimeCore") && len(value.(domain.Row)) == 0 {
			t.Fatalf("unreplaced opaque schema %s", name)
		}
	}
}

func TestRuntimeCoreRequestExamplesMatchHandlersAndSchemas(t *testing.T) {
	paths, schemas := runtimeCoreTestDocument()
	cases := []struct {
		path, method string
		destination  func() any
	}{
		{"/runtime/skills/validate", "post", func() any {
			return &struct {
				ProjectID string        `json:"projectId"`
				Skill     harness.Skill `json:"skill"`
			}{}
		}},
		{"/runtime/skills", "post", func() any {
			return &struct {
				ProjectID string        `json:"projectId"`
				Skill     harness.Skill `json:"skill"`
			}{}
		}},
		{"/runtime/skills/{skillID}/status", "post", func() any {
			return &struct {
				ProjectID string `json:"projectId"`
				Version   string `json:"version"`
				Status    string `json:"status"`
			}{}
		}},
		{"/runtime/memories", "post", func() any { return &harness.MemoryEntry{} }},
		{"/runtime/memories/{memoryID}", "patch", func() any {
			return &struct {
				ProjectID        string `json:"projectId"`
				ExpectedRevision int64  `json:"expectedRevision"`
				Status           string `json:"status"`
				Value            string `json:"value"`
			}{}
		}},
		{"/runtime/prompts", "post", func() any {
			return &struct {
				ProjectID string                   `json:"projectId"`
				Prompt    harness.PromptDefinition `json:"prompt"`
			}{}
		}},
		{"/runtime/prompts/preview", "post", func() any {
			return &struct {
				ProjectID      string                      `json:"projectId"`
				BranchID       string                      `json:"branchId,omitempty"`
				TargetObjectID string                      `json:"targetObjectId,omitempty"`
				StoryPoint     *harness.MemoryStoryPointV1 `json:"storyPoint,omitempty"`
				Goal           string                      `json:"goal"`
				Prompt         harness.PromptDefinition    `json:"prompt"`
				UseMemories    bool                        `json:"useMemories"`
			}{}
		}},
		{"/runtime/runs/{runID}/inputs", "post", func() any { return &harness.Input{} }},
		{"/runtime/speech-documents/assemble", "post", func() any {
			return &struct {
				ID               string `json:"id"`
				ProjectID        string `json:"projectId"`
				BranchID         string `json:"branchId"`
				TargetObjectID   string `json:"targetObjectId"`
				DocumentID       string `json:"documentId"`
				ExpectedRevision int64  `json:"expectedRevision"`
			}{}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			media := paths[tc.path].(domain.Row)[tc.method].(domain.Row)["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
			if media["example"] == nil {
				t.Fatal("missing usable request example")
			}
			if err := runtimeCoreCheckSchema(schemas, media["schema"].(domain.Row), media["example"]); err != nil {
				t.Fatal("example violates schema:", err)
			}
			raw, _ := json.Marshal(media["example"])
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(tc.destination()); err != nil {
				t.Fatal("example cannot be decoded by the actual handler input type:", err)
			}
		})
	}
}

func TestRuntimeCoreContractsPreserveDraftsDefaultsAndScope(t *testing.T) {
	paths, schemas := runtimeCoreTestDocument()
	check := func(name string, value any, valid bool) {
		t.Helper()
		err := runtimeCoreCheckSchema(schemas, schemas[name].(domain.Row), value)
		if (err == nil) != valid {
			t.Fatalf("%s valid=%v: %v", name, valid, err)
		}
	}
	id := "11111111-1111-4111-8111-111111111111"
	check("RuntimeCoreSkillValidateRequest", domain.Row{"projectId": id, "skill": domain.Row{}}, true)
	if result := harness.ValidateMethod(harness.Skill{}, nil); result.Valid || result.ProviderCalls != 0 {
		t.Fatal("incomplete validation must be a deterministic valid:false result")
	}
	check("RuntimeCoreSkillSaveRequest", domain.Row{"projectId": id, "skill": domain.Row{"status": "draft"}}, true)
	check("RuntimeCoreSkillSaveRequest", domain.Row{"projectId": id, "skill": domain.Row{"status": "revoked"}}, false)
	check("RuntimeCorePromptSaveRequest", domain.Row{"projectId": id, "prompt": domain.Row{"id": "legacy.named-prompt", "status": "draft", "version": 0}}, true)
	check("RuntimeCoreMemoryCreateRequest", domain.Row{"projectId": id, "id": "legacy-memory", "kind": "lesson", "predicate": "tone", "status": "candidate", "value": "short", "source": "creator"}, true)
	check("RuntimeCoreMemoryCreateRequest", domain.Row{"projectId": id, "kind": "lesson", "predicate": "tone", "status": "candidate"}, false)
	check("RuntimeCoreMemoryCreateRequest", domain.Row{"projectId": id, "kind": "lesson", "predicate": "tone", "status": "candidate", "context": domain.Row{}}, false)
	context := domain.Row{"schemaVersion": 1, "role": "preference", "entityIds": []string{}, "sourcePins": []domain.Row{}, "overrides": []string{}}
	check("RuntimeCoreMemoryCreateRequest", domain.Row{"projectId": id, "kind": "preference", "predicate": "tone", "status": "candidate", "value": "short", "source": "creator", "context": context}, true)
	check("RuntimeCoreMemoryCreateRequest", domain.Row{"projectId": id, "kind": "lesson", "predicate": "tone", "status": "candidate", "value": "short", "source": "creator", "context": context}, false)
	check("RuntimeCorePromptPreviewRequest", domain.Row{"projectId": id, "useMemories": true}, false)
	check("RuntimeCorePromptPreviewRequest", domain.Row{"projectId": id, "useMemories": true, "branchId": id}, true)
	check("RuntimeCoreMemoryPatchRequest", domain.Row{"projectId": id, "expectedRevision": 1, "status": "disabled"}, true)
	check("RuntimeCoreMemoryPatchRequest", domain.Row{"projectId": id, "expectedRevision": 0, "status": "disabled"}, false)
	check("RuntimeCoreRunInputRequest", domain.Row{"messageId": id, "kind": "pause", "expectedPlanRevision": 1}, true)
	check("RuntimeCoreRunInputRequest", domain.Row{"messageId": id, "kind": "steer", "expectedPlanRevision": 1}, false)
	check("RuntimeCoreRunInputRequest", domain.Row{"messageId": id, "kind": "material", "text": "  ", "expectedPlanRevision": 1}, false)
	check("RuntimeCoreRunInputRequest", domain.Row{"messageId": id, "kind": "pause", "expectedPlanRevision": 1, "unexpected": true}, false)
	for _, path := range []string{"/runtime/pronunciation/commands/{commandID}", "/runtime/speech-documents/commands/{commandID}"} {
		found := false
		for _, p := range paths[path].(domain.Row)["get"].(domain.Row)["parameters"].([]domain.Row) {
			if p["name"] == "branchId" {
				found = p["required"] == true
			}
		}
		if !found {
			t.Fatal("receipt handler must not infer a missing original branch", path)
		}
	}
	// The actual recursive type has Items/Properties pointing to itself. It must
	// stay fully typed rather than degrade to an opaque object at recursion.
	variableSchema := bResolveCoreSchema(schemas, runtimeCoreTypes{schemas}.schema(reflect.TypeOf(harness.PromptValueSchema{}), true))
	if variableSchema["properties"].(domain.Row)["items"] == nil || variableSchema["additionalProperties"] != false {
		t.Fatal("recursive prompt schema lost its typed boundary")
	}
}

func TestRuntimeCoreReadSchemasMatchActualJSONAndProjection(t *testing.T) {
	_, schemas := runtimeCoreTestDocument()
	b := runtimeCoreTypes{schemas}
	for _, value := range []any{harness.MemoryEntry{}, harness.PromptDefinition{}, harness.Skill{}, harness.Input{}, harness.Attempt{}} {
		schema := b.schema(reflect.TypeOf(value), false)
		raw, _ := json.Marshal(value)
		var wire any
		_ = json.Unmarshal(raw, &wire)
		if err := runtimeCoreCheckSchema(schemas, schema, wire); err != nil {
			t.Fatalf("nil collections or omitted server values are misdescribed for %T: %v", value, err)
		}
	}
	job := schemas["RuntimeCoreReadGatewayProviderJob"].(domain.Row)["properties"].(domain.Row)
	if job["configurationId"] != nil || job["downloadUrl"] != nil {
		t.Fatal("public attempt schema exposed removed private provider fields")
	}
}

func TestRuntimeCoreErrorContractMatchesOuterAuthenticationAndCSRF(t *testing.T) {
	paths, schemas := runtimeCoreTestDocument()
	union := schemas["RuntimeCoreError"].(domain.Row)["oneOf"].([]domain.Row)
	if len(union) != 2 || union[0]["$ref"] != "#/components/schemas/RuntimeCoreHarnessError" || union[1]["$ref"] != "#/components/schemas/Error" {
		t.Fatal("mounted runtime must describe both actual error writers")
	}
	api := New(&data.Store{}, nil)
	api.Runtime = harness.NewService(nil, nil, nil).Handler()
	for _, path := range []string{"/runtime/tools", "/runtime/memories", "/runtime/prompts/preview", "/runtime/runs/11111111-1111-4111-8111-111111111111/inputs", "/runtime/speech-documents/assemble"} {
		method := http.MethodGet
		if strings.HasSuffix(path, "/preview") || strings.HasSuffix(path, "/inputs") || strings.HasSuffix(path, "/assemble") {
			method = http.MethodPost
		}
		res := httptest.NewRecorder()
		api.ServeHTTP(res, httptest.NewRequest(method, "/api/v1"+path, nil))
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s %s: got %d", method, path, res.Code)
		}
		var body any
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if err := runtimeCoreCheckSchema(schemas, ref("RuntimeCoreError"), body); err != nil {
			t.Fatalf("actual outer 401 violates published runtime error union: %v", err)
		}
		if object := body.(map[string]any); object["error"] != nil || object["requestId"] == "" || object["retryable"] != false {
			t.Fatalf("unexpected outer error shape: %#v", object)
		}
	}
	// This is the same real fail serializer used by authenticate's CSRF branch
	// and by forbidden project/token checks. Exercise its actual 403 projection
	// without creating a session or depending on PostgreSQL.
	for _, code := range []string{"csrf_failed", "forbidden"} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/runtime/memories", nil)
		res := httptest.NewRecorder()
		fail(res, r, domain.E(code, "fixture rejection"))
		if res.Code != http.StatusForbidden {
			t.Fatalf("%s returned %d", code, res.Code)
		}
		var body any
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if err := runtimeCoreCheckSchema(schemas, ref("RuntimeCoreError"), body); err != nil {
			t.Fatalf("actual outer %s 403 violates error union: %v", code, err)
		}
	}
	// The inner writer remains a supported, distinct shape; neither branch may
	// accept an incomplete invented envelope.
	for _, value := range []domain.Row{{"error": domain.Row{"code": "UNAUTHORIZED", "message": "verified session required"}}, {"error": domain.Row{"code": "AUTH_REVOKED", "message": "authority revoked"}}} {
		if err := runtimeCoreCheckSchema(schemas, ref("RuntimeCoreError"), value); err != nil {
			t.Fatal("inner runtime envelope no longer matches", err)
		}
	}
	if err := runtimeCoreCheckSchema(schemas, ref("RuntimeCoreError"), domain.Row{"code": "invented", "message": "missing platform fields"}); err == nil {
		t.Fatal("flat incomplete pseudo-error must not match either real writer")
	}
	for _, path := range []string{"/runtime/tools", "/runtime/memories", "/runtime/prompts/preview", "/runtime/runs/{runID}/inputs", "/runtime/speech-documents/assemble"} {
		for method, raw := range paths[path].(domain.Row) {
			if method != "get" && method != "post" && method != "patch" {
				continue
			}
			op := raw.(domain.Row)
			if path == "/runtime/runs/{runID}/inputs" && method == "get" {
				continue
			}
			for _, status := range []string{"401", "403"} {
				schema := op["responses"].(domain.Row)[status].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)["schema"].(domain.Row)
				if schema["$ref"] != "#/components/schemas/RuntimeCoreError" {
					t.Fatalf("%s %s %s lost error union", method, path, status)
				}
			}
		}
	}
}

func bResolveCoreSchema(schemas domain.Row, schema domain.Row) domain.Row {
	if path, ok := schema["$ref"].(string); ok {
		return schemas[strings.TrimPrefix(path, "#/components/schemas/")].(domain.Row)
	}
	return schema
}

// This structural oracle checks examples and JSON encoding compatibility.
// The CLI's Ajv sweep separately compiles the complete JSON Schema document.
func runtimeCoreCheckSchema(schemas domain.Row, schema domain.Row, input any) error {
	raw, _ := json.Marshal(input)
	var value any
	_ = json.Unmarshal(raw, &value)
	var check func(domain.Row, any) error
	check = func(s domain.Row, v any) error {
		if _, ok := s["$ref"]; ok {
			return check(bResolveCoreSchema(schemas, s), v)
		}
		for _, keyword := range []string{"anyOf", "oneOf", "allOf"} {
			if variants, ok := s[keyword].([]domain.Row); ok {
				count := 0
				for _, item := range variants {
					if check(item, v) == nil {
						count++
					}
				}
				if keyword == "anyOf" && count == 0 || keyword == "oneOf" && count != 1 || keyword == "allOf" && count != len(variants) {
					return fmt.Errorf("%s failed", keyword)
				}
			}
		}
		if condition, ok := s["if"].(domain.Row); ok {
			branch := "else"
			if check(condition, v) == nil {
				branch = "then"
			}
			if selected, ok := s[branch].(domain.Row); ok {
				if err := check(selected, v); err != nil {
					return err
				}
			}
		}
		if constant, ok := s["const"]; ok {
			c, _ := json.Marshal(constant)
			x, _ := json.Marshal(v)
			if !bytes.Equal(c, x) {
				return fmt.Errorf("const mismatch")
			}
		}
		if choices, ok := s["enum"].([]string); ok {
			found := false
			for _, choice := range choices {
				found = found || v == choice
			}
			if !found {
				return fmt.Errorf("enum mismatch")
			}
		}
		switch s["type"] {
		case "null":
			if v != nil {
				return fmt.Errorf("expected null")
			}
		case "string":
			x, ok := v.(string)
			if !ok {
				return fmt.Errorf("expected string, got %T", v)
			}
			if pattern, ok := s["pattern"].(string); ok && !regexp.MustCompile(pattern).MatchString(x) {
				return fmt.Errorf("pattern mismatch")
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("expected boolean")
			}
		case "integer", "number":
			x, ok := v.(float64)
			if !ok {
				return fmt.Errorf("expected number")
			}
			if minimum, ok := s["minimum"].(int); ok && x < float64(minimum) {
				return fmt.Errorf("below minimum")
			}
		case "array":
			x, ok := v.([]any)
			if !ok {
				return fmt.Errorf("expected array")
			}
			for _, item := range x {
				if err := check(s["items"].(domain.Row), item); err != nil {
					return err
				}
			}
		case "object":
			if _, ok := v.(map[string]any); !ok {
				return fmt.Errorf("expected object")
			}
		}
		if x, ok := v.(map[string]any); ok {
			properties, _ := s["properties"].(domain.Row)
			if required, ok := s["required"].([]string); ok {
				for _, name := range required {
					if _, exists := x[name]; !exists {
						return fmt.Errorf("missing %s", name)
					}
				}
			}
			for name, item := range x {
				if property, ok := properties[name].(domain.Row); ok {
					if err := check(property, item); err != nil {
						return fmt.Errorf("%s: %w", name, err)
					}
				} else if s["additionalProperties"] == false {
					return fmt.Errorf("unknown property %s", name)
				} else if additional, ok := s["additionalProperties"].(domain.Row); ok {
					if err := check(additional, item); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	return check(schema, value)
}
