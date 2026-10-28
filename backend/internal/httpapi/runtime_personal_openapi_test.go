package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"testing"
)

func TestRuntimePersonalOpenAPIWireTypesAndScope(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimePersonalOpenAPI(paths, schemas)
	for name, value := range map[string]any{
		"RuntimePersonalConversation": harness.PersonalConversation{}, "RuntimePersonalMessageRequest": harness.PersonalMessageRequest{},
		"RuntimePersonalTurn": harness.PersonalTurn{}, "RuntimePersonalProposal": harness.PersonalProposal{},
		"RuntimePersonalConversationList": harness.PersonalConversationPage{}, "RuntimePersonalConversationDetail": harness.PersonalTurnPage{},
	} {
		assertSupplementalJSONFields(t, name, schemas[name].(domain.Row), reflect.TypeOf(value))
	}
	message := schemas["RuntimePersonalMessageRequest"].(domain.Row)
	if !reflect.DeepEqual(message["required"], []string{"id", "runId", "text"}) {
		t.Fatal("project-free personal discussion must remain admitted without an invented project requirement")
	}
	checks := message["allOf"].([]domain.Row)
	if len(checks) != 2 {
		t.Fatal("nonempty branch/target scope must require an explicit project")
	}
	for _, check := range checks {
		if !reflect.DeepEqual(check["then"].(domain.Row)["required"], []string{"projectId"}) {
			t.Fatal("scope check must preserve a real project requirement")
		}
	}
	props := message["properties"].(domain.Row)
	if props["workspaceId"] != nil || props["actorId"] != nil || props["state"] != nil {
		t.Fatal("clients cannot supply identity or execution facts")
	}
	if !reflect.DeepEqual(props["useMemories"].(domain.Row)["default"], true) {
		t.Fatal("omitted useMemories must match repository default")
	}
	if !reflect.DeepEqual(schemas["RuntimePersonalTurn"].(domain.Row)["properties"].(domain.Row)["run"], ref("RuntimeRunRead")) {
		t.Fatal("personal turns must use the shared public Run projection")
	}
	order := schemas["RuntimePersonalTurn"].(domain.Row)["properties"].(domain.Row)["historyOrder"].(domain.Row)
	if order["type"] != "string" || order["pattern"] != "^[1-9][0-9]*$" || order["readOnly"] != true || props["historyOrder"] != nil {
		t.Fatal("history order must be an immutable server-only decimal string, never message input")
	}
	for path, defaultLimit := range map[string]int{"/runtime/personal/conversations": 30, "/runtime/personal/conversations/{conversationID}": 50} {
		op := paths[path].(domain.Row)["get"].(domain.Row)
		query := map[string]domain.Row{}
		for _, parameter := range op["parameters"].([]domain.Row) {
			if parameter["in"] == "query" {
				query[parameter["name"].(string)] = parameter["schema"].(domain.Row)
			}
		}
		expectedQueries := 2
		if path == "/runtime/personal/conversations" {
			expectedQueries = 4
			if query["personaId"]["type"] != "string" || len(query["personaId"]["enum"].([]string)) != 36 {
				t.Fatal("member list must restrict exact registered persona identity", query)
			}
			if query["q"]["type"] != "string" || query["q"]["maxLength"] != 200 {
				t.Fatal("search query is not bounded", query)
			}
		}
		if len(query) != expectedQueries || query["limit"]["minimum"] != 1 || query["limit"]["maximum"] != 100 || query["limit"]["default"] != defaultLimit || query["cursor"]["format"] != "uuid" {
			t.Fatal("history query parameters must match private bounded server-bookmark pagination", path, query)
		}
	}
}

func TestRuntimePersonalOpenAPIReplayStatusExamplesAndCompletePathParameters(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimePersonalOpenAPI(paths, schemas)
	operations := 0
	for path, raw := range paths {
		for method, rawOperation := range raw.(domain.Row) {
			operations++
			op := rawOperation.(domain.Row)
			declared := map[string]bool{}
			if params, ok := op["parameters"].([]domain.Row); ok {
				for _, p := range params {
					declared[p["name"].(string)] = p["required"] == true && p["in"] == "path"
				}
			}
			for _, name := range []string{"conversationID", "proposalID", "turnID", "runID"} {
				if strings.Contains(path, "{"+name+"}") && !declared[name] {
					t.Fatal("path identity missing at operation level", method, path, name)
				}
			}
			if method == "post" {
				body := op["requestBody"].(domain.Row)["content"].(domain.Row)["application/json"].(domain.Row)
				if body["example"] == nil {
					t.Fatal("request has no concrete JSON example", path)
				}
				if _, err := json.Marshal(body["example"]); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if operations != 8 {
		t.Fatal("personal router operation count drift", operations)
	}
	create := paths["/runtime/personal/conversations"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)
	if create["200"] == nil || create["201"] == nil {
		t.Fatal("conversation idempotent replay is 200, first creation is 201")
	}
	message := paths["/runtime/personal/conversations/{conversationID}/messages"].(domain.Row)["post"].(domain.Row)["responses"].(domain.Row)
	if message["202"] == nil || message["201"] != nil {
		t.Fatal("message admits an asynchronous Run, not a completed result")
	}
	if schemas["PersonalProfile"] != nil || schemas["PersonalMemory"] != nil || paths["/personal-agent"] != nil {
		t.Fatal("personal runtime registration must not overwrite semantic profile/memory contracts")
	}
}
