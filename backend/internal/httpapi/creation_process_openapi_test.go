package httpapi

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestCreationOpenAPIMutationSuccessStatusesMatchHandlers(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerCreationProcessOpenAPI(paths, schemas)
	for _, check := range []struct {
		name string
		path string
		want []string
	}{
		{"save first or replay", "/projects/{projectID}/creation-versions", []string{"200", "201"}},
		{"prepare first or replay", "/projects/{projectID}/creation-shares/prepare", []string{"200", "201"}},
		{"copy including replay", "/projects/{projectID}/creation-versions/{versionID}/copy", []string{"201"}},
		{"publish including replay", "/projects/{projectID}/creation-shares/{shareID}/publish", []string{"200"}},
		{"revoke including replay", "/projects/{projectID}/creation-shares/{shareID}/revoke", []string{"200"}},
	} {
		t.Run(check.name, func(t *testing.T) {
			operation := domain.DecodeRow(domain.DecodeRow(paths[check.path])["post"])
			responses := domain.DecodeRow(operation["responses"])
			var got []string
			for status := range responses {
				if strings.HasPrefix(status, "2") {
					got = append(got, status)
				}
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, check.want) {
				t.Fatalf("POST %s success statuses = %v, handler requires %v", check.path, got, check.want)
			}
			for _, status := range got {
				response := domain.DecodeRow(responses[status])
				content := domain.DecodeRow(response["content"])
				if content["application/json"] == nil {
					t.Fatalf("POST %s status %s must retain the JSON receipt schema", check.path, status)
				}
			}
		})
	}
}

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
