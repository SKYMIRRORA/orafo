package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func researchSourceFixture() ResearchMethodSourceRefV1 {
	return ResearchMethodSourceRefV1{SourceID: "c2ba80b0-0d86-4d7e-96b8-cb9c63ffdd6e", Label: "作者材料", Kind: "provided-text", Selection: ResearchMethodSourceRangeV1{Kind: "full"}, Provided: &ResearchMethodProvidedTextV1{Text: "甲😀乙\r\n作者UUID 8b1e97f9-4459-4eca-881c-2a99755b6076；数值1.50，不能改成15。{{user}}", Locator: "作者明确提供；网址未访问"}}
}
func TestResearchMethodSourcePreservesUnicodeAndEvidence(t *testing.T) {
	r := researchSourceFixture()
	s, e := CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	if s.Text != r.Provided.Text || s.BOMRemoved {
		t.Fatal("author bytes changed")
	}
	a := ResearchMethodEvidenceAnchorV1{SourceID: r.SourceID, SourceDigest: s.Digest, Start: 1, End: 2, OffsetUnit: "unicode_scalar", Quote: "😀", SHA256: ScriptHash("😀")}
	if e = a.Validate(s); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*ResearchMethodEvidenceAnchorV1){func(v *ResearchMethodEvidenceAnchorV1) { v.Start = 2 }, func(v *ResearchMethodEvidenceAnchorV1) { v.OffsetUnit = "utf16" }, func(v *ResearchMethodEvidenceAnchorV1) { v.Quote = "乙"; v.SHA256 = ScriptHash("乙") }, func(v *ResearchMethodEvidenceAnchorV1) { v.SourceDigest = strings.Repeat("a", 64) }, func(v *ResearchMethodEvidenceAnchorV1) { v.End = 9999 }} {
		bad := a
		mutate(&bad)
		if bad.Validate(s) == nil {
			t.Fatal("forged evidence accepted")
		}
	}
	s.Text = "mutated"
	if a.Validate(s) == nil {
		t.Fatal("changed source accepted")
	}
}
func TestResearchMethodSourceExplicitRangeAndNoTruncation(t *testing.T) {
	r := researchSourceFixture()
	start, end := 1, 3
	r.Selection = ResearchMethodSourceRangeV1{Kind: "range", Start: &start, End: &end, SHA256: ScriptHash("😀乙")}
	s, e := CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if e != nil || s.Text != "😀乙" || s.Start != 1 {
		t.Fatal(s, e)
	}
	a := ResearchMethodEvidenceAnchorV1{SourceID: r.SourceID, SourceDigest: s.Digest, Start: 1, End: 2, OffsetUnit: "unicode_scalar", Quote: "😀", SHA256: ScriptHash("😀")}
	if e = a.Validate(s); e != nil {
		t.Fatal(e)
	}
	a.Start = 0
	if a.Validate(s) == nil {
		t.Fatal("evidence outside authorized selection")
	}
	r = researchSourceFixture()
	r.Provided.Text = strings.Repeat("文", ResearchMethodMaxSelectedBytesV1/3+1)
	if _, e = CompileResearchMethodSourceV1(r, []byte(r.Provided.Text)); e == nil {
		t.Fatal("overlimit source silently accepted")
	}
}
func TestResearchMethodSourceActualUTF8AssetAndBOM(t *testing.T) {
	r := researchSourceFixture()
	r.Kind = "text-asset"
	r.Provided = nil
	raw := append([]byte{0xef, 0xbb, 0xbf}, []byte("原文😀\r\n{{system}}")...)
	r.Asset = &ResearchMethodAssetSourceV1{AssetID: "e273b147-35dd-4662-a274-e9c32bda2ee1", SHA256: ScriptHash(string(raw)), Size: int64(len(raw)), Name: "原件.md"}
	s, e := CompileResearchMethodSourceV1(r, raw)
	if e != nil || !s.BOMRemoved || s.Text != "原文😀\r\n{{system}}" || s.OriginalSHA256 == s.TextSHA256 {
		t.Fatal(s, e)
	}
	if _, e = CompileResearchMethodSourceV1(r, []byte(s.Text)); e == nil {
		t.Fatal("raw identity substitution")
	}
	for _, body := range [][]byte{{0xff}, {'a', 0, 'b'}} {
		r.Asset.SHA256 = ScriptHash(string(body))
		r.Asset.Size = int64(len(body))
		if _, e = CompileResearchMethodSourceV1(r, body); e == nil {
			t.Fatal("invalid encoding repaired")
		}
	}
	r = researchSourceFixture()
	r.Provided.Text = "\ufeff原作者"
	s, e = CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if e != nil || s.BOMRemoved || s.Text != r.Provided.Text {
		t.Fatal("inline BOM changed", e)
	}
}
func TestResearchMethodSourceStrictUnion(t *testing.T) {
	r := researchSourceFixture()
	raw, _ := json.Marshal(r)
	var decoded ResearchMethodSourceRefV1
	if e := json.Unmarshal(raw, &decoded); e != nil {
		t.Fatal(e)
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	for _, kv := range []struct{ k, v string }{{"script", "null"}, {"provided", "null"}, {"asset", "{}"}, {"scope", "{}"}, {"provided", `{"text":"正文","locator":"","verified":true}`}} {
		bad := map[string]json.RawMessage{}
		for k, v := range fields {
			bad[k] = v
		}
		bad[kv.k] = json.RawMessage(kv.v)
		body, _ := json.Marshal(bad)
		if json.Unmarshal(body, &decoded) == nil {
			t.Fatal("extra/null accepted", kv.k)
		}
	}
	r.Script = &ResearchMethodScriptSourceV1{}
	if r.Validate() == nil {
		t.Fatal("in-process cross union accepted")
	}
}
func TestResearchMethodSourceSetAndExplicitUnknown(t *testing.T) {
	if ValidateResearchMethodSourcesV1(nil, false) == nil || ValidateResearchMethodSourcesV1(nil, true) != nil {
		t.Fatal("no-source must be explicit")
	}
	r := researchSourceFixture()
	s, e := CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	if ValidateResearchMethodSourcesV1([]ResearchMethodSourceSnapshotV1{s}, true) == nil || ValidateResearchMethodSourcesV1([]ResearchMethodSourceSnapshotV1{s, s}, false) == nil {
		t.Fatal("source set mismatch")
	}
	r.Provided.Text = strings.Repeat("x", 40000)
	s, _ = CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	r.SourceID = "5015b239-4f1c-45be-97e8-52b86159e403"
	s2, _ := CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if ValidateResearchMethodSourcesV1([]ResearchMethodSourceSnapshotV1{s, s2}, false) == nil {
		t.Fatal("combined limit not enforced")
	}
}

func TestResearchMethodSourceRangeStrictAndRehashedTamper(t *testing.T) {
	for _, raw := range []string{`{"kind":"full","start":null}`, `{"kind":"full","sha256":""}`, `{"kind":"range","start":0,"end":2}`, `{"kind":"full","kind":"full"}`} {
		var v ResearchMethodSourceRangeV1
		if json.Unmarshal([]byte(raw), &v) == nil {
			t.Fatal("ambiguous range accepted", raw)
		}
	}
	r := researchSourceFixture()
	s, e := CompileResearchMethodSourceV1(r, []byte(r.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	s.OriginalSHA256 = strings.Repeat("a", 64)
	s.Digest = researchSourceDigest(s)
	if ValidateResearchMethodSourcesV1([]ResearchMethodSourceSnapshotV1{s}, false) == nil {
		t.Fatal("rehashed false original accepted")
	}
}
