package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestCreationOpenAPIWireTimesPrivacyAndReviewedPublish(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerCreationProcessOpenAPI(paths, schemas)
	property := func(schema domain.Row, key string) domain.Row {
		t.Helper()
		props := domain.DecodeRow(schema["properties"])
		return domain.DecodeRow(props[key])
	}
	for _, check := range []domain.Row{
		property(domain.DecodeRow(schemas["PrepareCreationShare"]), "expiresAt"),
		property(domain.DecodeRow(schemas["CreationVersion"]), "createdAt"),
		property(property(domain.DecodeRow(schemas["CreationProcessPage"]), "watermark"), "asOf"),
		property(domain.DecodeRow(property(domain.DecodeRow(schemas["CreationProcessPage"]), "items")["items"]), "time"),
	} {
		if check["type"] != "string" || check["format"] != "date-time" {
			t.Fatalf("wire timestamp must be an RFC3339 string: %#v", check)
		}
	}
	for _, name := range []string{"CreationVersion", "CreationShare", "CreationPublicManifest"} {
		raw, _ := json.Marshal(schemas[name])
		for _, field := range []string{"snapshot", "token", "actorId", "workspaceId", "generations", "policyDigest"} {
			if strings.Contains(string(raw), `"`+field+`":`) {
				t.Fatalf("private field %s was published in %s", field, name)
			}
		}
	}
	post := domain.DecodeRow(domain.DecodeRow(paths["/projects/{projectID}/creation-shares/{shareID}/publish"])["post"])
	body := domain.DecodeRow(post["requestBody"])
	content := domain.DecodeRow(domain.DecodeRow(body["content"])["application/json"])
	required := domain.DecodeRow(content["schema"])["required"]
	raw, _ := json.Marshal(required)
	if !strings.Contains(string(raw), `"digest"`) || !strings.Contains(string(raw), `"operationId"`) {
		t.Fatal("publish must require the exact reviewed digest and original operation identity")
	}
}
