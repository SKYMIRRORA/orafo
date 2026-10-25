package httpapi

import (
	"testing"

	"orafo/internal/domain"
)

func TestUgcLipsyncOpenAPIOriginalDualSourceContract(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	for path, method := range map[string]string{
		"/ugc-lipsync/capabilities":                               "get",
		"/projects/{projectID}/ugc-lipsync/prepare":               "post",
		"/projects/{projectID}/ugc-lipsync/{operationID}":         "get",
		"/projects/{projectID}/ugc-lipsync/{operationID}/execute": "post",
		"/projects/{projectID}/ugc-lipsync/{operationID}/cancel":  "post",
	} {
		entry, ok := paths[path].(domain.Row)
		if !ok || entry[method] == nil {
			t.Fatalf("missing %s %s", method, path)
		}
	}
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	prepare := schemas["UgcLipsyncPrepare"].(domain.Row)["properties"].(domain.Row)
	for _, name := range []string{"operationId", "branchId", "videoAssetId", "audioAssetId"} {
		if prepare[name] == nil {
			t.Fatalf("prepare lost %s", name)
		}
	}
	op := schemas["UgcLipsyncOperation"].(domain.Row)["properties"].(domain.Row)
	for _, name := range []string{"video", "audio", "videoFacts", "audioFacts", "digest", "profileDigest", "output"} {
		if op[name] == nil {
			t.Fatalf("receipt lost %s", name)
		}
	}
	for _, name := range []string{"url", "script", "path", "model"} {
		if prepare[name] != nil {
			t.Fatalf("prepare accepts arbitrary %s", name)
		}
	}
	if paths["/character-identities"] == nil || schemas["CharacterIdentityBinding"] == nil {
		t.Fatal("fixed person version contract is not registered")
	}
}
