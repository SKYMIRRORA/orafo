package httpapi

import (
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// The managed desk and ordinary media catalog are different DTOs.
// Catalog keeps required wait + recordedOn; desk may project optional wait
// (omitempty) for operator-facing timing notes, but never recordedOn.
func TestRuntimeModelProjectionMatchesRealDTO(t *testing.T) {
	schemas := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	for name, value := range map[string]any{"RuntimeCatalogModel": gateway.CatalogModel{}, "RuntimeManagedModel": gateway.ManagedModel{}} {
		t.Run(name, func(t *testing.T) {
			props := schemas[name].(domain.Row)["properties"].(domain.Row)
			typ := reflect.TypeOf(value)
			fields := map[string]bool{}
			for i := 0; i < typ.NumField(); i++ {
				field := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
				if field == "" || field == "-" {
					continue
				}
				fields[field] = true
				if props[field] == nil {
					t.Errorf("real DTO field absent from public schema: %s", field)
				}
			}
			for field := range props {
				if !fields[field] {
					t.Errorf("schema invents a field absent from real DTO: %s", field)
				}
			}
		})
	}
}

func TestRuntimeModelBillingSchemaIsOptionalPreDispatchTracks(t *testing.T) {
	schemas := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	for _, name := range []string{"RuntimeCatalogModel", "RuntimeManagedModel"} {
		schema := schemas[name].(domain.Row)
		props := schema["properties"].(domain.Row)
		if props["billingModes"].(domain.Row)["maxItems"] != 2 || props["billingModes"].(domain.Row)["uniqueItems"] != true {
			t.Fatal(name, "must bound unique configured pre-dispatch tracks")
		}
		want := []string{"subscription", "paygo"}
		if !reflect.DeepEqual(props["billingModes"].(domain.Row)["items"].(domain.Row)["enum"], want) || !reflect.DeepEqual(props["activeBilling"].(domain.Row)["enum"], want) {
			t.Fatal(name, "unknown billing classification")
		}
		for _, required := range schema["required"].([]string) {
			if required == "billingModes" || required == "activeBilling" {
				t.Fatal(name, "classification cannot be required")
			}
		}
	}
}
