package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func researchTranslationEditFixture(t *testing.T) (ResearchMethodInitialPlanV1, ResearchMethodWorkingStateV1, ResearchMethodTranslationRequestV1) {
	t.Helper()
	d, o, c, r, s, in := researchDocumentFixture(t)
	in.ProtectedText = ""
	in.Deliverables.ShotScript = true
	in.MaxShots = 1
	in.ModelLimits = ResearchMethodModelLimitsV1{}
	in.Budget.MaxRedo = 0
	p, e := CompileResearchMethodInitialPlanV1(in, s)
	if e != nil {
		t.Fatal(e)
	}
	w := NewResearchMethodWorkingStateV1()
	w.Claims = c
	w.ClaimReviews = r
	w.Outline = &o
	w.OutlineReview = &ResearchMethodOutlineReviewV1{OutlineDigest: ResearchMethodOutlineDigestV1(o), ActorID: r[0].ActorID, Confirmed: true, Reason: "已核对"}
	w.Draft = &d
	check, _ := CheckResearchMethodClaimsV1(c, r, s, false)
	w.DraftReview = &ResearchMethodDraftReviewV1{DraftDigest: ResearchMethodDraftDigestV1(d), ClaimsCheckDigest: check.Digest, ActorID: r[0].ActorID, CoverageReviewed: true, LimitsReviewed: true, Reason: "已读全文"}
	in2 := ResearchMethodTranslationRequestV1{Action: ResearchMethodActionV1{SchemaVersion: 1, InvocationID: ID(), MessageID: ID(), BranchID: d.Text.BranchID, ExpectedRevision: 6, SourcesDigest: p.SourcesDigest}, Kind: "spoken-script", SourceDraftDigest: ResearchMethodDraftDigestV1(d), Paragraphs: []ResearchMethodParagraphV1{{ID: ID(), Text: "😀这里只观察到了这些，其他情况仍然未知。作者UUID 8b128140-f789-4f13-b5f1-b2c27da6eb90 原字保留。"}}, Confirmed: true, Reason: "保存口播稿，尚未逐段终审"}
	in2.Mappings = []ResearchMethodTranslationMapRequestV1{{SourceBlockID: d.Text.Document.Blocks[0].ID, TargetBlockIDs: []string{in2.Paragraphs[0].ID}, Reason: "将书面句改口语，保留不确定性"}}
	return p, w, in2
}
func TestResearchMethodTranslationIndependentExactTextHumanReviewAndInvalidation(t *testing.T) {
	p, w, in := researchTranslationEditFixture(t)
	before, _ := json.Marshal(w)
	a, e := CompileResearchMethodTranslationV1(p, w, in)
	if e != nil {
		t.Fatal(e)
	}
	a2, e := CompileResearchMethodTranslationV1(p, w, in)
	if e != nil || !reflect.DeepEqual(a, a2) {
		t.Fatal("read generated unstable identity", e)
	}
	if a.ScriptID == w.Draft.Text.ScriptID || a.After.Text.Document.Blocks[0].Text != in.Paragraphs[0].Text || a.After.Mappings[0].SourceSHA256 != ScriptHash(w.Draft.Text.Document.Blocks[0].Text) {
		t.Fatal("originals changed", a)
	}
	after, _ := json.Marshal(w)
	if string(before) != string(after) {
		t.Fatal("preview mutated source")
	}
	w = ApplyResearchMethodTranslationV1(w, a.After)
	if len(w.TranslationReviews) != 0 || w.DraftReview == nil {
		t.Fatal("save auto-reviewed or invalidated article")
	}
	req := ResearchMethodEditRequestV1{Action: in.Action, Kind: "translation.review", Translation: &ResearchMethodTranslationCommitV1{Kind: in.Kind, BeforeTranslationDigest: a.AfterDigest, SourceDraftDigest: in.SourceDraftDigest, Mappings: in.Mappings, MeaningReviewed: true, UncertaintyReviewed: true, OmissionsReviewed: true, Reason: "逐段保留了未知与作者原句"}}
	pv, e := CompileResearchMethodEditV1(w.ClaimReviews[0].ActorID, p, w, req)
	if e != nil || len(pv.After.TranslationReviews) != 1 {
		t.Fatal(e)
	}
	in.Action.MessageID = ID()
	in.BeforeTranslationDigest = a.AfterDigest
	in.Paragraphs[0].Text += "新的补充句"
	next, e := CompileResearchMethodTranslationV1(p, pv.After, in)
	if e != nil {
		t.Fatal(e)
	}
	if next.ScriptID != a.ScriptID || next.After.Text.Document.Blocks[0].ContentRevision != 2 {
		t.Fatal("replaced translation identity")
	}
	w = ApplyResearchMethodTranslationV1(pv.After, next.After)
	if len(w.TranslationReviews) != 0 {
		t.Fatal("old review survived edit")
	}
	if _, e = CompileResearchMethodEditV1(w.ClaimReviews[0].ActorID, p, w, req); e == nil {
		t.Fatal("stale confirmation accepted")
	}
	bad := pv.After
	bad.DraftReview = nil
	if bad.Validate(p) == nil {
		t.Fatal("translation review bypassed expired article")
	}
}
func TestResearchMethodTranslationStrictMappingsAndShotTextNotTruncated(t *testing.T) {
	for _, kind := range []string{"missing-source", "missing-target", "duplicate-source", "unknown-source", "no-review", "unconfirmed", "protected"} {
		t.Run(kind, func(t *testing.T) {
			p, w, in := researchTranslationEditFixture(t)
			switch kind {
			case "missing-source":
				in.Mappings = []ResearchMethodTranslationMapRequestV1{}
			case "missing-target":
				in.Mappings[0].TargetBlockIDs = []string{}
			case "duplicate-source":
				in.Mappings = append(in.Mappings, in.Mappings[0])
			case "unknown-source":
				in.Mappings[0].SourceBlockID = ID()
			case "no-review":
				w.DraftReview = nil
			case "unconfirmed":
				in.Confirmed = false
			case "protected":
				p.Input.ProtectedText = w.Draft.Text.Document.Blocks[0].Text
			}
			if _, e := CompileResearchMethodTranslationV1(p, w, in); e == nil {
				t.Fatal("invalid mapping/gate accepted")
			}
		})
	}
	p, w, in := researchTranslationEditFixture(t)
	in.Kind = "shot-script"
	in.Paragraphs = append(in.Paragraphs, ResearchMethodParagraphV1{ID: ID(), Text: "第二段镜头描述，不能按一个Shot的登记上限截断文字。"})
	in.Mappings[0].TargetBlockIDs = append(in.Mappings[0].TargetBlockIDs, in.Paragraphs[1].ID)
	a, e := CompileResearchMethodTranslationV1(p, w, in)
	if e != nil || len(a.After.Text.Document.Blocks) != 2 {
		t.Fatal("maxShots truncated written script", e)
	}
	var decoded ResearchMethodTranslationRequestV1
	raw, _ := json.Marshal(in)
	if e = json.Unmarshal(raw, &decoded); e != nil || !reflect.DeepEqual(decoded, in) {
		t.Fatal(e)
	}
	var object map[string]any
	_ = json.Unmarshal(raw, &object)
	object["actorId"] = ID()
	raw, _ = json.Marshal(object)
	if json.Unmarshal(raw, &decoded) == nil {
		t.Fatal("actor injection")
	}
	delete(object, "actorId")
	object["mappings"] = nil
	raw, _ = json.Marshal(object)
	if json.Unmarshal(raw, &decoded) == nil {
		t.Fatal("null mappings")
	}
}
