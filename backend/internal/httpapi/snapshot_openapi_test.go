package httpapi

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

// Check the actual Go JSON representation, so adding a required schema field
// that the serializer omits cannot silently break clients of empty projects.
func TestSnapshotOpenAPIMatchesEmptyOptionalCollections(t *testing.T) {
	decode := func(value any) domain.Row {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var row domain.Row
		if err = json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	api := decode(OpenAPI())
	schema := domain.DecodeRow(domain.DecodeRow(domain.DecodeRow(api["components"])["schemas"])["Snapshot"])
	properties := domain.DecodeRow(schema["properties"])
	empty := decode(domain.Snapshot{})
	required := map[string]bool{}
	for _, value := range schema["required"].([]any) {
		key := value.(string)
		required[key] = true
		if _, exists := empty[key]; !exists {
			t.Errorf("required Snapshot.%s is absent from the actual empty JSON", key)
		}
	}
	if !required["clips"] || !required["project"] {
		t.Fatal("mandatory project and timeline data must remain required")
	}
	// referenceBindings is optional in the schema only for legacy imports. New
	// snapshots deliberately serialize its complete set, including [] when empty,
	// without omitempty; reflection below therefore cannot initialize this field.
	filled := domain.Snapshot{ReferenceBindings: []domain.Row{}}
	if bindings, ok := decode(filled)["referenceBindings"].([]any); !ok || len(bindings) != 0 {
		t.Fatal("new Snapshot.referenceBindings must preserve the explicit empty array")
	}
	value := reflect.ValueOf(&filled).Elem()
	typ := value.Type()
	checked := 0
	for i := 0; i < value.NumField(); i++ {
		tag := strings.Split(typ.Field(i).Tag.Get("json"), ",")
		if len(tag) < 2 || tag[1] != "omitempty" || properties[tag[0]] == nil {
			continue
		}
		key := tag[0]
		if required[key] || empty[key] != nil {
			t.Errorf("optional Snapshot.%s must be absent and not required", key)
		}
		field := value.Field(i)
		if field.Kind() != reflect.Slice {
			t.Fatalf("unexpected optional collection kind: %s", key)
		}
		field.Set(reflect.MakeSlice(field.Type(), 1, 1))
		if domain.DecodeRow(properties[key])["type"] != "array" {
			t.Errorf("present Snapshot.%s must retain its array schema", key)
		}
		checked++
	}
	if checked < 4 {
		t.Fatal("expected all four original optional collection schemas")
	}
	actual := decode(filled)
	for key := range properties {
		if !required[key] && actual[key] == nil {
			t.Errorf("populated optional collection missing from wire: %s", key)
		}
	}
}
