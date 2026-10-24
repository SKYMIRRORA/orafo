package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func TestPropSnapshotEmptyBindingSetIsExplicit(t *testing.T) {
	raw, err := json.Marshal(domain.Snapshot{ReferenceBindings: []domain.Row{}})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || string(fields["referenceBindings"]) != "[]" {
		t.Fatal("new empty snapshot would be mistaken for a legacy missing collection", string(raw))
	}
}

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
	target := schemas["RuntimeShotReferenceTargetFence"].(domain.Row)
	if !reflect.DeepEqual(target["required"], []string{"entityId", "entityRevision", "propBindings"}) || target["properties"].(domain.Row)["propBindings"].(domain.Row)["maxItems"] != 3 {
		t.Fatal("complete bounded target binding set absent", target)
	}
	reuse := CommandPayloadSchemas()["take.reuse"]
	if reuse["additionalProperties"] != false || !reflect.DeepEqual(reuse["required"], []string{"id", "entityId", "sourceEntityId", "sourceTakeId", "assetId", "sha256"}) {
		t.Fatal("same-original candidate command not discoverable", reuse)
	}
}
