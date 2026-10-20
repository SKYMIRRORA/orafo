package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSeriesOutputFontsRemainSeparateFromFlatOriginalAndOldCanonical(t *testing.T) {
	in, master := seriesPlanFixture(t)
	old, e := CompileSeriesAdaptationInitialPlanV1(ID(), in, master, 1)
	if e != nil {
		t.Fatal(e)
	}
	before, _ := json.Marshal(in)
	if strings.Contains(string(before), "outputFonts") {
		t.Fatal("old input gained a serialized field")
	}
	in.OutputFonts = []SeriesFontProofV1{{FontID: "noto-sans-sc-v1", SHA256: strings.Repeat("f", 64)}}
	updated, e := CompileSeriesAdaptationInitialPlanV1(old.InvocationID, in, master, 1)
	if e != nil {
		t.Fatal(e)
	}
	fonts, e := SeriesPlanFontsV1(updated)
	if e != nil || !reflect.DeepEqual(fonts, in.OutputFonts) || len(updated.Master.Fonts) != 0 || len(updated.TextUnits) != 0 || updated.MasterDigest != old.MasterDigest || updated.Digest == old.Digest {
		t.Fatal("output selection changed the original or failed to bind the plan", fonts, e)
	}
	in.OutputFonts[0].SHA256 = strings.Repeat("e", 64)
	if updated.Input.OutputFonts[0].SHA256 != strings.Repeat("f", 64) {
		t.Fatal("caller changed frozen output font")
	}
}

func TestSeriesOutputFontsRejectConflictingOriginalAndOutputBytes(t *testing.T) {
	p, _ := seriesDesignVariantFixture(t)
	p.Input.OutputFonts = []SeriesFontProofV1{{FontID: p.Master.Fonts[0].FontID, SHA256: strings.Repeat("e", 64)}}
	if _, e := SeriesPlanFontsV1(p); e == nil {
		t.Fatal("accepted two byte versions under one font ID")
	}
	p.Input.OutputFonts[0] = p.Master.Fonts[0]
	fonts, e := SeriesPlanFontsV1(p)
	if e != nil || len(fonts) != 1 {
		t.Fatal(fonts, e)
	}
	p.Input.OutputFonts = append(p.Input.OutputFonts, p.Input.OutputFonts[0])
	if _, e = SeriesPlanFontsV1(p); e == nil {
		t.Fatal("duplicate output font")
	}
}
