package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestImageBatchOpenAPIKeepsAdmissionAndRecoveryBoundaries(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerImageBatchOpenAPI(paths, schemas)
	for _, path := range []string{"/runtime/image-batches", "/runtime/image-batches/{batchId}"} {
		if paths[path] == nil {
			t.Fatal("missing route", path)
		}
	}
	raw, err := json.Marshal(schemas)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"maxItems\":4", "minItems\":2", "requestDigest", "operationId", "accepted", "rejected", "without early credit holds", "UTF-16", "JSON.stringify", "unknown"} {
		if !strings.Contains(string(raw), text) {
			t.Fatal("contract omits", text)
		}
	}
	item := schemas["ImageBatchItemRequest"].(domain.Row)
	if item["additionalProperties"] != false {
		t.Fatal("open item", item)
	}
	props := item["properties"].(domain.Row)
	for _, key := range []string{"imageBatch", "prompt", "skillRef", "agentMedia", "contextPolicy"} {
		if _, ok := props[key]; ok {
			t.Fatal("private/specialized body exposed", key)
		}
	}
	for path, value := range paths {
		operations := value.(domain.Row)
		for _, op := range operations {
			responses := op.(domain.Row)["responses"].(domain.Row)
			for _, status := range []string{"400", "401", "403", "404", "409", "503"} {
				if responses[status] == nil {
					t.Fatal(path, status)
				}
			}
		}
	}
}
