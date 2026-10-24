package httpapi

import (
	"orafo/internal/domain"
	"testing"
)

func TestDramaMemoryOpenAPIForgottenCandidateIsMetadataOnly(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	const id = "11111111-1111-4111-8111-111111111111"
	meta := map[string]any{"artifactId": id, "taskId": id, "generation": 1, "runId": id, "sourceEntityId": id, "memoryInvalidated": true, "memoryPayloadDeleted": true}
	body := map[string]any{"candidate": meta, "reviews": []any{}, "findingIds": []any{}, "adoption": nil, "memoryPayloadDeleted": true}
	validator := dramaProductionValidator(t, schemas, ref("DramaProductionCandidateResponse"))
	if err := validator.Validate(body); err != nil {
		t.Fatal(err)
	}
	meta["value"] = "forgotten-body"
	if validator.Validate(body) == nil {
		t.Fatal("forgotten metadata admitted body")
	}
}

func TestDramaMemoryOpenAPIListMatchesRepositoryLimit(t *testing.T) {
	doc := OpenAPI()
	operation := doc["paths"].(domain.Row)["/runtime/drama-agents/v1/memories"].(domain.Row)["get"].(domain.Row)
	for _, parameter := range operation["parameters"].([]domain.Row) {
		if parameter["name"] == "limit" {
			limit := parameter["schema"].(domain.Row)
			if limit["minimum"] != 1 || limit["maximum"] != 50 {
				t.Fatalf("published memory page must match the repository's 1..50 bound: %#v", limit)
			}
			return
		}
	}
	t.Fatal("missing memory page limit")
}
