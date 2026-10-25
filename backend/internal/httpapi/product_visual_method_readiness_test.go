package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestProductVisualReadinessPublicContractKeepsExecutionSeparate(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerProductVisualMethodsOpenAPI(paths, schemas)
	base := "/projects/{projectID}/product-visual-methods"
	get := paths[base+"/readiness"].(domain.Row)["get"].(domain.Row)
	parameters := get["parameters"].([]domain.Row)
	if len(parameters) != 1 || parameters[0]["name"] != "branchId" || parameters[0]["required"] != true {
		t.Fatal(get)
	}
	for _, name := range []string{"ProductVisualReadinessV1", "ProductVisualRendererReadinessV1", "ProductVisualDesignTemplateV1", "ProductVisualRequiredCheckV1"} {
		if schemas[name] == nil {
			t.Fatal("missing public projection", name)
		}
	}
	raw, _ := json.Marshal(schemas["ProductVisualRendererReadinessV1"])
	for _, private := range []string{"nodePath", "directory", "storage_key", "apiKey", "profilePath"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("public renderer observation exposes runtime configuration", private)
		}
	}
	view, _ := json.Marshal(schemas["ProductVisualMethodViewV1"])
	for _, field := range []string{"requiredChecks", "designTemplates", "renderer"} {
		if !strings.Contains(string(view), `"`+field+`"`) {
			t.Fatal("missing original method consumer projection", field)
		}
	}
	post := paths[base+"/source-preview"].(domain.Row)["post"].(domain.Row)
	if !strings.Contains(post["summary"].(string), "viewers") || !strings.Contains(post["summary"].(string), "without requiring a renderer") {
		t.Fatal(post)
	}
}
