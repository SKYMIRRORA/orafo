package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"testing"
)

func TestSandboxPythonOpenAPIDedicatedExplicitCodeAndOutputs(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimeSandboxOpenAPI(paths, schemas)
	request := schemas["RuntimeSandboxPythonRequest"].(domain.Row)
	assertSupplementalJSONFields(t, "RuntimeSandboxPythonRequest", request, reflect.TypeOf(harness.SandboxPythonRequest{}))
	if !reflect.DeepEqual(request["required"], []string{"id", "sessionId", "projectId", "branchId", "assetIds", "code", "outputs"}) {
		t.Fatal("complete explicit program admission required")
	}
	props := request["properties"].(domain.Row)
	for _, name := range []string{"purpose", "actorId", "workspaceId", "command", "hostPath", "token", "profileDigest"} {
		if props[name] != nil {
			t.Fatal("caller authored trusted identity or runtime", name)
		}
	}
	legacy := schemas["RuntimeSandboxInspectionRequest"].(domain.Row)["properties"].(domain.Row)
	if legacy["code"] != nil || legacy["outputs"] != nil {
		t.Fatal("legacy media contract widened")
	}
	op := paths["/runtime/sandbox/python-executions"].(domain.Row)["post"].(domain.Row)
	if op["responses"].(domain.Row)["202"] == nil || op["responses"].(domain.Row)["503"] == nil {
		t.Fatal("acceptance is not completion or fallback")
	}
	if len(schemas["RuntimeSandboxPythonOutputSpec"].(domain.Row)["oneOf"].([]domain.Row)) != 3 {
		t.Fatal("slot MIME pair must be fixed")
	}
}
