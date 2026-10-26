package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"testing"
)

func TestRuntimeNodeConversationOpenAPIWireAndReadOnlyHistory(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimeNodeConversationOpenAPI(paths, schemas)
	for name, value := range map[string]any{
		"RuntimeNodeConversation":           harness.NodeConversation{},
		"RuntimeNodeConversationTurn":       harness.NodeConversationTurn{},
		"RuntimeNodeConversationNotice":     harness.NodeConversationNotice{},
		"RuntimeNodeConversationLegacy":     harness.NodeConversationLegacy{},
		"RuntimeNodeConversationPage":       harness.NodeConversationPage{},
		"RuntimeNodeConversationDetail":     harness.NodeConversationDetail{},
		"RuntimeNodeConversationCreate":     harness.CreateNodeConversationRequest{},
		"RuntimeNodeConversationImport":     harness.NodeConversationLegacyRequest{},
		"RuntimeNodeConversationSaveNotice": harness.NodeConversationNoticeRequest{},
		"RuntimeNodeConversationSelection":  harness.NodeConversationSelection{},
	} {
		assertSupplementalJSONFields(t, name, schemas[name].(domain.Row), reflect.TypeOf(value))
	}
	for schema, field := range map[string]string{"RuntimeNodeConversation": "headOrder", "RuntimeNodeConversationTurn": "historyOrder"} {
		property := schemas[schema].(domain.Row)["properties"].(domain.Row)[field].(domain.Row)
		if property["type"] != "string" || property["readOnly"] != true || property["pattern"] == nil {
			t.Fatal("history order must stay server-owned and lossless", schema, field)
		}
	}
	for _, name := range []string{"RuntimeNodeConversationCreate", "RuntimeNodeConversationImport", "RuntimeNodeConversationSaveNotice"} {
		fields := schemas[name].(domain.Row)["properties"].(domain.Row)
		for _, forbidden := range []string{"workspaceId", "actorId", "ownerId", "run", "messages", "historyOrder", "sourceAvailable"} {
			if fields[forbidden] != nil {
				t.Fatal("clients must not author private identity, old transcript or execution facts", name, forbidden)
			}
		}
	}
	operations := 0
	for path, raw := range paths {
		for verb, rawOperation := range raw.(domain.Row) {
			operations++
			op := rawOperation.(domain.Row)
			if op["security"] == nil || op["responses"].(domain.Row)["403"] == nil {
				t.Fatal("history must retain current authority gates", path, verb)
			}
			declared := map[string]bool{}
			if params, ok := op["parameters"].([]domain.Row); ok {
				for _, parameter := range params {
					if parameter["in"] == "path" && parameter["required"] == true {
						declared[parameter["name"].(string)] = true
					}
				}
			}
			for _, key := range []string{"threadID", "runID", "turnID"} {
				if strings.Contains(path, "{"+key+"}") && !declared[key] {
					t.Fatal("undeclared exact history identity", path, key)
				}
			}
		}
	}
	if operations != 9 {
		t.Fatal("node history router operation count drift", operations)
	}
}

func TestRuntimeNodeConversationOpenAPIHasBoundedPageQueries(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimeNodeConversationOpenAPI(paths, schemas)
	for path, expected := range map[string]int{"/runtime/node-conversations": 30, "/runtime/node-conversations/{threadID}": 50} {
		op := paths[path].(domain.Row)["get"].(domain.Row)
		queries := map[string]domain.Row{}
		for _, parameter := range op["parameters"].([]domain.Row) {
			if parameter["in"] == "query" {
				queries[parameter["name"].(string)] = parameter
			}
		}
		limit := queries["limit"]["schema"].(domain.Row)
		if limit["default"] != expected || limit["minimum"] != 1 || limit["maximum"] != 100 || queries["cursor"] == nil {
			t.Fatal("unbounded or incompatible history pagination", path, queries)
		}
		if path == "/runtime/node-conversations" && (queries["projectId"]["required"] != true || queries["branchId"]["required"] != true || queries["targetObjectId"]["required"] != false) {
			t.Fatal("history scope must remain exact, with an optional node filter", queries)
		}
		if path == "/runtime/node-conversations" {
			if queries["q"] == nil || queries["q"]["schema"].(domain.Row)["maxLength"] != 200 || op["responses"].(domain.Row)["503"] == nil {
				t.Fatal("search contract missing bounds or explicit unavailable", queries)
			}
		} else if queries["q"] != nil {
			t.Fatal("turn paging must not acquire a search query", queries)
		}
	}
}
