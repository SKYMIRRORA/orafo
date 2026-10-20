package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSeriesTranslationActualOutputHasStableUnconfirmedCompleteSourceMapping(t *testing.T) {
	a, b := ID(), ID()
	source := []SeriesTextUnitV1{{ID: a, Revision: 2, Text: "星灯小店", TextSHA256: ScriptHash("星灯小店")}, {ID: b, Revision: 3, Text: "明早开门。", TextSHA256: ScriptHash("明早开门。")}}
	raw := []byte(`{"schemaVersion":1,"segments":[{"sourceIds":["` + a + `","` + b + `"],"texts":["星灯小店 opens tomorrow morning.","Welcome."]}]}`)
	op, variant := ID(), ID()
	rules := []SeriesLiteralProtectionV1{{ID: ID(), SourceUnitID: a, Literal: "星灯小店"}}
	p, e := CompileSeriesTranslationProposalV1(op, variant, strings.Repeat("a", 64), source, rules, raw)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.TargetText) != 2 || len(p.Alignment[0].Target) != 2 || len(p.Alignment[0].Source) != 2 || p.Alignment[0].MeaningConfirmed || p.OutputSHA256 != ScriptHash(string(raw)) {
		t.Fatal(p)
	}
	q, e := CompileSeriesTranslationProposalV1(op, variant, strings.Repeat("a", 64), source, rules, raw)
	if e != nil || !reflect.DeepEqual(p, q) {
		t.Fatal("unstable original proposal", e)
	}
	check, e := CheckSeriesAlignmentV1(source, p.TargetText, p.Alignment)
	if e != nil || check.Ready || len(check.NeedsReview) != 1 {
		t.Fatal("model asserted human approval", e)
	}
	for _, broken := range []string{
		strings.Replace(string(raw), `"`+b+`"`, `"`+a+`"`, 1),
		strings.Replace(string(raw), `"`+a+`","`+b+`"`, `"`+b+`","`+a+`"`, 1),
		strings.Replace(string(raw), `,"`+b+`"`, "", 1),
		strings.Replace(string(raw), `"texts":`, `"meaningConfirmed":true,"texts":`, 1),
		strings.Replace(string(raw), "星灯小店 opens", "Different shop opens", 1),
		string(raw[:len(raw)-1]),
	} {
		if _, e = CompileSeriesTranslationProposalV1(op, variant, strings.Repeat("a", 64), source, rules, []byte(broken)); e == nil {
			t.Fatal("accepted malformed or altered source", broken)
		}
	}
	var decoded map[string]any
	if e = json.Unmarshal(raw, &decoded); e != nil {
		t.Fatal(e)
	}
}
