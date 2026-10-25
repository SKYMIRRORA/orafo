package domain

import (
	"strings"
	"testing"
)

func TestCharacterIdentityReviewAndImmutablePromptContract(t *testing.T) {
	in := CharacterIdentitySave{RequestID: ID(), IdentityID: ID(), Name: "邮差", SourceProjectID: ID(), SourceBranchID: ID(), SourceEntityID: ID(), SourceTakeID: ID(), ReviewConfirmed: true, ReviewNote: "已核对正脸与发型", Invariants: CharacterIdentityInvariants{Face: "窄脸", Hair: "黑色短发", Body: "高瘦", Marks: "左眉小痣"}}
	if e := in.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*CharacterIdentitySave){func(v *CharacterIdentitySave) { v.ReviewConfirmed = false }, func(v *CharacterIdentitySave) { v.ReviewNote = "" }, func(v *CharacterIdentitySave) { v.Invariants.Face = "" }, func(v *CharacterIdentitySave) { v.SourceTakeID = "guess" }, func(v *CharacterIdentitySave) { v.ExpectedRevision = -1 }} {
		bad := in
		mutate(&bad)
		if bad.Validate() == nil {
			t.Fatal("unreviewed or incomplete baseline accepted", bad)
		}
	}
	v := CharacterIdentityVersion{ID: ID(), IdentityID: in.IdentityID, Invariants: in.Invariants}
	prefix := CharacterIdentityGenerationPrefix(v)
	for _, want := range []string{v.ID, v.IdentityID, "窄脸", "黑色短发", "高瘦", "左眉小痣", "服装", "人工核对"} {
		if !strings.Contains(prefix, want) {
			t.Fatal("missing fixed identity vs per-work boundary", want)
		}
	}
}
