package domain

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func researchDeliveryFixture(t *testing.T) ResearchMethodEvidenceManifestV1 {
	d, o, c, r, s, in := researchDocumentFixture(t)
	in.Deliverables.SpokenScript = false
	in.ModelLimits.SpokenTokens = 0
	check, e := CheckResearchMethodClaimsV1(c, r, s, false)
	if e != nil {
		t.Fatal(e)
	}
	return ResearchMethodEvidenceManifestV1{SchemaVersion: 1, VerificationScope: "author-reviewed-source-support-not-independent-truth", Input: in, Sources: s, Claims: c, Reviews: r, Outline: o, OutlineReview: ResearchMethodOutlineReviewV1{OutlineDigest: ResearchMethodOutlineDigestV1(o), ActorID: r[0].ActorID, Confirmed: true, Reason: "结构清楚，当前所有论断均已安排。"}, Draft: d, DraftReview: ResearchMethodDraftReviewV1{DraftDigest: ResearchMethodDraftDigestV1(d), ClaimsCheckDigest: check.Digest, ActorID: r[0].ActorID, CoverageReviewed: true, LimitsReviewed: true, Reason: "已通读当前全文和来源对应，不声称外部事实已核真。"}, Translations: []ResearchMethodTranslationV1{}, TranslationReviews: []ResearchMethodTranslationReviewV1{}}
}
func rebindResearchDelivery(t *testing.T, m *ResearchMethodEvidenceManifestV1) {
	t.Helper()
	for i := range m.Reviews {
		m.Reviews[i].ClaimDigest = ResearchMethodClaimDigestV1(m.Claims[i])
		m.Reviews[i].SourcesDigest = ResearchMethodClaimSourcesDigestV1(m.Claims[i], m.Sources)
	}
	check, e := CheckResearchMethodClaimsV1(m.Claims, m.Reviews, m.Sources, m.Input.NoSources)
	if e != nil {
		t.Fatal(e)
	}
	m.Outline.SourcesDigest = check.SourcesDigest
	m.Outline.ClaimsCheckDigest = check.Digest
	m.OutlineReview.OutlineDigest = ResearchMethodOutlineDigestV1(m.Outline)
	m.Draft.OutlineDigest = ResearchMethodOutlineDigestV1(m.Outline)
	m.DraftReview.DraftDigest = ResearchMethodDraftDigestV1(m.Draft)
	m.DraftReview.ClaimsCheckDigest = check.Digest
}
func TestResearchMethodDeliveryDeterministicActualBytesAndSeparateOriginal(t *testing.T) {
	m := researchDeliveryFixture(t)
	first, files, e := CompileResearchMethodDeliveryV1(m)
	if e != nil {
		t.Fatal(e)
	}
	again, other, e := CompileResearchMethodDeliveryV1(m)
	if e != nil || !reflect.DeepEqual(first, again) || !reflect.DeepEqual(files, other) {
		t.Fatal("nondeterministic delivery bytes", e)
	}
	if string(files["article-original.txt"]) != ScriptText(m.Draft.Text.Document) || !strings.Contains(string(files["article-reading.txt"]), "资料支持（作者已核对）") || len(first.Files) != 6 {
		t.Fatal(first)
	}
	for _, f := range first.Files {
		if f.Size != int64(len(files[f.Name])) || f.SHA256 != ScriptHash(string(files[f.Name])) {
			t.Fatal(f)
		}
	}
	m.DraftReview.CoverageReviewed = false
	if _, _, e = CompileResearchMethodDeliveryV1(m); e == nil {
		t.Fatal("no full text gate")
	}
}
func TestResearchMethodDeliveryUnverifiedVisibleAndUnselectedOriginalAbsent(t *testing.T) {
	m := researchDeliveryFixture(t)
	ref := m.Sources[0].Source
	ref.Provided.Text = "甲😀SOURCE_UNSELECTED_PRIVATE"
	start, end := 0, 2
	ref.Selection = ResearchMethodSourceRangeV1{Kind: "range", Start: &start, End: &end, SHA256: ScriptHash("甲😀")}
	snapshot, e := CompileResearchMethodSourceV1(ref, []byte(ref.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	m.Sources = []ResearchMethodSourceSnapshotV1{snapshot}
	m.Input.Sources = []ResearchMethodSourceRefV1{ref}
	m.Claims[0].Evidence[0].Anchor.SourceDigest = snapshot.Digest
	m.Reviews[0].Verdict = "unverified"
	rebindResearchDelivery(t, &m)
	plan, files, e := CompileResearchMethodDeliveryV1(m)
	if e != nil || !plan.ClaimsCheck.ResearchDraftOnly {
		t.Fatal(plan, e)
	}
	if !strings.Contains(string(files["article-reading.txt"]), "事实待核验") {
		t.Fatal("uncertainty removed")
	}
	for name, b := range files {
		if bytes.Contains(b, []byte("SOURCE_UNSELECTED_PRIVATE")) {
			t.Fatal("unselected source leaked", name)
		}
	}
	if !bytes.Contains(files["evidence-manifest.json"], []byte("甲😀")) {
		t.Fatal("actual selected excerpt omitted")
	}
}
func researchTranslationFixture(m ResearchMethodEvidenceManifestV1) ResearchMethodTranslationV1 {
	block := ScriptBlock{ID: "486f6139-85ba-40c6-83c4-f6dbbc1a019b", Kind: "raw", Text: "我们只在这份观察记录里看到了这个符号，还不能推广到其他人。", ContentRevision: 1}
	doc := ScriptDocument{SchemaVersion: 1, Blocks: []ScriptBlock{block}, Scenes: []ScriptScene{}, Requirements: []ScriptRequirement{}, Links: []ScriptLink{}, Confirmations: []ScriptConfirmation{}, Proposals: []ScriptProposal{}}
	before := m.Draft.Text.Document.Blocks[0]
	return ResearchMethodTranslationV1{SchemaVersion: 1, Kind: "spoken-script", SourceDraftDigest: ResearchMethodDraftDigestV1(m.Draft), Text: ResearchMethodTextPinV1{ScriptID: "165c4465-4dbf-47ad-86a2-e70fcd7cbbf7", BranchID: m.Draft.Text.BranchID, Revision: 1, Document: doc, SHA256: ResearchMethodDocumentSHA256V1(doc)}, Mappings: []ResearchMethodTranslationMappingV1{{SourceBlockID: before.ID, SourceRevision: before.ContentRevision, SourceSHA256: ScriptHash(before.Text), TargetBlockIDs: []string{block.ID}, Reason: "口语解释原观察范围，保留不能推广的限定。"}}}
}
func TestResearchMethodTranslationPreservesMappingAndSeparateHumanGate(t *testing.T) {
	m := researchDeliveryFixture(t)
	m.Input.Deliverables.SpokenScript = true
	m.Input.ModelLimits.SpokenTokens = 4096
	tr := researchTranslationFixture(m)
	if e := tr.Validate(m.Draft, m.Input); e != nil {
		t.Fatal(e)
	}
	m.Translations = []ResearchMethodTranslationV1{tr}
	if _, _, e := CompileResearchMethodDeliveryV1(m); e == nil {
		t.Fatal("translation approved itself")
	}
	m.TranslationReviews = []ResearchMethodTranslationReviewV1{{TranslationDigest: ResearchMethodTranslationDigestV1(tr), ActorID: m.Reviews[0].ActorID, MeaningReviewed: true, UncertaintyReviewed: true, OmissionsReviewed: true, Reason: "逐段核对转译未强化原结论。"}}
	if _, files, e := CompileResearchMethodDeliveryV1(m); e != nil || string(files["spoken-script-original.txt"]) != ScriptText(tr.Text.Document) {
		t.Fatal(files, e)
	}
	changed := tr
	changed.Mappings = append([]ResearchMethodTranslationMappingV1{}, tr.Mappings...)
	changed.Mappings[0].SourceSHA256 = ScriptHash("different source")
	if changed.Validate(m.Draft, m.Input) == nil {
		t.Fatal("changed original mapping")
	}
	changed = tr
	changed.Text.ScriptID = m.Draft.Text.ScriptID
	if changed.Validate(m.Draft, m.Input) == nil {
		t.Fatal("translation overwrote article")
	}
	changed = tr
	changed.Kind = "shot-script"
	if changed.Validate(m.Draft, m.Input) == nil {
		t.Fatal("unplanned translation")
	}
}
