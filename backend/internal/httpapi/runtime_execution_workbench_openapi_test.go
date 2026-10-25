package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"testing"
)

func TestExecutionWorkbenchContractsMatchActualRegisteredRouters(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimeSandboxOpenAPI(paths, schemas)
	count := 0
	err := chi.Walk((&harness.Service{}).Handler().(chi.Routes), func(method, path string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) error {
		if !(strings.HasPrefix(path, "/sandbox/workspaces") || strings.HasPrefix(path, "/collaborations/") || strings.Contains(path, "/web-read")) {
			return nil
		}
		item, ok := paths["/runtime"+path].(domain.Row)
		if !ok || item[strings.ToLower(method)] == nil {
			t.Errorf("implemented route lacks exact contract: %s %s", method, path)
		}
		count++
		return nil
	})
	if err != nil || count < 20 {
		t.Fatal("expected complete actual W3/W4/W5 route walk", count, err)
	}
}

func TestExecutionWorkbenchOpenAPIRestoresOriginalReceiptsWithoutEffectPermission(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimeSandboxOpenAPI(paths, schemas)
	for _, path := range []string{"/runtime/sandbox/workspaces/{workspaceID}/commands/{commandID}", "/runtime/collaborations/preparations/{prepareID}", "/runtime/collaborations/admissions/{commandID}"} {
		get := paths[path].(domain.Row)["get"].(domain.Row)
		if get["requestBody"] != nil || get["responses"].(domain.Row)["200"] == nil {
			t.Fatal("original receipt must recover by GET", path)
		}
	}
	control := schemas["ExecutionCollaborationControl"].(domain.Row)["properties"].(domain.Row)
	for _, key := range []string{"actorId", "receipt", "result", "appliedAt", "returns", "changes"} {
		if control[key] != nil {
			t.Fatal("server or adoption authority in public control", key)
		}
	}
	if !reflect.DeepEqual(control["kind"].(domain.Row)["enum"], []string{"pause", "resume", "cancel", "rework", "finish"}) {
		t.Fatal("only implemented collaboration controls")
	}
	legacy := schemas["RuntimeSandboxInspectionRequest"].(domain.Row)["properties"].(domain.Row)
	if legacy["workspace"] != nil || legacy["urls"] != nil || legacy["code"] != nil {
		t.Fatal("old media request gained authority")
	}
	python := schemas["RuntimeSandboxPythonRequest"].(domain.Row)
	if python["properties"].(domain.Row)["workspace"] == nil || !reflect.DeepEqual(python["required"], []string{"id", "sessionId", "projectId", "branchId", "assetIds", "code", "outputs"}) {
		t.Fatal("workspace must remain optional for existing scripts")
	}
}
