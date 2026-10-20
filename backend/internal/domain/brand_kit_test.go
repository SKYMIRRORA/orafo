package domain

import (
	"testing"
)

func TestBrandSVGInertOriginalLimits(t *testing.T) {
	good := `<svg xmlns="http://www.w3.org/2000/svg" width="12" height="8"><defs><path id="mark" d="M0 0h4v4z"/></defs><use href="#mark" fill="url(#ink)"/></svg>`
	if e := ValidateBrandSVG([]byte(good)); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{good + good, `<!DOCTYPE svg SYSTEM "https://example.org/test"><svg xmlns="http://www.w3.org/2000/svg"/>`, `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://example.org/image"/></svg>`, `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`, `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="url(#ink) url(https://example.org/x)"/></svg>`, `<svg xmlns="http://www.w3.org/2000/svg"><style>foo</style></svg>`, good + "other"} {
		if ValidateBrandSVG([]byte(v)) == nil {
			t.Fatal("accepted unsupported SVG", v)
		}
	}
}
func TestBrandGeometryBackgroundAndForeground(t *testing.T) {
	a := BrandAssetRef{Width: 120, Height: 40}
	logo := BrandLogo{MinimumWidth: 60, ClearSpace: BrandClearSpace{Top: 2500, Right: 2500, Bottom: 2500, Left: 2500}}
	layer := Row{"id": "logo", "type": "image", "x": 30, "y": 30, "width": 120, "height": 40, "rotation": 0, "opacity": 1}
	background := Row{"id": "background", "type": "image", "x": 0, "y": 0, "width": 300, "height": 160, "rotation": 0, "opacity": 1}
	board := Row{"width": 300, "height": 160, "elements": []any{background, layer}}
	if e := BrandGeometry(logo, a, layer, board); e != nil {
		t.Fatal(e)
	}
	board["elements"] = []any{layer, background}
	if BrandGeometry(logo, a, layer, board) == nil {
		t.Fatal("above logo full-frame layer treated as background")
	}
	background["width"] = 200
	board["elements"] = []any{background, layer}
	if BrandGeometry(logo, a, layer, board) == nil {
		t.Fatal("partial image ignored")
	}
	board["elements"] = []any{layer}
	layer["width"] = 40
	if BrandGeometry(logo, a, layer, board) == nil {
		t.Fatal("minimum/aspect ignored")
	}
	layer["width"] = 120
	layer["x"] = false
	if BrandGeometry(logo, a, layer, board) == nil {
		t.Fatal("boolean position accepted")
	}
}
