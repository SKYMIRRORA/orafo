package domain

import "testing"

func TestDetailFieldDimensionsAndUnknownDoNotInventFacts(t *testing.T) {
	b := DetailBody{SchemaVersion: 1, Name: "雨天", SourceNature: "creative", SourceNote: "人工设定", Fields: map[string]DetailValue{"clothing": {"蓝外套", "known"}, "material": {"棉布", "known"}, "props": {"", "unknown"}}}
	if e := ValidateDetailBody("character", "costume", b); e != nil {
		t.Fatal(e)
	}
	if e := ValidateDetailBody("product", "costume", b); e == nil {
		t.Fatal("product accepted costume")
	}
	b.Fields["props"] = DetailValue{"背包", "unknown"}
	if e := ValidateDetailBody("character", "costume", b); e == nil {
		t.Fatal("unknown retained inferred value")
	}
	b.Fields["props"] = DetailValue{"", "none"}
	if e := ValidateDetailBody("character", "costume", b); e != nil {
		t.Fatal(e)
	}
	b.Fields["weather"] = DetailValue{"晴", "known"}
	if e := ValidateDetailBody("character", "costume", b); e == nil {
		t.Fatal("unregistered field accepted")
	}
}
func TestDetailHashPinsBytesAndKeepsLocalIDRemappingSeparate(t *testing.T) {
	b := DetailBody{SchemaVersion: 1, Name: "表情", SourceTakeID: ID(), Fields: map[string]DetailValue{"description": {"微笑", "known"}}}
	a := Row{"sha256": "fixed-bytes", "mimeType": "image/png", "size": 3}
	h := DetailContentHash("expression", b, a)
	b.SourceTakeID = ID()
	if h != DetailContentHash("expression", b, a) {
		t.Fatal("local remapping changed semantic content")
	}
	a["sha256"] = "changed-bytes"
	if h == DetailContentHash("expression", b, a) {
		t.Fatal("source change escaped hash")
	}
}
