package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestArchivePublicationContractRetainsOriginalRecoveryAndQuotaScope(t *testing.T) {
	raw, err := json.Marshal(OpenAPI())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	paths := doc["paths"].(map[string]any)
	path := paths["/projects/import-operations/{operationID}"].(map[string]any)
	if path["get"] == nil {
		t.Fatal("recovery route must remain a read-only registered GET")
	}
	for method := range path {
		if method != "get" && method != "parameters" {
			t.Fatal("recovery route advertises a mutation", method)
		}
	}
	get := path["get"].(map[string]any)
	if get["requestBody"] != nil || !strings.Contains(get["summary"].(string), "current author") {
		t.Fatal("recovery lost current author/readonly scope")
	}
	parameter := get["parameters"].([]any)[0].(map[string]any)
	if parameter["name"] != "operationID" || parameter["required"] != true || parameter["schema"].(map[string]any)["maxLength"] != float64(300) {
		t.Fatal("original operation identity omitted or restricted to new UUIDs")
	}
	post := paths["/projects/import"].(map[string]any)["post"].(map[string]any)
	for _, code := range []string{"200", "201", "503"} {
		response := post["responses"].(map[string]any)[code].(map[string]any)
		if response["headers"].(map[string]any)["X-Archive-Operation-Id"] == nil {
			t.Fatal("import identity lost on response", code)
		}
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	storage := schemas["StorageFiles"].(map[string]any)["properties"].(map[string]any)
	if storage["archiveImports"] == nil || storage["archiveImportsCoverage"].(map[string]any)["const"] != "current_author_latest_50" || storage["summary"].(map[string]any)["properties"].(map[string]any)["archiveReservedBytes"] == nil {
		t.Fatal("storage contract omits unresolved import holds or bounded author coverage")
	}
	if schemas["Error"] == nil {
		t.Fatal("unconfirmed response references a missing error schema")
	}
}
