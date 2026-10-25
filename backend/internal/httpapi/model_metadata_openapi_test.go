package httpapi

import (
	"encoding/json"
	"testing"
)

func TestModelMetadataOpenAPISeparatesAdminMetadataFromMediaChoices(t *testing.T) {
	raw, err := json.Marshal(OpenAPI())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	paths := doc["paths"].(map[string]any)
	for _, path := range []string{"/developer/models", "/developer/models/commands/{commandID}"} {
		if paths[path] == nil {
			t.Fatal("registered administration route missing from contract", path)
		}
		for _, method := range []string{"get", "post"} {
			operation, ok := paths[path].(map[string]any)[method].(map[string]any)
			if !ok {
				continue
			}
			security := operation["security"].([]any)
			if len(security) != 1 || security[0].(map[string]any)["sessionCookie"] == nil {
				t.Fatal("model administration advertised bearer access", path, security)
			}
		}
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	managed := schemas["RuntimeManagedModel"].(map[string]any)["properties"].(map[string]any)
	if managed["revision"] == nil || managed["patterns"] == nil {
		t.Fatal("persisted model identity omitted from public management projection")
	}
	modes := managed["modality"].(map[string]any)["enum"].([]any)
	found := map[string]bool{}
	for _, mode := range modes {
		found[mode.(string)] = true
	}
	if !found["text"] || !found["dictation"] || !found["transcription"] {
		t.Fatal("direct adapter management modes missing", modes)
	}
	media := schemas["RuntimeCatalogModel"].(map[string]any)["properties"].(map[string]any)["modality"].(map[string]any)["enum"].([]any)
	if len(media) != 3 {
		t.Fatal("ASR or dictation was advertised as a media-generation choice", media)
	}
}
