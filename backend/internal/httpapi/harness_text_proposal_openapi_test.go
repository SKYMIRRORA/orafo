package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestHarnessTextProposalOpenAPIExactProposalOnlyContract(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	routes := map[string]string{
		"/runtime/projects/{projectID}/text-revision-runs":                   "post",
		"/runtime/projects/{projectID}/text-revision-run-admissions/{runID}": "get",
		"/runtime/runs/{runID}/text-revision-proposals":                      "get",
		"/runtime/runs/{runID}/text-revision-proposals/{proposalID}":         "get",
		"/runtime/runs/{runID}/text-revision-proposals/{proposalID}/binding": "put",
		"/runtime/runs/{runID}/text-revision-proposals/{proposalID}/result":  "post",
	}
	for path, verb := range routes {
		route, ok := paths[path].(domain.Row)
		if !ok || route[verb] == nil {
			t.Fatal("missing route", path)
		}
		if route["delete"] != nil {
			t.Fatal("unsupported mutation", path)
		}
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	if !reflect.DeepEqual(props("HarnessTextRun")["textRevisionSelection"], ref("HarnessTextSelection")) || props("HarnessTextRun")["mode"].(domain.Row)["const"] != "discuss" {
		t.Fatal("wrong public Run")
	}
	if _, ok := props("HarnessTextSelection")["Sources"]; ok {
		t.Fatal("internal sources exposed")
	}
	if props("HarnessTextSpeechSource")["ownerEntityId"] == nil {
		t.Fatal("frozen speech owner missing")
	}
	if !reflect.DeepEqual(props("HarnessTextProposal")["proposedCommand"], ref("HarnessTextProposedCommand")) {
		t.Fatal("untyped proposed command")
	}
	if props("HarnessTextProposedCommand")["type"].(domain.Row)["const"] != "content.revision.apply" || props("HarnessTextProposedCommand")["editLeases"] != nil {
		t.Fatal("binding widens command")
	}
	if props("HarnessTextRunAdmission")["state"].(domain.Row)["const"] != "rejected" {
		t.Fatal("admission fakes Run")
	}
	a, e := json.Marshal(doc)
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(OpenAPI())
	if e != nil || string(a) != string(b) {
		t.Fatal("unstable schema generation", e)
	}
}
