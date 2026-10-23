package httpapi

import (
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func TestRuntimeReferenceFenceOriginalVersionsOpenAPI(t *testing.T) {
	_, schemas := runtimeCoreTestDocument()
	for _, name := range []string{"RuntimeCreateRun", "RuntimeRun"} {
		properties := schemas[name].(domain.Row)["properties"].(domain.Row)
		if properties["referenceFence"] == nil {
			t.Fatal("original reference fence absent", name)
		}
	}
	fence := schemas["RuntimeReferenceFence"].(domain.Row)
	items := fence["properties"].(domain.Row)["references"].(domain.Row)
	if items["maxItems"] != 3 || !reflect.DeepEqual(fence["required"], []string{"references"}) {
		t.Fatal("bounded complete fence absent", fence)
	}
	version := schemas["RuntimeReferenceSourceVersion"].(domain.Row)
	for _, pair := range [][]string{{"bindingId", "bindingRevision"}, {"legacyBoardItemId", "legacyBoardItemRevision"}} {
		if !reflect.DeepEqual(version["dependentRequired"].(domain.Row)[pair[0]], []string{pair[1]}) {
			t.Fatal("unpaired original identity", pair)
		}
	}
	if version["not"] == nil || !strings.Contains(fence["description"].(string), "first attempt/budget") {
		t.Fatal("atomic first-dispatch fence not described", fence)
	}
}
