package httpapi

import (
	"orafo/internal/domain"
	"testing"
)

func TestRunEventsContractDocumentsSSE(t *testing.T) {
	op := OpenAPI()["paths"].(domain.Row)["/runtime/runs/{runID}/events"].(domain.Row)["get"].(domain.Row)
	params := op["parameters"].([]domain.Row)
	found := map[string]bool{}
	for _, p := range params {
		name, _ := p["name"].(string)
		if name == "after" || name == "stream" || name == "Last-Event-ID" {
			found[name] = true
		}
	}
	if !found["after"] || !found["stream"] || !found["Last-Event-ID"] {
		t.Fatalf("run events SSE selectors missing: %v", found)
	}
	content := op["responses"].(domain.Row)["200"].(domain.Row)["content"].(domain.Row)
	if _, ok := content["text/event-stream"]; !ok {
		t.Fatal("run events 200 must advertise text/event-stream")
	}
	if _, ok := content["application/json"]; !ok {
		t.Fatal("run events 200 must keep application/json snapshot")
	}
}
