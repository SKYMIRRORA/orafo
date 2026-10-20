package domain

import (
	"encoding/json"
	"testing"
)

func TestCreativeDocumentSchemaRejectsUnsafeParameterTypes(t *testing.T) {
	valid := Row{"width": 1080, "height": 1080, "elements": []any{map[string]any{"id": "text-layer", "type": "text", "x": 0, "y": 0, "width": 600, "height": 200, "fontWeight": 700, "letterSpacing": 2, "lineHeight": 1.4, "opacity": 1, "hidden": false}}}
	if e := ValidateEntityProperties("design", valid); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []Row{
		{"width": 1080, "height": 1080, "elements": []any{map[string]any{"id": "e", "type": "rect", "x": 0, "y": 0, "width": 100, "height": 100, "opacity": "0.5"}}},
		{"width": 1080, "height": 1080, "elements": []any{map[string]any{"id": "e", "type": "text", "x": 0, "y": 0, "width": 100, "height": 100, "lineHeight": 8}}},
		{"width": 1080, "height": 1080, "elements": []any{map[string]any{"id": "e", "type": "text", "x": 0, "y": 0, "width": 100, "height": 100, "hidden": "false"}}},
		{"width": 1080, "height": 1080, "elements": []any{map[string]any{"id": "e", "type": "image", "x": 0, "y": 0, "width": 100, "height": 100, "url": "https://example.invalid/image.png"}}},
	} {
		if e := ValidateEntityProperties("design", bad); e == nil {
			t.Fatalf("invalid layer accepted: %+v", bad)
		}
	}
}
func TestImageRecipeVersionedPixelSchema(t *testing.T) {
	asset, take := ID(), ID()
	recipe := map[string]any{"schemaVersion": 1, "sourceAssetId": asset, "sourceTakeId": take, "sourceRevision": 1, "crop": map[string]any{"x": 0, "y": 0, "width": 100, "height": 80}, "flipX": true, "flipY": false, "contrast": 1.2, "saturation": 0.8, "mask": map[string]any{"coordinateSpace": "source-pixels", "sourceAssetId": asset, "sourceTakeId": take, "width": 100, "height": 80, "strokes": []any{map[string]any{"mode": "paint", "radius": 4, "points": []any{map[string]any{"x": 0, "y": 0}}}}}}
	if e := ValidateEntityProperties("image", Row{"editRecipe": recipe}); e != nil {
		t.Fatal(e)
	}
	for key, value := range map[string]any{"contrast": 4, "flipY": 1, "sourceRevision": 1.5, "saturation": "1"} {
		before := recipe[key]
		recipe[key] = value
		if e := ValidateEntityProperties("image", Row{"editRecipe": recipe}); e == nil {
			t.Fatalf("invalid %s accepted", key)
		}
		recipe[key] = before
	}
	mask := recipe["mask"].(map[string]any)
	mask["coordinateSpace"] = "screen"
	if e := ValidateEntityProperties("image", Row{"editRecipe": recipe}); e == nil {
		t.Fatal("screen-space mask accepted")
	}
}

func TestDesignTextAlign(t *testing.T) {
	layer := func(align any) Row {
		el := map[string]any{"id": "text-layer", "type": "text", "x": 0, "y": 0, "width": 600, "height": 200, "text": "标题"}
		if align != nil {
			el["textAlign"] = align
		}
		return Row{"width": 1080, "height": 1080, "elements": []any{el}}
	}
	for _, align := range []string{"left", "center", "right"} {
		if e := ValidateEntityProperties("design", layer(align)); e != nil {
			t.Fatalf("%s rejected: %v", align, e)
		}
	}
	if e := ValidateEntityProperties("design", layer(nil)); e != nil {
		t.Fatal(e)
	}
	for _, align := range []any{"justify", "middle", "", "CENTER", 1, false} {
		if e := ValidateEntityProperties("design", layer(align)); e == nil {
			t.Fatalf("accepted %#v", align)
		}
	}

	document := func(align string) []byte {
		return []byte(`{"width":1080,"height":1080,"background":"#141414","elements":[{"id":"t","type":"text","x":0,"y":0,"width":100,"height":40,"opacity":1,"rotation":0,"text":"标题","textAlign":"` + align + `"}]}`)
	}
	var doc DesignDocumentV1
	if e := json.Unmarshal(document("center"), &doc); e != nil {
		t.Fatal(e)
	}
	if doc.Elements[0].TextAlign == nil || *doc.Elements[0].TextAlign != "center" {
		t.Fatalf("textAlign = %#v", doc.Elements[0].TextAlign)
	}
	if e := json.Unmarshal(document("justify"), &doc); e == nil {
		t.Fatal("justify accepted")
	}
	var plain DesignDocumentV1
	if e := json.Unmarshal([]byte(`{"width":1080,"height":1080,"background":"#141414","elements":[{"id":"t","type":"text","x":0,"y":0,"width":100,"height":40,"opacity":1,"rotation":0,"text":"标题"}]}`), &plain); e != nil || plain.Elements[0].TextAlign != nil {
		t.Fatalf("missing textAlign changed the document: %v %#v", e, plain.Elements[0].TextAlign)
	}

	raw := []byte(`{"id":"t","type":"text","x":0,"y":0,"width":10,"height":10,"opacity":1,"rotation":0,"textAlign":"center"}`)
	var series SeriesDesignLayerV1
	if json.Unmarshal(raw, &series) == nil {
		t.Fatal("series accepted textAlign")
	}
	var comic ComicLayerV1
	if json.Unmarshal(raw, &comic) == nil {
		t.Fatal("comic accepted textAlign")
	}
	var product ProductVisualDesignLayerV1
	if json.Unmarshal(raw, &product) == nil {
		t.Fatal("product visual accepted textAlign")
	}
}

