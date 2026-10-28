package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"testing"
)

func TestScriptSetterOpenAPIUsesStrictVersionedSceneContract(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	schemas["RuntimeCreateRun"] = obj(domain.Row{}, "projectId", "goal")
	schemas["RuntimeRun"] = obj(domain.Row{})
	schemas["RuntimeRunRead"] = obj(domain.Row{})
	registerScriptSetterOpenAPI(paths, schemas)
	selection := schemas["ScriptSetterV2ScriptCreativeSelectionV2"].(domain.Row)
	assertSupplementalJSONFields(t, "ScriptCreativeSelectionV2", selection, reflect.TypeOf(harness.ScriptCreativeSelectionV2{}))
	if selection["additionalProperties"] != false || len(selection["required"].([]string)) < 12 {
		t.Fatal("selection shape weakened", selection)
	}
	if schemas["ScriptSetterV2SetterOutputScope"].(domain.Row)["properties"].(domain.Row)["kind"].(domain.Row)["const"] != "scene" {
		t.Fatal("scene boundary missing")
	}
	if schemas["RuntimeCreateRun"].(domain.Row)["properties"].(domain.Row)["scriptSetter"] == nil || schemas["RuntimeRunRead"].(domain.Row)["properties"].(domain.Row)["scriptSetter"] == nil {
		t.Fatal("actual Runtime wire omitted setter binding")
	}
	count := 0
	for _, raw := range paths {
		for _, value := range raw.(domain.Row) {
			count++
			op := value.(domain.Row)
			if op["security"] == nil || op["responses"].(domain.Row)["409"] == nil {
				t.Fatal("setter operation missing scoped conflicts")
			}
		}
	}
	if count != 8 {
		t.Fatal("route operation count", count)
	}
}
