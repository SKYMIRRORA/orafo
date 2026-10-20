package httpapi

import (
	"reflect"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/harness"
)

func TestRuntimeSandboxOpenAPIAuthorityAndOriginalIdentity(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimeSandboxOpenAPI(paths, schemas)
	request := schemas["RuntimeSandboxInspectionRequest"].(domain.Row)
	assertSupplementalJSONFields(t, "RuntimeSandboxInspectionRequest", request, reflect.TypeOf(harness.SandboxInspectionRequest{}))
	if !reflect.DeepEqual(request["required"], []string{"id", "sessionId", "projectId", "branchId", "assetIds", "purpose"}) {
		t.Fatal("all original identity and frozen selection fields are required")
	}
	props := request["properties"].(domain.Row)
	for _, forbidden := range []string{"actorId", "workspaceId", "hostPath", "command", "image", "token", "state"} {
		if props[forbidden] != nil {
			t.Fatalf("client cannot author %s", forbidden)
		}
	}
	for name, value := range map[string]any{"RuntimeSandboxInspection": harness.SandboxInspection{}, "RuntimeSandboxSource": harness.SandboxSource{}, "RuntimeSandboxResource": harness.SandboxResource{}} {
		assertSupplementalJSONFields(t, name, schemas[name].(domain.Row), reflect.TypeOf(value))
	}
	create := paths["/runtime/sandbox/inspections"].(domain.Row)["post"].(domain.Row)
	if create["responses"].(domain.Row)["202"] == nil || create["responses"].(domain.Row)["503"] == nil {
		t.Fatal("acceptance and unavailable isolation are distinct from completion")
	}
	resource := paths["/runtime/runs/{runID}/sandbox/resources/{slot}"].(domain.Row)["get"].(domain.Row)
	params := resource["parameters"].([]domain.Row)
	if len(params) != 2 || params[0]["name"] != "runID" || params[1]["name"] != "slot" || params[0]["required"] != true || params[1]["required"] != true {
		t.Fatal("resource identity must be complete")
	}
	if resource["responses"].(domain.Row)["200"].(domain.Row)["content"].(domain.Row)["image/png"] == nil {
		t.Fatal("contact sheet must be real binary media, not an invented JSON result")
	}
}
