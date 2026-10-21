package data

import "testing"

func TestProductTeamDutyRoster(t *testing.T) {
	turns := ProductTeamBaseTurns(CouncilConfig{ObservationVersion: 3, ProductTeamTier: "duty"}, "2026-10-26")
	if len(turns) != 13 || turns[0].AgentID != "pm-scope" || turns[0].Phase != "independent" || turns[6].AgentID != "pm-spec" || turns[6].Phase != "challenge" || turns[12].AgentID != "editor" {
		t.Fatalf("day 0 turns = %#v", turns)
	}
	if ProductTeamExamTarget(CouncilConfig{ProductTeamTier: "duty"}, "2026-10-26", "dev-api") != "dev-web" {
		t.Fatal("frontend primary is examined by the next developer")
	}
	if got := ProductTeamBaseTurns(CouncilConfig{ObservationVersion: 3, ProductTeamTier: "duty"}, "2026-10-27"); got[1].AgentID != "dev-api" || got[7].AgentID != "dev-runtime" {
		t.Fatalf("day 1 developer pair = %#v", got)
	}
}

func TestProductTeamFullRoster(t *testing.T) {
	turns := productTeamFullTurns()
	if len(turns) != 28 || turns[13].Phase != "independent" || turns[13].AgentID != "editor" || turns[27].Phase != "synthesis" {
		t.Fatalf("full turns = %d last=%#v", len(turns), turns[len(turns)-1])
	}
	if ProductTeamMinimumCalls(CouncilConfig{ProductTeamTier: "full"}) != 44 || ProductTeamMinimumCalls(CouncilConfig{ProductTeamTier: "duty"}) != 21 {
		t.Fatal("call floor drifted")
	}
}

func TestProductTeamConfigValidation(t *testing.T) {
	base := CouncilConfigInput{Enabled: true, DailyHour: 9, Timezone: "Asia/Singapore", MaxOutputTokens: 1500, ExpectedRevision: 1, MaxModelCalls: 14}
	base.ObservationVersion = 3
	base.ProductTeamTier = "duty"
	if validateCouncilConfig(base) == nil {
		t.Fatal("duty tier below 15 calls must be rejected")
	}
	base.MaxModelCalls = 21
	if validateCouncilConfig(base) != nil {
		t.Fatal(validateCouncilConfig(base))
	}
	base.ProductTeamTier = "full"
	if validateCouncilConfig(base) == nil {
		t.Fatal("full tier needs 30 calls")
	}
	base.MaxModelCalls = 44
	if err := validateCouncilConfig(base); err != nil {
		t.Fatal(err)
	}
	base.ObservationVersion = 2
	base.MaxModelCalls = 30
	if validateCouncilConfig(base) == nil {
		t.Fatal("version 2 still rejects a product-team call ceiling")
	}
}