func TestDesignLayoutsStayIndependent(t *testing.T) {
	text := func(words string) map[string]any {
		return map[string]any{"id": "title", "type": "text", "x": 86.4, "y": 86.4, "width": 900, "height": 160, "text": words, "fontSize": 72, "color": "#f5f5f5", "textAlign": "center"}
	}
	props := Row{
		"width": 1080, "height": 1080, "background": "#141414",
		"elements": []any{text("方版")},
		"layouts": map[string]any{
			"9:16": map[string]any{
				"width": 1080, "height": 1920, "background": "#141414",
				"elements": []any{text("竖版")},
			},
		},
	}
	if e := ValidateEntityProperties("design", props); e != nil {
		t.Fatal(e)
	}
	props["elements"].([]any)[0].(map[string]any)["text"] = "改过"
	if e := ValidateEntityProperties("design", props); e != nil {
		t.Fatal(e)
	}
	nested := props["layouts"].(map[string]any)["9:16"].(map[string]any)["elements"].([]any)[0].(map[string]any)["text"]
	if nested != "竖版" || props["elements"].([]any)[0].(map[string]any)["text"] != "改过" {
		t.Fatalf("ratios collided: active %#v nested %#v", props["elements"], nested)
	}
	if e := ValidateEntityProperties("design", Row{"width": 1080, "height": 1080, "durationSeconds": 4}); e == nil {
		t.Fatal("design accepted durationSeconds")
	}
	if e := ValidateEntityProperties("design", Row{"width": 1080, "height": 1080, "movement": "固定镜头"}); e == nil {
		t.Fatal("design accepted movement")
	}
	if e := ValidateEntityProperties("shot", Row{"durationSeconds": 4, "layouts": map[string]any{}}); e == nil {
		t.Fatal("shot accepted layouts")
	}
	seriesRaw := []byte(`{"width":640,"height":480,"background":"#ffffff","elements":[{"id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1","type":"text","x":20,"y":20,"width":560,"height":160,"opacity":1,"rotation":0,"text":"原文","fontFamily":"noto-sans-sc-v1","fontSize":32,"fontWeight":400,"lineHeight":1.3,"color":"#111111"}],"layouts":{}}`)
	var series SeriesDesignDocumentV1
	if json.Unmarshal(seriesRaw, &series) == nil {
		t.Fatal("series accepted layouts")
	}
	var comic ComicLayerV1
	if json.Unmarshal([]byte(`{"id":"t","type":"text","x":0,"y":0,"width":10,"height":10,"opacity":1,"rotation":0,"layouts":{}}`), &comic) == nil {
		t.Fatal("comic accepted layouts")
	}
	var visual ProductVisualDesignPropertiesV1
	if json.Unmarshal([]byte(`{"width":1080,"height":1080,"background":"#ffffff","elements":[],"layouts":{}}`), &visual) == nil {
		t.Fatal("product visual accepted layouts")
	}
	var graphic DesignDocumentV1
	if json.Unmarshal([]byte(`{"width":1080,"height":1080,"background":"#141414","elements":[{"id":"t","type":"text","x":0,"y":0,"width":100,"height":40,"opacity":1,"rotation":0,"text":"标题"}],"layouts":{}}`), &graphic) == nil {
		t.Fatal("graphic document accepted layouts")
	}
}
