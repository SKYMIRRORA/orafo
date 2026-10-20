package httpapi

import (
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestRuntimeImageCapabilityInputAndServerOwnedPlanOpenAPI(t *testing.T) {
	_, schemas := runtimeCoreTestDocument()
	in := schemas["RuntimeCreateRun"].(domain.Row)["properties"].(domain.Row)
	selection := in["imageCapabilityId"].(domain.Row)
	if selection["type"] != "string" || !reflect.DeepEqual(selection["enum"], []string{"image.generate", "image.multireference"}) {
		t.Fatal("selector must reject null/empty/unknown values", selection)
	}
	for _, name := range []string{"imageReferencePlan", "imageCapabilityConfigurationId", "imageCapabilityModel"} {
		if in[name] != nil {
			t.Fatal("caller may inject server-owned route", name)
		}
		out := schemas["RuntimeRun"].(domain.Row)["properties"].(domain.Row)[name].(domain.Row)
		if out["readOnly"] != true {
			t.Fatal("frozen route must be output only", name)
		}
	}
}
