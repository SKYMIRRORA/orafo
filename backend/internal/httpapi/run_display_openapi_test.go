package httpapi

import (
	"orafo/internal/domain"
	"testing"
)

func TestRuntimeRunDisplayOpenAPIReadOnlyFields(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	run := schemas["RuntimeRun"].(domain.Row)
	props := run["properties"].(domain.Row)
	for _, key := range []string{"displayTitle", "displayGoal", "targetSnapshot"} {
		if props[key] == nil {
			t.Fatal("missing read field", key)
		}
		for _, required := range run["required"].([]string) {
			if required == key {
				t.Fatal("ordinary Runs must omit projection", key)
			}
		}
		if schemas["RuntimeCreateRun"].(domain.Row)["properties"].(domain.Row)[key] != nil {
			t.Fatal("client can forge display source", key)
		}
	}
	for _, p := range []string{"/runtime/runs", "/runtime/runs/{runID}"} {
		get := paths[p].(domain.Row)["get"].(domain.Row)
		if get["requestBody"] != nil {
			t.Fatal("GET cannot mutate", p)
		}
	}
	if paths["/runtime/runs"].(domain.Row)["post"] == nil {
		t.Fatal("original create contract removed")
	}
	readProps := schemas["RuntimeRunRead"].(domain.Row)["properties"].(domain.Row)
	for _, key := range []string{"objectIds", "allowedTools"} {
		readScope := readProps["scope"].(domain.Row)["properties"].(domain.Row)
		postScope := props["scope"].(domain.Row)["properties"].(domain.Row)
		if readScope[key].(domain.Row)["anyOf"] == nil || postScope[key].(domain.Row)["anyOf"] != nil {
			t.Fatal("historical read schema changed original POST contract", key)
		}
	}
}

func TestRuntimeRunReadUsesActualPublicSelections(t *testing.T) {
	schemas := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	read := schemas["RuntimeRunRead"].(domain.Row)["properties"].(domain.Row)
	original := schemas["RuntimeRun"].(domain.Row)["properties"].(domain.Row)
	for key, name := range map[string]string{"filmSelection": "HarnessFilmSelection", "textRevisionSelection": "HarnessTextSelection", "storyOutlineSelection": "HarnessStoryOutlineSelection"} {
		if got := read[key].(domain.Row)["anyOf"].([]domain.Row)[0]["$ref"]; got != "#/components/schemas/"+name {
			t.Fatalf("%s public selection: %v", key, got)
		}
		if original[key].(domain.Row)["anyOf"].([]domain.Row)[0]["$ref"] != nil {
			t.Fatal("original selection contract was mutated", key)
		}
	}
	if read["referenceConfigurationId"] != nil || original["referenceConfigurationId"] == nil {
		t.Fatal("private reference configuration must be removed only from GET")
	}
	check := func(got, old domain.Row, names ...string) {
		a := got["anyOf"].([]domain.Row)[0]
		b := old["anyOf"].([]domain.Row)[0]
		if a["additionalProperties"] != false {
			t.Fatal("public selection must remain closed")
		}
		for _, name := range names {
			if a["properties"].(domain.Row)[name] != nil || b["properties"].(domain.Row)[name] == nil {
				t.Fatal("private field schema drift", name)
			}
			for _, required := range a["required"].([]string) {
				if required == name {
					t.Fatal("removed private field remains required", name)
				}
			}
		}
	}
	check(read["speechSegment"].(domain.Row), original["speechSegment"].(domain.Row), "configurationId")
	check(read["result"].(domain.Row)["properties"].(domain.Row)["providerJob"].(domain.Row), original["result"].(domain.Row)["properties"].(domain.Row)["providerJob"].(domain.Row), "configurationId", "downloadUrl")
	if read["referenceModel"] == nil || read["video"] == nil {
		t.Fatal("valid public video fields were omitted")
	}
}

func TestRuntimeRunReadKeepsEmbeddedSpeechAndImageFields(t *testing.T) {
	s := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	read := s["RuntimeRunRead"].(domain.Row)["properties"].(domain.Row)
	original := s["RuntimeRun"].(domain.Row)["properties"].(domain.Row)
	for field, keys := range map[string][]string{"speechSegment": {"documentId", "segmentId", "expectedContentRevision", "voiceVersionId", "readingId"}, "imageEdit": {"sourceAssetId", "maskAssetId", "sourceTakeId"}} {
		p := read[field].(domain.Row)["anyOf"].([]domain.Row)[0]["properties"].(domain.Row)
		op := original[field].(domain.Row)["anyOf"].([]domain.Row)[0]["properties"].(domain.Row)
		for _, key := range keys {
			if p[key] == nil || op[key] != nil {
				t.Fatal("GET embedded field or original schema drift", field, key)
			}
		}
	}
}
