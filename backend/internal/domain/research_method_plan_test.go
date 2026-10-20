package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func researchInputFixture(s []ResearchMethodSourceSnapshotV1) ResearchMethodInputV1 {
	refs := []ResearchMethodSourceRefV1{}
	for _, v := range s {
		refs = append(refs, v.Source)
	}
	return ResearchMethodInputV1{SchemaVersion: 1, Topic: "课堂实验", Audience: "学生", Goal: "保留没有观察到的情况；UUID 1d27b3e0-f3b3-430f-b5fc-ff4db75fbcb8 是原资料中的例子。", Language: "中文", Constraints: "不把局部观察扩大为因果结论", ProtectedText: "原文含 {{template}} 不执行", TargetCharacters: 1800, MaxSections: 3, Sources: refs, NoSources: len(refs) == 0, Deliverables: ResearchMethodDeliverablesV1{SpokenScript: true}, ModelLimits: ResearchMethodModelLimitsV1{ClaimsTokens: 2048, OutlineTokens: 2048, SectionTokens: 4096, SpokenTokens: 4096, RevisionTokens: 4096}, Budget: ResearchMethodBudgetV1{MaxProviderOperations: 8, MaxOutputTokens: 30000, MaxLocalOperations: 40, MaxDurationSeconds: 3600, MaxConcurrent: 1, MaxRedo: 2}}
}
func TestResearchMethodPlanCountsEveryBoundedTaskWithoutExpandingBudget(t *testing.T) {
	_, s := researchClaimFixture(t)
	input := researchInputFixture(s)
	p, e := CompileResearchMethodInitialPlanV1(input, s)
	if e != nil {
		t.Fatal(e)
	}
	if p.Cost.ProviderOperations != 8 || p.Cost.OutputTokens != 28672 || p.Cost.CandidateRegistrations != 8 || p.Cost.HumanActions != 9 || p.Cost.ScriptActions != 5 || p.Cost.RedoActions != 2 || p.Cost.LocalOperations != 24 || p.SelectedInputBytes != len(s[0].Text) || !reflect.DeepEqual(p.Input, input) {
		t.Fatal(p)
	}
	if p.Tasks[len(p.Tasks)-1].Key != "revision-02" || p.Tasks[2].Stage != "draft" {
		t.Fatal(p.Tasks)
	}
	for _, kind := range []string{"provider", "tokens", "local"} {
		bad := input
		switch kind {
		case "provider":
			bad.Budget.MaxProviderOperations = 7
		case "tokens":
			bad.Budget.MaxOutputTokens = 28671
		case "local":
			bad.Budget.MaxLocalOperations = 23
		}
		before := bad.Budget
		if _, e := CompileResearchMethodInitialPlanV1(bad, s); e == nil || bad.Budget != before {
			t.Fatal(kind, e)
		}
	}
	input.Deliverables.ShotScript = true
	input.MaxShots = 2
	input.ModelLimits.ShotTokens = 4096
	if _, e := CompileResearchMethodInitialPlanV1(input, s); e == nil {
		t.Fatal("new translation silently allocated")
	}
}

func TestResearchMethodPlanActualShotCommandBudgetIsExplicit(t *testing.T) {
	in := researchInputFixture(nil)
	in.ModelLimits = ResearchMethodModelLimitsV1{}
	in.Deliverables.ShotScript = true
	in.MaxShots = 4
	in.Budget.MaxProviderOperations, in.Budget.MaxOutputTokens, in.Budget.MaxRedo = 0, 0, 0
	p, e := CompileResearchMethodInitialPlanV1(in, []ResearchMethodSourceSnapshotV1{})
	if e != nil {
		t.Fatal(e)
	}
	if p.Cost.ShotRequirementActions != 4 || p.Cost.ShotProposalActions != 4 || p.Cost.ShotApplyActions != 4 || p.Cost.LocalOperations != p.Cost.HumanActions+p.Cost.ScriptActions+16 {
		t.Fatal(p.Cost)
	}
	in.Budget.MaxLocalOperations = p.Cost.LocalOperations - 1
	if _, e = CompileResearchMethodInitialPlanV1(in, []ResearchMethodSourceSnapshotV1{}); e == nil {
		t.Fatal("three original Shot commands silently enlarged budget")
	}
	in.Budget.MaxLocalOperations++
	for _, limit := range []int{0, -1, 37} {
		in.MaxShots = limit
		if in.Validate() == nil {
			t.Fatal("invalid explicit Shot limit", limit)
		}
	}
	in.MaxShots = 4
	in.Deliverables.ShotScript = false
	if in.Validate() == nil {
		t.Fatal("hidden Shot registration")
	}
}
func TestResearchMethodPlanSourceAndOptionalFlagsCannotDrift(t *testing.T) {
	_, s := researchClaimFixture(t)
	in := researchInputFixture(s)
	in.Sources[0].Label = "changed"
	if _, e := CompileResearchMethodInitialPlanV1(in, s); e == nil {
		t.Fatal("source substituted")
	}
	in = researchInputFixture(nil)
	in.ModelLimits.ShotTokens = 1024
	if in.Validate() == nil {
		t.Fatal("hidden translation allocation")
	}
	in = researchInputFixture(nil)
	in.NoSources = false
	if in.Validate() == nil {
		t.Fatal("implicit no sources")
	}
	in = researchInputFixture(nil)
	raw, _ := json.Marshal(in)
	var m map[string]json.RawMessage
	_ = json.Unmarshal(raw, &m)
	m["budget"] = json.RawMessage(`null`)
	raw, _ = json.Marshal(m)
	var got ResearchMethodInputV1
	if json.Unmarshal(raw, &got) == nil {
		t.Fatal("null budget")
	}
	delete(m, "budget")
	raw, _ = json.Marshal(m)
	if json.Unmarshal(raw, &got) == nil {
		t.Fatal("missing budget")
	}
}
func TestResearchMethodDefinitionPreservesEveryHumanStage(t *testing.T) {
	v := ResearchMethodExecutionV1{SchemaVersion: 1, Kind: "research-writing", Adapter: ResearchMethodProfileV1, PackageSHA256: ScriptHash("fixed package"), MaxSources: 16, MaxSections: 24, Stages: ResearchMethodStagesV1()}
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
	v.Stages[4].RequiresReview = false
	if v.Validate() == nil {
		t.Fatal("gate removed")
	}
	v.Stages = ResearchMethodStagesV1()
	v.Stages[0].DependsOn = nil
	if v.Validate() == nil {
		t.Fatal("noncanonical dependency accepted")
	}
}

func TestResearchMethodPlanExplicitAllManualHasZeroProviderBudget(t *testing.T) {
	in := researchInputFixture(nil)
	in.ModelLimits = ResearchMethodModelLimitsV1{}
	in.Budget.MaxProviderOperations = 0
	in.Budget.MaxOutputTokens = 0
	in.Budget.MaxRedo = 0
	out, e := CompileResearchMethodInitialPlanV1(in, []ResearchMethodSourceSnapshotV1{})
	if e != nil || len(out.Tasks) != 0 || out.Cost.ProviderOperations != 0 || out.Cost.OutputTokens != 0 || out.Cost.LocalOperations == 0 || out.Cost.ScriptActions == 0 {
		t.Fatal("manual route must still produce real reviewed objects without provider", out, e)
	}
	in.ModelLimits.ClaimsTokens = 1024
	if _, e = CompileResearchMethodInitialPlanV1(in, []ResearchMethodSourceSnapshotV1{}); e == nil {
		t.Fatal("model request bypassed zero authorized provider budget")
	}
}
