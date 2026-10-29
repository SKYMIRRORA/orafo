package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestRuntimeUsageContractSeparatesWorkspaceAndProjectEvidence(t *testing.T) {
	schemas := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	usage := schemas["RuntimeUsage"].(domain.Row)
	properties := usage["properties"].(domain.Row)
	if usage["additionalProperties"] != false || properties["measurements"] == nil || properties["projectMeasurements"] == nil {
		t.Fatal("usage scope metadata contract missing or widened", usage)
	}
	raw, err := json.Marshal(properties["projectMeasurements"])
	if err != nil || !strings.Contains(string(raw), "RuntimeUsageMeasurements") || !strings.Contains(string(raw), "null") {
		t.Fatal("project evidence is not nullable outside a project", string(raw), err)
	}
	description := schemas["RuntimeUsageMeasurements"].(domain.Row)["description"].(string)
	if !strings.Contains(description, "does not imply") || !strings.Contains(description, "projectMeasurements") {
		t.Fatal("scope boundary was omitted", description)
	}
}
