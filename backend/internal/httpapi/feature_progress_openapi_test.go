package httpapi

import (
	"testing"

	"orafo/internal/domain"
)

func TestFeatureProgressOpenAPIUsesServerBaseAndCookieOnly(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	for _, path := range []string{"/feature-progress", "/feature-progress/source"} {
		if _, duplicated := paths["/api/v1"+path]; duplicated {
			t.Fatalf("API prefix must be provided by servers: %s", path)
		}
		operation := paths[path].(domain.Row)["get"].(domain.Row)
		security := operation["security"].([]domain.Row)
		if len(security) != 1 || security[0]["sessionCookie"] == nil || security[0]["bearerAuth"] != nil {
			t.Fatalf("developer browser-only contract changed: %#v", security)
		}
	}
	parameters := paths["/feature-progress/source"].(domain.Row)["get"].(domain.Row)["parameters"].([]domain.Row)
	for _, name := range []string{"index", "path", "sha256"} {
		found := false
		for _, parameter := range parameters {
			if parameter["name"] == name && parameter["required"] == true {
				found = true
			}
		}
		if !found {
			t.Fatalf("source identity parameter is not required: %s", name)
		}
	}
}
