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
