package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestResearchMethodRefreshSourceLimitsAndStrictRequest(t *testing.T) {
	p, r := researchActionFixture(t)
	in := ResearchMethodRefreshRequestV1{Action: r.Action, Kind: "sources.rebase", Sources: &ResearchMethodSourceRebaseV1{Sources: []ResearchMethodSourceRefV1{}, NoSources: true}, Confirmed: true, Reason: "明确移除资料，不能继续宣称论断已有来源"}
	next, e := CompileResearchMethodSourceRebaseV1(p, in, []ResearchMethodSourceSnapshotV1{})
	if e != nil {
		t.Fatal(e)
	}
	a, b := p.Input, next.Input
	a.Sources = nil
	b.Sources = nil
	a.NoSources = false
	b.NoSources = false
	if !reflect.DeepEqual(a, b) || next.SourcesDigest == p.SourcesDigest {
		t.Fatal("source update enlarged author limits")
	}
	raw, _ := json.Marshal(in)
	for _, bad := range []string{strings.Replace(string(raw), `"confirmed":true`, `"confirmed":false`, 1), strings.Replace(string(raw), `"sources":{`, `"text":null,"sources":{`, 1), strings.Replace(string(raw), `"noSources":true`, `"noSources":true,"maxLocalOperations":10000`, 1), strings.Replace(string(raw), `"reason":`, `"actorId":"`+ID()+`","reason":`, 1)} {
		var req ResearchMethodRefreshRequestV1
		if json.Unmarshal([]byte(bad), &req) == nil {
			t.Fatal("admitted authority/null/limit injection", bad)
		}
	}
}
func TestResearchMethodRefreshImportExactUnicodeDoesNotApproveOrTruncate(t *testing.T) {
	p, w, tr := researchTranslationEditFixture(t)
	var pin ResearchMethodTextPinV1
	raw, _ := json.Marshal(w.Draft.Text)
	_ = json.Unmarshal(raw, &pin)
	pin.Revision++
	pin.Document.Blocks[0].ContentRevision++
	pin.Document.Blocks[0].Text += " 外部😀改稿保留作者UUID 8b128140-f789-4f13-b5f1-b2c27da6eb90 和1.50。"
	pin.SHA256 = ResearchMethodDocumentSHA256V1(pin.Document)
	in := ResearchMethodRefreshRequestV1{Action: tr.Action, Kind: "text.import", Text: &ResearchMethodTextImportV1{Kind: "article", ScriptID: pin.ScriptID, Revision: pin.Revision, SHA256: pin.SHA256, Sections: w.Draft.Sections}, Confirmed: true, Reason: "明确导入实际修订并重新核对"}
	before, _ := json.Marshal(w)
	out, e := CompileResearchMethodTextImportV1(p, w, in, pin)
	if e != nil {
		t.Fatal(e)
	}
	after, _ := json.Marshal(w)
	if string(before) != string(after) || !reflect.DeepEqual(out.Draft.Text, pin) || out.DraftReview != nil || len(out.TranslationReviews) != 0 || len(out.Draft.Claims) != 0 || !reflect.DeepEqual(out.Claims, w.Claims) || !reflect.DeepEqual(out.OutlineReview, w.OutlineReview) {
		t.Fatal("source changed or import inherited review")
	}
	in.Text.Sections = []ResearchMethodSectionBlocksV1{{SectionID: w.Outline.Sections[0].ID, BlockIDs: []string{ID()}}}
	if _, e = CompileResearchMethodTextImportV1(p, w, in, pin); e == nil {
		t.Fatal("unmapped actual text accepted")
	}
}
func TestResearchMethodRefreshTranslationUsesCurrentAuthorReviewedOriginal(t *testing.T) {
	p, w, tr := researchTranslationEditFixture(t)
	plan, e := CompileResearchMethodTranslationV1(p, w, tr)
	if e != nil {
		t.Fatal(e)
	}
	w = ApplyResearchMethodTranslationV1(w, plan.After)
	pin := plan.After.Text
	in := ResearchMethodRefreshRequestV1{Action: tr.Action, Kind: "text.import", Text: &ResearchMethodTextImportV1{Kind: tr.Kind, ScriptID: pin.ScriptID, Revision: pin.Revision, SHA256: pin.SHA256, Mappings: tr.Mappings}, Confirmed: true, Reason: "更新已明确改变的原文映射"}
	// A body import cannot bypass the independent current full-text human gate.
	w.DraftReview = nil
	if _, e = CompileResearchMethodTextImportV1(p, w, in, pin); e == nil {
		t.Fatal("unreviewed original imported")
	}
	raw, _ := json.Marshal(in)
	var bad ResearchMethodRefreshRequestV1
	for _, s := range []string{strings.Replace(string(raw), `"mappings":[`, `"sections":[],"mappings":[`, 1), strings.Replace(string(raw), `"sourceBlockId":`, `"sourceSha256":"`+ScriptHash("forged")+`","sourceBlockId":`, 1)} {
		if json.Unmarshal([]byte(s), &bad) == nil {
			t.Fatal("cross-kind or client source authority", s)
		}
	}
}
