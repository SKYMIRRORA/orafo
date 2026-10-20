package domain

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestRenderSnapshotCanonicalTypedCoverageAndOrdering(t *testing.T) {
	s := Snapshot{Scripts: []Row{{"coverageStates": []ScriptCoverageState{{RequirementID: "requirement", Planning: "unplanned", Material: "none", Review: "unconfirmed", SourceCurrent: true, BrokenLinks: 0}}}}}
	b, e := json.Marshal(s)
	if e != nil {
		t.Fatal(e)
	}
	round, e := DecodeRenderSnapshot(b)
	if e != nil {
		t.Fatal(e)
	}
	if RenderDigest(s) == RenderDigest(round) {
		t.Fatal("fixture must reproduce original struct/map ordering defect")
	}
	want, e := RenderSnapshotDigest(s)
	if e != nil || !ValidSHA256(want) {
		t.Fatal(want, e)
	}
	got, e := RenderSnapshotDigest(round)
	if e != nil || want != got {
		t.Fatalf("typed/map identity differs: %s %s %v", want, got, e)
	}
	for _, changed := range []Snapshot{
		{Scripts: []Row{{"coverageStates": []ScriptCoverageState{{RequirementID: "requirement", Planning: "linked", Material: "none", Review: "unconfirmed", SourceCurrent: true}}}}},
		{Scripts: []Row{{"coverageStates": nil}}},
		{Scripts: []Row{{"coverageStates": []any{}}}},
	} {
		d, e := RenderSnapshotDigest(changed)
		if e != nil || d == want {
			t.Fatal("content/null/empty change ignored", e)
		}
	}
	a := Snapshot{Clips: []Row{{"id": "a"}, {"id": "b"}}}
	bSnap := Snapshot{Clips: []Row{{"id": "b"}, {"id": "a"}}}
	ad, _ := RenderSnapshotDigest(a)
	bd, _ := RenderSnapshotDigest(bSnap)
	if ad == bd {
		t.Fatal("array order was erased")
	}
	nullDigest, _ := RenderSnapshotDigest(Snapshot{Scripts: []Row{{"coverageStates": nil}}})
	emptyDigest, _ := RenderSnapshotDigest(Snapshot{Scripts: []Row{{"coverageStates": []any{}}}})
	if nullDigest == emptyDigest {
		t.Fatal("nested null and empty array were merged")
	}
	if want == RenderDigest(s) || want == RenderDigest(round) {
		t.Fatal("old snapshot digest silently reused")
	}
}

func TestRenderSnapshotCanonicalExactNumbers(t *testing.T) {
	digest := func(v any) string {
		t.Helper()
		s, e := RenderSnapshotDigest(Snapshot{Brief: Row{"exact": v}})
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	for _, values := range [][]any{
		{int64(9007199254740993), json.Number("9007199254740993"), json.Number("9007199254740993.000"), json.Number("900719925474099300e-2")},
		{json.Number("1"), json.Number("1.000"), json.Number("1e0"), json.Number("0.01E+2"), float64(1)},
		{json.Number("-0.000"), json.Number("0"), math.Copysign(0, -1), json.Number("0e99999999999999999999")},
		{json.Number("-123.45000"), json.Number("-12345e-2")},
	} {
		want := digest(values[0])
		for _, v := range values[1:] {
			if digest(v) != want {
				t.Fatalf("equivalent number differs: %v", v)
			}
		}
	}
	if digest(json.Number("9007199254740993")) == digest(json.Number("9007199254740992")) {
		t.Fatal("integer precision lost")
	}
	if digest(json.Number("1.00000000000000000001")) == digest(json.Number("1")) {
		t.Fatal("decimal precision lost")
	}
	// A huge exponent is never expanded into a huge decimal allocation.
	if !ValidSHA256(digest(json.Number("1e99999999999999999999"))) {
		t.Fatal("bounded coefficient/exponent encoding failed")
	}
	s, e := DecodeRenderSnapshot([]byte(`{"brief":{"exact":9007199254740993}}`))
	if e != nil {
		t.Fatal(e)
	}
	if v, ok := s.Brief["exact"].(json.Number); !ok || string(v) != "9007199254740993" {
		t.Fatal("decode rounded integer")
	}
}

func TestRenderSnapshotCanonicalErrorsCannotReturnAcceptedEmptyHash(t *testing.T) {
	for _, value := range []any{math.NaN(), math.Inf(1), make(chan int), json.RawMessage(`{"broken":`), json.Number("01")} {
		got, e := RenderSnapshotDigest(Snapshot{Brief: Row{"value": value}})
		if e == nil || got != "" {
			t.Fatalf("invalid input hashed: %T %q %v", value, got, e)
		}
	}
	for _, raw := range []string{`{`, `null`, `[]`, `{} {}`, `{"project":{"revision":1.2}}`} {
		if _, e := DecodeRenderSnapshot([]byte(raw)); e == nil {
			t.Fatalf("malformed snapshot accepted: %s", raw)
		}
	}
	if !strings.HasPrefix(RenderSnapshotDigestVersion, "orafo-render-snapshot-json-") {
		t.Fatal("missing dedicated digest version")
	}
}
