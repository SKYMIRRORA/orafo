package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func characterTestID(n int) string { return fmt.Sprintf("11111111-1111-4111-8111-%012d", n) }
func characterTestImage(n int) CharacterMethodImagePinV1 {
	return CharacterMethodImagePinV1{EntityID: characterTestID(20 + n), TakeID: characterTestID(100 + n), TakeRevision: 1, AssetID: characterTestID(200 + n), SHA256: ScriptHash(fmt.Sprintf("synthetic-only-image-%d", n)), Size: 1234, MIMEType: "image/png", Width: 1024, Height: 1024}
}
func characterTestSource() CharacterMethodSourceV1 {
	body := DetailBody{SchemaVersion: 1, Name: "角色身份版本", SourceNature: "creative", SourceNote: "作者明确的虚构角色设定", Fields: map[string]DetailValue{"distinctiveTraits": {Value: "左侧眉上有一处浅色疤痕", Knowledge: "known"}, "bodyDescription": {Value: "身形修长、黑色短发", Knowledge: "known"}, "identityDescription": {Knowledge: "unknown"}}}
	return CharacterMethodSourceV1{SchemaVersion: 1, Kind: "character-method-source", Scope: CharacterMethodScopeV1{characterTestID(1), characterTestID(2), characterTestID(3), characterTestID(4)}, Character: CharacterMethodEntityV1{characterTestID(5), 1, "character", "虚构角色"}, Description: "身形修长的虚构青年，黑色短发，左眉上有浅色疤痕。身份背景暂未设定。", SourceNature: "creative", Identity: &CharacterMethodIdentityV1{DocumentID: characterTestID(6), VersionID: characterTestID(7), VersionNumber: 1, DecisionID: characterTestID(8), DecisionNumber: 1, Decision: "confirmed", ContentHash: DetailContentHash("identity", body, Row{}), Body: body}}
}
func characterTestPlan(t *testing.T) (CharacterMethodSourceV1, CharacterMethodViewPlanRequestV1, CharacterMethodViewPlanV1) {
	t.Helper()
	s := characterTestSource()
	digest, e := CharacterMethodSourceDigest(s)
	if e != nil {
		t.Fatal(e)
	}
	d := CharacterMethodDirectionV1{characterTestID(9), "清晰写实", "清晰自然光，保留身份中的特征与比例"}
	r := CharacterMethodViewPlanRequestV1{SchemaVersion: 1, InvocationID: characterTestID(10), SourceDigest: digest, Direction: CharacterMethodDirectionPinV1{Direction: d, SourceDigest: digest, IdentityVersionID: s.Identity.VersionID, IdentityContentHash: s.Identity.ContentHash, Candidate: characterTestImage(1), SelectionID: characterTestID(11), SelectedBy: s.Scope.ActorID}, Directions: []CharacterMethodDirectionV1{d, {characterTestID(12), "简洁插画", "简洁平涂，保留同一人物身份特征"}}, IdentityProposalTokens: 1000, MaxRedoImages: 2, Size: "1024x1024", Budget: CharacterMethodBudgetV1{MaxProviderOperations: 10, MaxImages: 9, MaxOutputTokens: 1000, MaxLocalOperations: 64, MaxDurationSeconds: 3600}}
	for _, v := range []struct{ key, kind, view, title string }{{"front", "turnaround", "front", "正面"}, {"side", "turnaround", "side", "侧面"}, {"back", "turnaround", "back", "背面"}, {"smile", "expression", "", "轻微微笑"}, {"walking", "pose", "", "自然行走"}} {
		r.Slots = append(r.Slots, CharacterMethodViewSlotV1{v.key, v.kind, v.view, v.title, "呈现此项明确的视角、表情或姿态", "保留已确认身份与所选视觉方向"})
	}
	p, e := CompileCharacterMethodViewPlanV1(s, r)
	if e != nil {
		t.Fatal(e)
	}
	return s, r, p
}
func characterTestReviewed(t *testing.T, p CharacterMethodViewPlanV1) ([]CharacterMethodCandidateV1, []CharacterMethodReviewV1) {
	t.Helper()
	candidates := []CharacterMethodCandidateV1{}
	reviews := []CharacterMethodReviewV1{}
	for i, slot := range p.Slots {
		c := CharacterMethodCandidateV1{InvocationID: p.Request.InvocationID, SlotID: slot.ID, Generation: 1, OperationID: characterTestID(300 + i), PlanDigest: p.Digest, SourceDigest: p.Request.SourceDigest, BaselineSHA256: p.Request.Direction.Candidate.SHA256, Image: characterTestImage(10 + i)}
		r := CharacterMethodReviewV1{ID: characterTestID(400 + i), ReviewerID: p.Source.Scope.ActorID, Candidate: c, IdentityVersionID: p.Source.Identity.VersionID, IdentityContentHash: p.Source.Identity.ContentHash, ComparedBaseline: p.Request.Direction.Candidate, Decision: "accepted"}
		for _, key := range CharacterMethodCheckKeysV1() {
			check := CharacterMethodHumanCheckV1{Key: key, Visibility: "visible", State: "pass", Reason: "已对照当前真实图像与固定基准逐项检查"}
			if key == "identity.identityDescription" {
				check.Visibility = "undeclared"
				check.State = "not_applicable"
				check.Reason = "原身份背景尚未设定，保留未知"
			}
			r.Checks = append(r.Checks, check)
		}
		if e := ValidateCharacterMethodReviewV1(p, c, r); e != nil {
			t.Fatal(e)
		}
		candidates = append(candidates, c)
		reviews = append(reviews, r)
	}
	return candidates, reviews
}
func TestCharacterMethodSourceUsesExistingDetailRulesAndExactPins(t *testing.T) {
	s := characterTestSource()
	first, e := CharacterMethodSourceDigest(s)
	if e != nil {
		t.Fatal(e)
	}
	s.Character.Revision++
	changed, e := CharacterMethodSourceDigest(s)
	if e != nil || first == changed {
		t.Fatal("entity revision absent from source digest", e)
	}
	s = characterTestSource()
	s.Identity.Body.Fields["identityDescription"] = DetailValue{Value: "模型猜测的职业", Knowledge: "unknown"}
	if s.Validate() == nil {
		t.Fatal("unknown accepted invented fact")
	}
	s = characterTestSource()
	s.Identity.Body.Fields["clothing"] = DetailValue{Value: "蓝色外套", Knowledge: "known"}
	if s.Validate() == nil {
		t.Fatal("costume smuggled into identity fields")
	}
	s = characterTestSource()
	s.Identity.Decision = "withdrawn"
	if s.Validate() == nil {
		t.Fatal("withdrawn identity treated as confirmed")
	}
	s = characterTestSource()
	s.Identity.ContentHash = ScriptHash("other content")
	if s.Validate() == nil {
		t.Fatal("identity hash mismatch accepted")
	}
	s = characterTestSource()
	s.Reference = &CharacterMethodReferenceV1{BindingID: characterTestID(500), Revision: 1, Role: "style", VersionPolicy: "fixed", Status: "confirmed", Image: characterTestImage(1)}
	if s.Validate() == nil {
		t.Fatal("style reference misrepresented as identity")
	}
	s.Reference.Role = "identity"
	if s.Validate() != nil {
		t.Fatal("valid identity reference rejected")
	}
	s.Reference.VersionPolicy = "current"
	if s.Validate() == nil {
		t.Fatal("current-latest reference accepted as fixed")
	}
	s = characterTestSource()
	s.Identity.SourceImage = &CharacterMethodImagePinV1{}
	if s.Validate() == nil {
		t.Fatal("missing original pixels accepted")
	}
}
func TestCharacterMethodSourceBoundsAndStrictJSON(t *testing.T) {
	s := characterTestSource()
	s.Description = strings.Repeat("😀", 4000)
	if s.Validate() != nil {
		t.Fatal("counted UTF16 units or UTF8 bytes as characters")
	}
	s.Description += "😀"
	if s.Validate() == nil {
		t.Fatal("unbounded source")
	}
	s = characterTestSource()
	raw, _ := json.Marshal(s)
	var decoded CharacterMethodSourceV1
	if e := json.Unmarshal(raw, &decoded); e != nil || !reflect.DeepEqual(s, decoded) {
		t.Fatal(e)
	}
	for _, body := range []string{strings.Replace(string(raw), `"revision":1`, `"revision":1,"unknownAuthorization":true`, 1), strings.Replace(string(raw), `"actorId":`, `"extraScope":true,"actorId":`, 1)} {
		if json.Unmarshal([]byte(body), &decoded) == nil {
			t.Fatal("unknown nested JSON key accepted")
		}
	}
	p := characterTestImage(2)
	p.Width = math.MaxInt
	p.Height = math.MaxInt
	if p.Validate() == nil {
		t.Fatal("pixel multiplication overflow bypass")
	}
}
func TestCharacterMethodViewPlanStableIDsAndFullBudget(t *testing.T) {
	s, r, p := characterTestPlan(t)
	if p.Cost.TotalImages != 9 || p.Cost.ProviderOperations != 10 || p.Cost.DirectionImages != 2 || p.Cost.RequiredViewImages != 5 || p.Cost.RedoImages != 2 {
		t.Fatal(p.Cost)
	}
	if p.Cost.LocalOperations != 24 || p.Cost.IdentityActions != 2 || p.Cost.CandidateRegistrations != 10 || p.Cost.ViewReviews != 7 || p.Cost.RedoRequests != 2 || p.Cost.StageActions != 3 {
		t.Fatal("missing original local actions", p.Cost)
	}
	low := r
	low.Budget.MaxLocalOperations = 23
	if _, e := CompileCharacterMethodViewPlanV1(s, low); e == nil {
		t.Fatal("local domain operation floor bypassed")
	}
	r.Slots[0], r.Slots[4] = r.Slots[4], r.Slots[0]
	next, e := CompileCharacterMethodViewPlanV1(s, r)
	if e != nil || next.Slots[0].ID != p.Slots[4].ID || next.Slots[4].ID != p.Slots[0].ID || p.Digest == next.Digest {
		t.Fatal("reorder replaced slot IDs or failed to change plan", e)
	}
	r.Budget.MaxImages = 8
	if _, e = CompileCharacterMethodViewPlanV1(s, r); e == nil {
		t.Fatal("ignored directions or redo in image cap")
	}
	r.Budget.MaxImages = 9
	r.Budget.MaxProviderOperations = 9
	if _, e = CompileCharacterMethodViewPlanV1(s, r); e == nil {
		t.Fatal("ignored identity proposal operation")
	}
	r.IdentityProposalTokens = 0
	r.Budget.MaxOutputTokens = 0
	if _, e = CompileCharacterMethodViewPlanV1(s, r); e != nil {
		t.Fatal("manual identity still charged a model proposal", e)
	}
	r.MaxRedoImages = 13
	if _, e = CompileCharacterMethodViewPlanV1(s, r); e == nil {
		t.Fatal("unbounded redo")
	}
}
func TestCharacterMethodCoverageIsNotCountOrImplicitDirection(t *testing.T) {
	for _, change := range []func(*CharacterMethodSourceV1, *CharacterMethodViewPlanRequestV1){func(s *CharacterMethodSourceV1, r *CharacterMethodViewPlanRequestV1) { r.Slots[2].View = "side" }, func(s *CharacterMethodSourceV1, r *CharacterMethodViewPlanRequestV1) { r.Slots[4].Kind = "expression" }, func(s *CharacterMethodSourceV1, r *CharacterMethodViewPlanRequestV1) { r.Slots[0].Key = "../private" }, func(s *CharacterMethodSourceV1, r *CharacterMethodViewPlanRequestV1) { r.Slots[0].Key = r.Slots[1].Key }, func(s *CharacterMethodSourceV1, r *CharacterMethodViewPlanRequestV1) {
		r.Direction.Direction.Title = "Unconfirmed other direction"
	}, func(s *CharacterMethodSourceV1, r *CharacterMethodViewPlanRequestV1) {
		s.Identity = nil
		r.SourceDigest, _ = CharacterMethodSourceDigest(*s)
	}, func(s *CharacterMethodSourceV1, r *CharacterMethodViewPlanRequestV1) { r.Size = "1536x864" }, func(s *CharacterMethodSourceV1, r *CharacterMethodViewPlanRequestV1) {
		r.Direction.Candidate.Width = 512
	}} {
		s, r, _ := characterTestPlan(t)
		change(&s, &r)
		if _, e := CompileCharacterMethodViewPlanV1(s, r); e == nil {
			t.Fatal("invalid coverage or unconfirmed direction accepted")
		}
	}
}
func TestCharacterMethodKnownVisibleAndViewChecksCannotUseNA(t *testing.T) {
	_, _, p := characterTestPlan(t)
	for _, key := range []string{"identity.distinctiveTraits", "identity.bodyDescription", "direction.visualLanguage", "view.intent", "continuity"} {
		t.Run(key, func(t *testing.T) {
			c, r := characterTestReviewed(t, p)
			for i := range r[0].Checks {
				if r[0].Checks[i].Key == key {
					r[0].Checks[i].State = "not_applicable"
					r[0].Checks[i].Reason = "试图跳过应当核对的可见内容"
				}
			}
			if ValidateCharacterMethodReviewV1(p, c[0], r[0]) == nil {
				t.Fatal("visible required check bypassed")
			}
		})
	}
	c, r := characterTestReviewed(t, p)
	r[0].Checks[0].Visibility = "not_visible"
	r[0].Checks[0].State = "not_applicable"
	r[0].Checks[0].Reason = "当前视角没有露出左眉，不能声称已经看到疤痕"
	if e := ValidateCharacterMethodReviewV1(p, c[0], r[0]); e != nil {
		t.Fatal("specific invisible fact reason rejected", e)
	}
	r[0].Checks[0].Reason = "无"
	if ValidateCharacterMethodReviewV1(p, c[0], r[0]) == nil {
		t.Fatal("empty-quality NA reason accepted")
	}
	c, r = characterTestReviewed(t, p)
	r[0].Checks[2].State = "pass"
	r[0].Checks[2].Visibility = "visible"
	if ValidateCharacterMethodReviewV1(p, c[0], r[0]) == nil {
		t.Fatal("undeclared identity turned into a verified fact")
	}
}
func TestCharacterMethodPackageRequiresEachExactReviewAndImmutableBytes(t *testing.T) {
	_, _, p := characterTestPlan(t)
	c, r := characterTestReviewed(t, p)
	m, e := CompileCharacterMethodPackageV1(p, "角色试样包", "1.0.0", c, r)
	if e != nil || len(m.Entries) != 5 || m.ConsistencyEvidence != "per-image-human-review" || !ValidSHA256(m.Digest) {
		t.Fatal(m, e)
	}
	if _, e = CompileCharacterMethodPackageV1(p, "角色试样包", "1.0.0", c, nil); e == nil {
		t.Fatal("image count substituted for human reviews")
	}
	for _, change := range []func([]CharacterMethodCandidateV1, []CharacterMethodReviewV1){func(c []CharacterMethodCandidateV1, r []CharacterMethodReviewV1) { r[1].Decision = "rejected" }, func(c []CharacterMethodCandidateV1, r []CharacterMethodReviewV1) { c[1].Generation++ }, func(c []CharacterMethodCandidateV1, r []CharacterMethodReviewV1) {
		c[1].Image.SHA256 = ScriptHash("changed actual bytes")
	}, func(c []CharacterMethodCandidateV1, r []CharacterMethodReviewV1) {
		r[1].ComparedBaseline = characterTestImage(99)
	}, func(c []CharacterMethodCandidateV1, r []CharacterMethodReviewV1) {
		r[1].IdentityVersionID = characterTestID(900)
	}, func(c []CharacterMethodCandidateV1, r []CharacterMethodReviewV1) { r[1].Checks[0].State = "unknown" }, func(c []CharacterMethodCandidateV1, r []CharacterMethodReviewV1) {
		c[1].Image = c[0].Image
		r[1].Candidate = c[1]
	}, func(c []CharacterMethodCandidateV1, r []CharacterMethodReviewV1) {
		c[1].OperationID = c[0].OperationID
		r[1].Candidate = c[1]
	}} {
		c, r = characterTestReviewed(t, p)
		change(c, r)
		if _, e = CompileCharacterMethodPackageV1(p, "角色试样包", "1.0.0", c, r); e == nil {
			t.Fatal("stale, missing, duplicate or rejected review became reusable package")
		}
	}
	c, r = characterTestReviewed(t, p)
	p.Digest = ScriptHash("fake-plan")
	if _, e = CompileCharacterMethodPackageV1(p, "角色试样包", "1.0.0", c, r); e == nil {
		t.Fatal("altered plan accepted")
	}
}
