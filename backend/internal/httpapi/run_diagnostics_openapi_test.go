package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"strings"
	"testing"
)

func TestRunDiagnosticsOpenAPIActualReadOnlyContract(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRunDiagnosticsOpenAPI(paths, schemas)
	p := paths["/runtime/runs/{runID}/diagnostics"].(domain.Row)
	if len(p) != 1 || p["get"] == nil {
		t.Fatal("diagnostics must be GET only")
	}
	op := p["get"].(domain.Row)
	if op["requestBody"] != nil || len(op["parameters"].([]domain.Row)) != 3 {
		t.Fatal("strict original scope lost")
	}
	assertSupplementalJSONFields(t, "RuntimeRunDiagnosticsV1", schemas["RuntimeRunDiagnosticsV1"].(domain.Row), reflect.TypeOf(harness.RunDiagnosticsV1{}))
	raw, _ := json.Marshal(schemas)
	for _, key := range []string{`"goal":`, `"prompt":`, `"messages":`, `"request":`, `"result":`, `"endpoint":`, `"apiKey":`, `"payload":`, `"providerJob":`, `"quoteToken":`} {
		if strings.Contains(string(raw), key) {
			t.Fatal("private body or execution field exposed", key)
		}
	}
	if strings.Contains(string(marshalContractJSON(op["security"])), "bearerAuth") {
		t.Fatal("bearer cannot substitute developer browser session")
	}
}

func marshalContractJSON(v any) []byte { b, _ := json.Marshal(v); return b }
