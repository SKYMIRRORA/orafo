package domain

import (
	"math"
	"testing"
)

func characterTestInput(t *testing.T) (CharacterMethodSourceV1, CharacterMethodInputV1) {
	s, r, _ := characterTestPlan(t)
	in := CharacterMethodInputV1{SchemaVersion: 1, Source: CharacterMethodSourceRequestV1{SchemaVersion: 1, BranchID: s.Scope.BranchID, EntityID: s.Character.ID, ExpectedRevision: s.Character.Revision, Description: s.Description, SourceNature: s.SourceNature, IdentityVersionID: s.Identity.VersionID}, SourceDigest: r.SourceDigest, Directions: r.Directions, Slots: r.Slots, IdentityProposalTokens: 0, MaxRedoImages: 2, Size: r.Size, Budget: r.Budget, MaxConcurrent: 2}
	return s, in
}
func TestCharacterMethodInitialPlanAggregatesLocalActionsAndHonorsExactSource(t *testing.T) {
	s, in := characterTestInput(t)
	p, e := CompileCharacterMethodInitialPlanV1(characterTestID(990), s, in)
	if e != nil || !p.IdentityConfirmed || p.Cost.LocalOperations != 23 {
		t.Fatal(p.Cost, e)
	}
	in.IdentityProposalTokens = 1000
	if _, e = CompileCharacterMethodInitialPlanV1(p.InvocationID, s, in); e == nil {
		t.Fatal("confirmed identity silently replaced with a proposal")
	}
	in.IdentityProposalTokens = 0
	in.Source.Description = "different source"
	if _, e = CompileCharacterMethodInitialPlanV1(p.InvocationID, s, in); e == nil {
		t.Fatal("changed author source accepted")
	}
	s, in = characterTestInput(t)
	in.Budget.MaxLocalOperations = 22
	if _, e = CompileCharacterMethodInitialPlanV1(characterTestID(990), s, in); e == nil {
		t.Fatal("local action count ignored")
	}
}
func TestCharacterMethodBudgetOriginalCapsRedoAndNoOverflow(t *testing.T) {
	_, in := characterTestInput(t)
	used := CharacterMethodBudgetUsageV1{}
	var e error
	for i := 0; i < in.Budget.MaxImages; i++ {
		used, e = ReserveCharacterMethodBudgetV1(in, used, "provider.image")
		if e != nil {
			t.Fatal(e)
		}
	}
	if next, e := ReserveCharacterMethodBudgetV1(in, used, "provider.image"); e == nil || next != used {
		t.Fatal("exhausted image cap changed budget or admitted work")
	}
	used = CharacterMethodBudgetUsageV1{}
	for i := 0; i < in.MaxRedoImages; i++ {
		used, e = ReserveCharacterMethodBudgetV1(in, used, "redo")
		if e != nil {
			t.Fatal(e)
		}
	}
	if _, e = ReserveCharacterMethodBudgetV1(in, used, "redo"); e == nil {
		t.Fatal("unbounded redo")
	}
	if _, e = ReserveCharacterMethodBudgetV1(in, CharacterMethodBudgetUsageV1{}, "provider.identity"); e == nil {
		t.Fatal("unapproved text proposal")
	}
	for _, v := range []CharacterMethodBudgetUsageV1{{ProviderOperations: math.MaxInt}, {LocalOperations: -1}, {Images: math.MaxInt}, {ReservedOutputTokens: math.MaxInt}} {
		if _, e = ReserveCharacterMethodBudgetV1(in, v, "provider.image"); e == nil {
			t.Fatal("corrupt ledger accepted", v)
		}
	}
	used = CharacterMethodBudgetUsageV1{LocalOperations: in.Budget.MaxLocalOperations}
	if next, e := ReserveCharacterMethodBudgetV1(in, used, "package.publish"); e == nil || next != used {
		t.Fatal("local exhaustion expanded original cap")
	}
}
