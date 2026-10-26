package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"testing"
)

func TestRunTraceOpenAPIReadOnlyMetadata(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRunTraceOpenAPI(paths, schemas)
	path := paths["/runtime/runs/{runID}/trace"].(domain.Row)
	if len(path) != 1 || path["get"] == nil {
		t.Fatal("trace must have only GET")
	}
	assertSupplementalJSONFields(t, "RuntimeRunTraceV1", schemas["RuntimeRunTraceV1"].(domain.Row), reflect.TypeOf(harness.RunTraceV1{}))
	b, _ := json.Marshal(schemas)
	for _, bad := range []string{`"goal":`, `"prompt":`, `"instruction":`, `"storageKey":`, `"provenance":`, `"sourceMap":`} {
		if strings.Contains(string(b), bad) {
			t.Fatal("body or fabricated field in trace schema", bad)
		}
	}
	op := path["get"].(domain.Row)
	if op["requestBody"] != nil || len(op["parameters"].([]domain.Row)) != 3 {
		t.Fatal("strict original scope lost")
	}
}
