package harness

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func dramaPlanTestProposal() DramaTaskPlanProposal {
	return DramaTaskPlanProposal{SchemaVersion: 1, ProjectID: uuid.NewString(), BranchID: uuid.NewString(), TargetObjectID: uuid.NewString(), ExpectedObjectRevision: 1, Goal: "写一集并独立审阅候选", Steps: []DramaTaskPlanStep{{LocalID: "draft", TaskType: "episode.draft", Goal: "形成待审候选", DependsOn: []string{}}, {LocalID: "review", TaskType: "script.audit", Goal: "独立检查可拍性", DependsOn: []string{"draft"}}}}
}

func TestDramaTaskPlanFiniteGraphAndStrictUntrustedInput(t *testing.T) {
	if err := validateDramaTaskPlanProposal(dramaPlanTestProposal()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*DramaTaskPlanProposal)
	}{
		{"schema", func(p *DramaTaskPlanProposal) { p.SchemaVersion = 2 }},
		{"unsafe_revision", func(p *DramaTaskPlanProposal) { p.ExpectedObjectRevision = 9007199254740992 }},
		{"no_steps", func(p *DramaTaskPlanProposal) { p.Steps = nil }},
		{"too_many", func(p *DramaTaskPlanProposal) { p.Steps = make([]DramaTaskPlanStep, 17) }},
		{"blank_goal", func(p *DramaTaskPlanProposal) { p.Goal = " \n" }},
		{"utf8_bytes", func(p *DramaTaskPlanProposal) { p.Goal = strings.Repeat("字", 2667) }},
		{"nul", func(p *DramaTaskPlanProposal) { p.Steps[0].Goal = "a\x00b" }},
		{"duplicate", func(p *DramaTaskPlanProposal) { p.Steps[1].LocalID = "draft" }},
		{"local_id", func(p *DramaTaskPlanProposal) { p.Steps[0].LocalID = "01/../draft" }},
		{"unknown_dependency", func(p *DramaTaskPlanProposal) { p.Steps[0].DependsOn = []string{"missing"} }},
		{"duplicate_dependency", func(p *DramaTaskPlanProposal) { p.Steps[1].DependsOn = []string{"draft", "draft"} }},
		{"cycle", func(p *DramaTaskPlanProposal) { p.Steps[0].DependsOn = []string{"review"} }},
		{"self", func(p *DramaTaskPlanProposal) { p.Steps[0].DependsOn = []string{"draft"} }},
		{"null_dependencies", func(p *DramaTaskPlanProposal) { p.Steps[0].DependsOn = nil }},
		{"unscoped_output", func(p *DramaTaskPlanProposal) {
			p.Steps[0].OutputRef = &DramaTaskPlanOutputRef{TaskID: uuid.NewString(), Generation: 1, ArtifactID: uuid.NewString()}
		}},
		{"plan_without_cas", func(p *DramaTaskPlanProposal) { p.PlanID = uuid.NewString() }},
		{"repeated_task_proof", func(p *DramaTaskPlanProposal) {
			p.PlanID = uuid.NewString()
			p.ExpectedPlanRevision = 1
			ref := &DramaTaskPlanOutputRef{TaskID: uuid.NewString(), Generation: 1, ArtifactID: uuid.NewString()}
			p.Steps[0].OutputRef = ref
			p.Steps[1].OutputRef = ref
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := dramaPlanTestProposal()
			tc.mutate(&p)
			if validateDramaTaskPlanProposal(p) == nil {
				t.Fatal("unsafe proposal accepted")
			}
		})
	}
	p := dramaPlanTestProposal()
	p.Goal = strings.Repeat("字", 2666) + "ab"
	if err := validateDramaTaskPlanProposal(p); err != nil {
		t.Fatal("8000-byte boundary", err)
	}
	for _, body := range []string{`{"schemaVersion":1,"actorId":"forged"}`, `{"schemaVersion":1,"schemaVersion":1}`, `{"steps":[],"approveTextCalls":8}`, `{} {}`} {
		var proposal DramaTaskPlanProposal
		if decodeDramaHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(body)), &proposal) == nil {
			t.Fatal("unsafe HTTP accepted", body)
		}
	}
}

func TestDramaTaskPlanSelectionBindsExactIntentWithoutApproval(t *testing.T) {
	p := dramaPlanTestProposal()
	in := dramaE2EPrepare(p.TargetObjectID, "episode.draft")
	in.Goal = p.Steps[0].Goal
	in.PlanSelection = &DramaTaskPlanSelection{Proposal: p, SelectedLocalID: "draft", ValidationDigest: strings.Repeat("a", 64)}
	if err := validateDramaTaskPlanSelection(in); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*DramaPrepareRequest){
		func(r *DramaPrepareRequest) { r.Goal += " silently changed" },
		func(r *DramaPrepareRequest) { r.TaskType = "episode.revise" },
		func(r *DramaPrepareRequest) { r.TargetObjectID = uuid.NewString() },
		func(r *DramaPrepareRequest) { r.ExpectedObjectRevision++ },
		func(r *DramaPrepareRequest) { r.ReplaceTaskID = uuid.NewString() },
	} {
		clone := in
		change(&clone)
		if validateDramaTaskPlanSelection(clone) == nil {
			t.Fatal("changed selected intent accepted", clone)
		}
	}
	scope := Scope{WorkspaceID: uuid.NewString(), ActorID: uuid.NewString(), ProjectID: p.ProjectID, BranchID: p.BranchID}
	original := dramaTaskPlanIntentDigest(scope, p)
	p.PlanID = uuid.NewString()
	p.ExpectedPlanRevision = 2
	p.ExpectedObjectRevision = 2
	p.Steps[0].OutputRef = &DramaTaskPlanOutputRef{TaskID: uuid.NewString(), Generation: 1, ArtifactID: uuid.NewString()}
	if dramaTaskPlanIntentDigest(scope, p) != original {
		t.Fatal("actual output attachment changed intent")
	}
	p.Steps[1].Goal += "changed"
	if dramaTaskPlanIntentDigest(scope, p) == original {
		t.Fatal("changed goal kept intent")
	}
	var roundtrip DramaTaskPlanSelection
	if err := json.Unmarshal(marshal(in.PlanSelection), &roundtrip); err != nil || roundtrip.SelectedLocalID != "draft" {
		t.Fatal("selection roundtrip", err)
	}
}
