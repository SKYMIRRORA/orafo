package httpapi

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestGraphicFontProfilesOpenAPIKeepsBothExplicitVersions(t *testing.T) {
	raw, e := json.Marshal(OpenAPI())
	if e != nil {
		t.Fatal(e)
	}
	var api domain.Row
	if e = json.Unmarshal(raw, &api); e != nil {
		t.Fatal(e)
	}
	row := domain.DecodeRow
	schemas := row(row(api["components"])["schemas"])
	canvas := row(row(schemas["GraphicCanvasProfileV6"])["properties"])
	if row(canvas["schemaVersion"])["const"] != float64(1) || !reflect.DeepEqual(row(canvas["rendererVersion"])["enum"], []any{"orafo-graphic-canvas-v1", "orafo-graphic-canvas-v2"}) {
		t.Fatal("font versions are not exact", canvas)
	}
	profile := row(row(schemas["RenderExecutionProfileV6"])["properties"])
	if row(profile["graphicCanvas"])["$ref"] != "#/components/schemas/GraphicCanvasProfileV6" {
		t.Fatal("actual V6 Canvas profile is not wired")
	}
	for _, version := range []string{"V3", "V4", "V5"} {
		if row(row(schemas["RenderExecutionProfile"+version])["properties"])["graphicCanvas"] != nil {
			t.Fatal("old profile changed", version)
		}
	}
}
