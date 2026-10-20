package domain

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func recipeTestRequest() (ProjectRecipeScope, ProjectRecipeRequest, ProjectRecipeSource) {
	r := ProjectRecipeRequest{SchemaVersion: 1, BranchID: ID(), Recipe: ProductCardRecipe().Recipe, Size: "square", AssetID: ID(), Title: "一盏灯\n温暖一角", OutputIDs: ProjectRecipeOutputIDs{ID(), ID(), ID(), ID()}}
	return ProjectRecipeScope{ID(), ID(), r.BranchID, ID(), ID(), 4, 3}, r, ProjectRecipeSource{AssetID: r.AssetID, SHA256: strings.Repeat("a", 64), Size: 1234, MimeType: "image/png", Width: 257, Height: 131, DisplayWidth: 257, DisplayHeight: 131, Orientation: 1}
}
func TestProjectRecipeLocalPreviewGolden(t *testing.T) {
	b, e := os.ReadFile("testdata/project_recipe_layout_v1.json")
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		Items []struct {
			Name, Size, Title, AssetID, ImageLayerID, TitleLayerID string
			Width, Height                                          int
			Design                                                 Row
		}
	}
	if e = json.Unmarshal(b, &f); e != nil {
		t.Fatal(e)
	}
	if len(f.Items) != 42 {
		t.Fatal("fixture coverage changed")
	}
	for _, v := range f.Items {
		t.Run(v.Name, func(t *testing.T) {
			scope, r, source := recipeTestRequest()
			r.Size = v.Size
			r.Title = v.Title
			r.AssetID = v.AssetID
			r.OutputIDs.ImageLayerID = v.ImageLayerID
			r.OutputIDs.TitleLayerID = v.TitleLayerID
			source.AssetID = v.AssetID
			source.Width = v.Width
			source.Height = v.Height
			source.DisplayWidth = v.Width
			source.DisplayHeight = v.Height
			p, e := CompileProjectRecipe(scope, r, source)
			if e != nil {
				t.Fatal(e)
			}
			raw, _ := json.Marshal(p.Design)
			var actual Row
			json.Unmarshal(raw, &actual)
			if !reflect.DeepEqual(actual, v.Design) {
				t.Fatalf("Go/TS layout differs: %s", raw)
			}
			if len(p.Diagnostics) != 0 {
				t.Fatal("unexpected diagnostics")
			}
		})
	}
}
func TestProjectRecipeStrictInputAndFixedIdentity(t *testing.T) {
	scope, r, s := recipeTestRequest()
	for _, test := range []struct {
		Name   string
		Change func(*ProjectRecipeRequest, *ProjectRecipeSource)
	}{
		{"version", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { r.Recipe.Version++ }},
		{"digest", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { r.Recipe.Digest = strings.Repeat("b", 64) }},
		{"aliasUUID", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { r.AssetID = strings.ToUpper(r.AssetID) }},
		{"collision", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) {
			r.OutputIDs.TitleLayerID = r.OutputIDs.ImageLayerID
		}},
		{"format", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { r.Size = "custom" }},
		{"title121", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { r.Title = strings.Repeat("灯", 121) }},
		{"NUL", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { r.Title = "a\x00b" }},
		{"MIME", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { s.MimeType = "image/svg+xml" }},
		{"dimensions", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { s.Width = 0 }},
		{"pixelLimit", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { s.Width = 10000; s.Height = 10000 }},
		{"missingSHA", func(r *ProjectRecipeRequest, s *ProjectRecipeSource) { s.SHA256 = "" }},
	} {
		t.Run(test.Name, func(t *testing.T) {
			rr, ss := r, s
			test.Change(&rr, &ss)
			if _, e := CompileProjectRecipe(scope, rr, ss); e == nil {
				t.Fatal("invalid source accepted")
			}
		})
	}
	b, _ := json.Marshal(r)
	for _, test := range []struct{ Name, Raw string }{{"null", strings.Replace(string(b), `"title":"一盏灯\n温暖一角"`, `"title":null`, 1)}, {"missing", strings.Replace(string(b), `"title":"一盏灯\n温暖一角",`, "", 1)}, {"duplicate", strings.Replace(string(b), `"title":`, `"title":"first","title":`, 1)}, {"escapedSurrogate", strings.Replace(string(b), `一盏灯\n温暖一角`, `\ud800`, 1)}, {"unknown", strings.Replace(string(b), `"schemaVersion":1`, `"schemaVersion":1,"unsafeURL":"https://invalid"`, 1)}, {"invalidUTF8", strings.Replace(string(b), `一盏灯\n温暖一角`, string([]byte{0xff}), 1)}} {
		t.Run(test.Name, func(t *testing.T) {
			var got ProjectRecipeRequest
			if json.Unmarshal([]byte(test.Raw), &got) == nil {
				t.Fatal("malformed JSON accepted")
			}
		})
	}
}
