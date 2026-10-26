package httpapi

import (
	"orafo/internal/domain"
	"testing"
)

func TestProjectEventContractPreservesExactCursorAndHeader(t *testing.T) {
	op := OpenAPI()["paths"].(domain.Row)["/projects/{projectID}/events"].(domain.Row)["get"].(domain.Row)
	params := op["parameters"].([]domain.Row)
	found := map[string]bool{}
	for _, p := range params {
		name, _ := p["name"].(string)
		if name == "cursor" || name == "Last-Event-ID" {
			if p["schema"].(domain.Row)["type"] != "string" {
				t.Fatalf("%s must preserve exact int64 decimal bytes", name)
			}
			found[name] = true
		}
	}
	if !found["cursor"] || !found["Last-Event-ID"] {
		t.Fatalf("actual replay selectors missing: %v", found)
	}
}
