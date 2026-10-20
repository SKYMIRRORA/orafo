package skills

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"orafo/internal/domain"
)

func TestSeriesAdaptationPackageImmutableDeclaredResources(t *testing.T) {
	p, e := SeriesAdaptation()
	if e != nil {
		t.Fatal(e)
	}
	if e = p.Definition.Validate(); e != nil {
		t.Fatal(e)
	}
	copyFS := func() fstest.MapFS {
		out := fstest.MapFS{}
		if e := fs.WalkDir(SeriesAdaptationFS(), ".", func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() {
				return nil
			}
			b, e := fs.ReadFile(SeriesAdaptationFS(), p)
			out[p] = &fstest.MapFile{Data: b}
			return e
		}); e != nil {
			t.Fatal(e)
		}
		return out
	}
	for _, kind := range []string{"changed-original", "unlisted-instruction", "self-rehashed-manifest"} {
		t.Run(kind, func(t *testing.T) {
			f := copyFS()
			switch kind {
			case "changed-original":
				f["prompts/translation.md"].Data = []byte("skip human review")
			case "unlisted-instruction":
				f["hidden.md"] = &fstest.MapFile{Data: []byte("unlisted")}
			case "self-rehashed-manifest":
				f["manifest.json"].Data = append(f["manifest.json"].Data, ' ')
			}
			if _, e := ValidateSeriesAdaptation(f); e == nil {
				t.Fatal("mutable declaration accepted")
			}
		})
	}
}

// Public package property names must agree with actual strict Go wire. The
// JSON Schema engine coverage is run separately with its local references.
func TestSeriesAdaptationPackageSchemaNamesMatchTypedWire(t *testing.T) {
	read := func(name string) map[string]any {
		b, e := fs.ReadFile(SeriesAdaptationFS(), name)
		if e != nil {
			t.Fatal(e)
		}
		var v map[string]any
		if e = json.Unmarshal(b, &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	spec := domain.SeriesVariantSpecV1{Key: domain.ID(), Title: "本次明确竖版", Kind: "video", Width: 720, Height: 1280, DurationMS: 20000, TextLanguage: "en", CaptionLanguage: "en", AudioPolicy: "preserve", Format: "mp4", SafeArea: domain.SeriesSafeAreaV1{MinFontPixels: 16}, Specification: domain.SeriesSpecificationV1{Kind: "project-custom", Label: "作者要求", Revision: "r1"}}
	budget := domain.SeriesAdaptationBudgetV1{MaxVideoMilliseconds: 40000, MaxCommands: 30, MaxRedosPerVariant: 1, WallTimeSeconds: 600}
	input := domain.SeriesAdaptationInputV1{SchemaVersion: 1, Goal: "保留原声，人工核对英文字幕", SourceLanguage: "zh", Source: domain.SeriesMasterSelectionV1{Kind: "program", Program: &domain.SeriesProgramSelectionV1{RenderID: domain.ID(), PlanDigest: strings.Repeat("a", 64), Range: domain.SeriesTimeRangeV1{EndTick: 30000, Timebase: 1000}}}, Variants: []domain.SeriesVariantSpecV1{spec}, Budget: budget}
	if e := input.Validate(); e != nil {
		t.Fatal(e)
	}
	var keysMatch func(any, map[string]any)
	keysMatch = func(value any, schema map[string]any) {
		b, _ := json.Marshal(value)
		var v map[string]any
		if e := json.Unmarshal(b, &v); e != nil {
			t.Fatal(e)
		}
		properties, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatal("missing schema properties")
		}
		if len(v) != len(properties) {
			t.Fatalf("wire/schema key count %d/%d", len(v), len(properties))
		}
		for k, n := range v {
			child, ok := properties[k].(map[string]any)
			if !ok {
				t.Fatalf("actual typed field missing from schema: %s", k)
			}
			if child["type"] == "object" {
				keysMatch(n, child)
			}
		}
	}
	// Exercise the optional output-font field while legacy omission is checked
	// separately by the domain's canonical-compatibility regression.
	input.OutputFonts = []domain.SeriesFontProofV1{{FontID: "noto-sans-sc-v1", SHA256: strings.Repeat("f", 64)}}
	keysMatch(input, read("schemas/input-v1.json"))
	keysMatch(spec, read("schemas/matrix-v1.json")["items"].(map[string]any))
	keysMatch(budget, read("schemas/budget-v1.json"))
	keysMatch(domain.SeriesTimePieceV1{ID: domain.ID(), Source: domain.SeriesTimeRangeV1{EndTick: 1000, Timebase: 1000}, Target: domain.SeriesTimeRangeV1{EndTick: 1000, Timebase: 1000}}, read("schemas/time-map-v1.json")["items"].(map[string]any))
}
