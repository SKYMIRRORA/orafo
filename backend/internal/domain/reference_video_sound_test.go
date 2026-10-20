package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReferenceVideoSoundRangeExactAndUnsupported(t *testing.T) {
	r := ReferenceVideoRangeV1{TimeBase: RenderRational{Numerator: 1, Denominator: 30000}, StartPTS: 1001, EndPTS: 60061}
	v, e := ReferenceVideoSoundRange(r, 0, 1)
	if e != nil || v.StartTick != 34 || v.EndTick != 2002 || v.Timebase != 1000 {
		t.Fatal(v, e)
	}
	for _, a := range [][2]int64{{0, 0}, {0, 2}, {1001, 1}} {
		if _, e := ReferenceVideoSoundRange(r, a[0], int(a[1])); e == nil {
			t.Fatal("unsupported mapping guessed", a)
		}
	}
}
func TestReferenceVideoSoundStrictInputs(t *testing.T) {
	v := ReferenceVideoSoundRequestV1{SchemaVersion: 1, CommandID: ID(), BranchID: ID(), ExpectedReviewRevision: 1, ExpectedReviewDigest: strings.Repeat("a", 64), Kind: "start", Start: &ReferenceVideoSoundStartV1{Language: "", Granularity: "sentence"}, Reason: "作者明确送录 <>&"}
	raw, _ := json.Marshal(v)
	var got ReferenceVideoSoundRequestV1
	if e := json.Unmarshal(raw, &got); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{strings.Replace(string(raw), `"language":""`, `"language":"","provider":"fake"`, 1), strings.Replace(string(raw), `"language":""`, `"language":null`, 1), strings.Replace(string(raw), `"language":""`, `"language":"","language":"zh"`, 1), strings.Replace(string(raw), `"granularity":"sentence"`, `"granularity":"frame"`, 1)} {
		if json.Unmarshal([]byte(bad), &got) == nil {
			t.Fatal("bad accepted", bad)
		}
	}
}
