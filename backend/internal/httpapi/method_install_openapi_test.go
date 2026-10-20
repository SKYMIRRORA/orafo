package httpapi

import (
	"orafo/internal/domain"
	"testing"
)

func TestMethodInstallOpenAPIDocumentsFrozenOriginalIdentity(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	for _, p := range []string{"/runtime/method-installs", "/runtime/method-installs/sources", "/runtime/method-installs/preview", "/runtime/method-installs/commands", "/runtime/method-installs/commands/{commandID}", "/runtime/method-installs/legacy/{runID}", "/runtime/method-installs/legacy-bindings", "/runtime/runs", "/runtime/skills/invoke"} {
		if paths[p] == nil {
			t.Fatal("method route undocumented", p)
		}
	}
	preview := schemas["MethodLegacyPreview"].(domain.Row)["properties"].(domain.Row)
	if preview["deadline"].(domain.Row)["format"] != "date-time" {
		t.Fatal("original deadline lost")
	}
	if preview["lock"] != nil {
		t.Fatal("private preview lock leaked")
	}
	command := schemas["MethodInstallCommand"].(domain.Row)["properties"].(domain.Row)
	for _, key := range []string{"commandId", "expectedRevision", "previewDigest", "installId"} {
		if command[key] == nil {
			t.Fatal(key)
		}
	}
	if schemas["RuntimeCreateRun"].(domain.Row)["properties"].(domain.Row)["methodSelection"] == nil {
		t.Fatal("ordinary route method gate missing")
	}
}
