package httpapi

import (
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