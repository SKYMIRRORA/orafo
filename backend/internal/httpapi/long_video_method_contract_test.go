package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestLongVideoOpenAPIOriginalRoutesSeparateAuthorReviewAndSchemaClosure(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	paths := doc["paths"].(domain.Row)
	count := 0
	for path := range paths {
		if strings.Contains(path, "/long-video-methods") {
			count++
		}
	}
	if count != 21 {
		t.Fatal("missing dedicated original route", count)
	}
	for _, suffix := range []string{"", "/{invocationID}/summary", "/{invocationID}/records"} {
		entry := paths["/projects/{projectID}/long-video-methods/invocations"+suffix].(domain.Row)
		if entry["get"] == nil || (suffix == "" && entry["post"] == nil) {
			t.Fatal("history replaced original POST or omitted GET", suffix)
		}
	}
	program := schemas["LongVideoProgramCommandV1"].(map[string]any)["properties"].(map[string]any)
	if program["type"].(domain.Row)["const"] != "longVideo.program.apply" {
		t.Fatal("dedicated command contract missing")
	}
	for _, variant := range CommandSchema()["oneOf"].([]domain.Row) {
		if variant["properties"].(domain.Row)["type"].(domain.Row)["const"] == "longVideo.program.apply" {
			t.Fatal("complete method bypass exposed in generic command schema")
		}
	}
	action := schemas["LongVideoMethodActionV1"].(domain.Row)
	variants := action["oneOf"].([]domain.Row)
	if len(variants) != 6 {
		t.Fatal("missing separate author action")
	}
	for _, v := range variants {
		p := v["properties"].(domain.Row)
		kind := p["kind"].(domain.Row)["const"]
		_, draft := p["draft"]
		_, review := p["review"]
		if (kind == "save") != draft || (kind == "review") != review {
			t.Fatal("review is mixed into model/author draft", kind)
		}
	}
	closure := domain.Row{}
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case domain.Row:
			if ref, ok := x["$ref"].(string); ok {
				n := strings.TrimPrefix(ref, "#/components/schemas/")
				if n == ref || schemas[n] == nil {
					t.Fatalf("unresolved schema %s", ref)
				}
				if closure[n] == nil {
					closure[n] = schemas[n]
					visit(schemas[n])
				}
			}
			for _, child := range x {
				visit(child)
			}
		case map[string]any:
			visit(domain.Row(x))
		case []any:
			for _, child := range x {
				visit(child)
			}
		case []domain.Row:
			for _, child := range x {
				visit(child)
			}
		}
	}
	for name, s := range schemas {
		if strings.HasPrefix(name, "LongVideo") || name == "CreateLongVideoMethodInvocationV1" {
			closure[name] = s
			visit(s)
		}
	}
	if len(closure) < 25 {
		t.Fatal("typed closure incomplete", len(closure))
	}
	if dir := os.Getenv("ORAFO_LONG_VIDEO_WIRE"); dir != "" {
		dir = filepath.Join(dir, t.Name())
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, v := range map[string]any{"openapi": doc, "schemas": closure} {
			raw, e := json.MarshalIndent(v, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, name+".json"), raw, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}
