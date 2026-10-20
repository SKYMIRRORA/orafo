package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func researchModelFixture(t *testing.T) (ResearchMethodInitialPlanV1, ResearchMethodWorkingStateV1, ResearchMethodModelRequestV1) {
	t.Helper()
	ref := researchSourceFixture()
	ref.Provided.Text = "SECRET_UNSELECTED_PREFIX\n作者😀证据 1.50，不能改成15。UUID 8b1e97f9-4459-4eca-881c-2a99755b6076。\nSECRET_UNSELECTED_SUFFIX"
	start := len([]rune("SECRET_UNSELECTED_PREFIX\n"))
	selected := "作者😀证据 1.50，不能改成15。UUID 8b1e97f9-4459-4eca-881c-2a99755b6076。"
	end := start + len([]rune(selected))
	ref.Selection = ResearchMethodSourceRangeV1{Kind: "range", Start: &start, End: &end, SHA256: ScriptHash(selected)}
	s, e := CompileResearchMethodSourceV1(ref, []byte(ref.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	in := researchInputFixture([]ResearchMethodSourceSnapshotV1{s})
	p, e := CompileResearchMethodInitialPlanV1(in, []ResearchMethodSourceSnapshotV1{s})
	if e != nil {
		t.Fatal(e)
	}
	w := NewResearchMethodWorkingStateV1()
	r := ResearchMethodModelRequestV1{Action: ResearchMethodActionV1{SchemaVersion: 1, InvocationID: ID(), MessageID: ID(), BranchID: ID(), ExpectedRevision: 1, SourcesDigest: p.SourcesDigest}, SessionID: ID(), Stage: "claims", Instruction: "保留全部不确定说明；不得自动声称已核真。", WorkingDigest: ResearchMethodWorkingStateDigestV1(w)}
	return p, w, r
}
func TestResearchMethodModelOnlySelectedOriginalAndNoHumanAuthority(t *testing.T) {
	p, w, r := researchModelFixture(t)
	before := ResearchMethodWorkingStateDigestV1(w)
	m, e := CompileResearchMethodModelMaterialV1(p, w, r)
	if e != nil {
		t.Fatal(e)
	}
	raw := string(researchModelJSON(m))
	if strings.Contains(raw, "SECRET_UNSELECTED") || m.Sources[0].Text != p.Sources[0].Text || m.Goal != p.Input.Goal || m.Constraints != p.Input.Constraints || m.ProtectedText != p.Input.ProtectedText || m.Sources[0].SelectedSHA256 != ScriptHash(m.Sources[0].Text) {
		t.Fatal("selected material leaked or changed")
	}
	s := p.Sources[0]
	proposal := ResearchMethodProposalV1{SchemaVersion: 1, Stage: "claims", Claims: &ResearchMethodClaimsProposalV1{Claims: []ResearchMethodProposedClaimV1{{ID: ID(), Kind: "fact", Text: "原记录写明数值1.50。", Qualification: "仅为作者供稿中的陈述，未独立核真。", Evidence: []ResearchMethodProposedEvidenceV1{{Relation: "supports", SourceID: s.Source.SourceID, Start: s.Start, End: s.End, Quote: s.Text, OffsetUnit: "unicode_scalar"}}}}, Notes: []string{"所选文字不能证明样本之外的结论。"}}}
	if e = proposal.Validate(p, w, r); e != nil {
		t.Fatal(e)
	}
	resolved, e := proposal.Claims.Claims[0].Resolve(p.Sources)
	if e != nil || resolved.Evidence[0].Anchor.SHA256 != ScriptHash(s.Text) || resolved.Evidence[0].Anchor.SourceDigest != s.Digest {
		t.Fatal("server did not bind exact evidence", e)
	}
	if ResearchMethodWorkingStateDigestV1(w) != before || len(w.ClaimReviews) != 0 {
		t.Fatal("model created human authority")
	}
	var decoded ResearchMethodProposalV1
	if e = json.Unmarshal(researchModelJSON(proposal), &decoded); e != nil || !reflect.DeepEqual(decoded, proposal) {
		t.Fatal(e)
	}
	var body map[string]any
	_ = json.Unmarshal(researchModelJSON(proposal), &body)
	body["confirmed"] = true
	if json.Unmarshal(researchModelJSON(body), &decoded) == nil {
		t.Fatal("model approved itself")
	}
	proposal.Claims.Claims[0].Evidence[0].Start = 0
	if proposal.Validate(p, w, r) == nil {
		t.Fatal("source outside explicit selection")
	}
}
func TestResearchMethodModelHumanGatesAndManualStagesCannotBecomeRedo(t *testing.T) {
	p, w, r := researchModelFixture(t)
	r.Stage = "outline"
	if _, e := CompileResearchMethodModelMaterialV1(p, w, r); e == nil {
		t.Fatal("outline before claim review")
	}
	r.Stage = "section"
	r.SectionID = ID()
	if _, e := CompileResearchMethodModelMaterialV1(p, w, r); e == nil {
		t.Fatal("section before outline review")
	}
	r.Stage = "claims"
	r.SectionID = ""
	r.ReplacesRunID = ID()
	p.Input.ModelLimits.ClaimsTokens = 0
	p, _ = CompileResearchMethodInitialPlanV1(p.Input, p.Sources)
	r.Action.SourcesDigest = p.SourcesDigest
	if _, e := CompileResearchMethodModelMaterialV1(p, w, r); e == nil {
		t.Fatal("manual-only stage acquired model budget via redo")
	}
	r.Stage = "shot-script"
	if _, e := CompileResearchMethodModelMaterialV1(p, w, r); e == nil {
		t.Fatal("unplanned output gained authorization")
	}
}
