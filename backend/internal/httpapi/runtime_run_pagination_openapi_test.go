package httpapi

import (
	"testing"

	"orafo/internal/domain"
)

func TestRuntimeRunPaginationOpenAPIPreservesOriginalCreate(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	route := paths["/runtime/runs"].(domain.Row)
	if route["post"] == nil {
		t.Fatal("pagination removed original Run creation")
	}
	get := route["get"].(domain.Row)
	parameters := map[string]domain.Row{}
	for _, parameter := range get["parameters"].([]domain.Row) {
		parameters[domain.String(parameter, "name")] = parameter
	}
	limit := parameters["limit"]["schema"].(domain.Row)
	if limit["minimum"] != 1 || limit["maximum"] != 100 || limit["default"] != 100 || parameters["cursor"] == nil || get["requestBody"] != nil {
		t.Fatal("bounded read-only pagination contract missing", parameters)
	}
	schema := doc["components"].(domain.Row)["schemas"].(domain.Row)["RuntimeRunList"].(domain.Row)
	if schema["properties"].(domain.Row)["nextCursor"] == nil {
		t.Fatal("next cursor missing from actual list response")
	}
	for _, required := range schema["required"].([]string) {
		if required == "nextCursor" {
			t.Fatal("legacy final page must omit nextCursor")
		}
	}
}
