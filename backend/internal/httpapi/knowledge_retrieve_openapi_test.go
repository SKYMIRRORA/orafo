package httpapi

import (
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestKnowledgeRetrieveOpenAPIPathRegistered(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerKnowledgeRetrieveOpenAPI(paths, schemas)
	post, ok := paths["/knowledge/retrieve"].(domain.Row)["post"].(domain.Row)
	if !ok || post["summary"] == nil {
		t.Fatal("retrieve path missing")
	}
	for _, name := range []string{"KnowledgeRetrieveRequest", "KnowledgeRetrieveResponse", "KnowledgeRetrieveHit"} {
		if schemas[name] == nil {
			t.Fatalf("schema %s missing", name)
		}
	}
	req := schemas["KnowledgeRetrieveRequest"].(domain.Row)
	required, _ := req["required"].([]string)
	found := false
	for _, r := range required {
		if r == "query" {
			found = true
		}
	}
	if !found {
		t.Fatal("query must be required")
	}
}

func TestKnowledgeRetrieveOpenAPIMatchStrategyAndIndexFailedHonesty(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerKnowledgeRetrieveOpenAPI(paths, schemas)
	resp := domain.DecodeRow(schemas["KnowledgeRetrieveResponse"])
	props := domain.DecodeRow(resp["properties"])
	ms := domain.DecodeRow(props["matchStrategy"])
	if ms["const"] != "strpos_and_tsvector_simple" {
		t.Fatalf("matchStrategy const=%v", ms["const"])
	}
	desc, _ := ms["description"].(string)
	for _, need := range []string{"strpos", "CJK", "tokenizer"} {
		if !strings.Contains(desc, need) {
			t.Fatalf("matchStrategy description missing %q: %q", need, desc)
		}
	}
	idxf := domain.DecodeRow(props["indexFailedMatched"])
	iddesc, _ := idxf["description"].(string)
	for _, need := range []string{"knowledge_unavailable", "fake"} {
		if !strings.Contains(iddesc, need) {
			t.Fatalf("indexFailedMatched description missing %q: %q", need, iddesc)
		}
	}
}

func TestKnowledgeOpenAPIErrorCodeTable(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerKnowledgeRetrieveOpenAPI(paths, schemas)
	registerKnowledgeMemesOpenAPI(paths, schemas)
	registerKnowledgeModelInputOpenAPI(paths, schemas)
	_ = schemas
	want := map[string]int{
		"knowledge_permission_unavailable": 403,
		"knowledge_unavailable":            400,
		"not_implemented":                  404,
		"invalid_argument":                 400,
		"forbidden":                        403,
		"not_found":                        404,
		"revision_conflict":                409,
		"unauthenticated":                  401,
	}
	check := func(opName string, op domain.Row) {
		t.Helper()
		raw, ok := op["x-orafo-knowledge-error-codes"]
		if !ok || raw == nil {
			t.Fatalf("%s missing x-orafo-knowledge-error-codes", opName)
		}
		rows, ok := raw.([]domain.Row)
		if !ok || len(rows) == 0 {
			t.Fatalf("%s error-code table type/empty: %T", opName, raw)
		}
		got := map[string]int{}
		for _, row := range rows {
			code, _ := row["code"].(string)
			httpStatus, _ := row["http"].(int)
			if code == "" || httpStatus == 0 {
				t.Fatalf("%s bad row %+v", opName, row)
			}
			got[code] = httpStatus
		}
		for code, status := range want {
			if got[code] != status {
				t.Fatalf("%s code %s http=%d want %d", opName, code, got[code], status)
			}
		}
	}
	post := paths["/knowledge/retrieve"].(domain.Row)["post"].(domain.Row)
	check("POST /knowledge/retrieve", post)
	get := paths["/knowledge/memes"].(domain.Row)["get"].(domain.Row)
	check("GET /knowledge/memes", get)
	patch := paths["/knowledge/memes/{id}"].(domain.Row)["patch"].(domain.Row)
	check("PATCH /knowledge/memes/{id}", patch)
	del := paths["/knowledge/memes/{id}"].(domain.Row)["delete"].(domain.Row)
	check("DELETE /knowledge/memes/{id}", del)
	upload := paths["/knowledge/upload"].(domain.Row)["post"].(domain.Row)
	check("POST /knowledge/upload", upload)
	grant := paths["/knowledge/memes/{id}/model-input/commands"].(domain.Row)["post"].(domain.Row)
	check("POST /knowledge/memes/{id}/model-input/commands", grant)
	getSummary, _ := get["summary"].(string)
	if !strings.Contains(getSummary, "archived") {
		t.Fatalf("GET /knowledge/memes summary must document archived exclusion: %q", getSummary)
	}
}

func TestKnowledgeOpenAPIRetrieveOutcomesTable(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerKnowledgeRetrieveOpenAPI(paths, schemas)
	_ = schemas
	post := paths["/knowledge/retrieve"].(domain.Row)["post"].(domain.Row)
	raw := post["x-orafo-knowledge-retrieve-outcomes"]
	if raw == nil {
		t.Fatal("missing x-orafo-knowledge-retrieve-outcomes")
	}
	var outcomes []domain.Row
	switch v := raw.(type) {
	case []domain.Row:
		outcomes = v
	case []any:
		for _, item := range v {
			outcomes = append(outcomes, domain.DecodeRow(item))
		}
	default:
		t.Fatalf("unexpected outcomes type %T", raw)
	}
	found := map[string]bool{}
	for _, row := range outcomes {
		r := domain.DecodeRow(row)
		o, _ := r["outcome"].(string)
		found[o] = true
		if r["http"] == nil || r["when"] == nil {
			t.Fatalf("incomplete outcome row %#v", r)
		}
	}
	for _, need := range []string{"ok", "no_hit", "invalid_argument", "knowledge_unavailable", "knowledge_permission_unavailable", "unauthenticated"} {
		if !found[need] {
			t.Fatalf("missing outcome %q", need)
		}
	}
}
