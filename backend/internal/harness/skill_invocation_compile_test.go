package harness

import (
	"encoding/json"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func invocationMethodFixture() Skill {
	textBudget := Budget{MaxSteps: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 600}
	imageBudget := Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 600}
	return Skill{ID: "project.method-fixture", Version: "1.0.0", Title: "两阶段协议试验", Description: "核对文稿后制作一个图像候选", Instructions: "制作目标：{{goal}}。受众：{{audience}}。", WhenNotToUse: []string{"不是已交付的核心领域方法"}, Inputs: []Variable{{Name: "audience", Type: "text", Required: true}}, Capabilities: []string{"text.generate", "image.generate"}, Outputs: []string{"outline", "picture"}, Checks: []string{"candidate_registered", "nonempty_output", "image_decode"}, Examples: []MethodExample{{Name: "normal", Goal: "一段关于海边的设定", Bindings: map[string]Binding{"audience": {Value: "成年人", Source: "user"}}, ExpectValid: true}, {Name: "missing", Goal: "", ExpectValid: false}}, Execution: &MethodExecutionV1{SchemaVersion: 1, Kind: "production-plan", Targets: []MethodTargetV1{{Key: "writing", AllowedObjectTypes: []string{"note"}}, {Key: "picture", AllowedObjectTypes: []string{"image"}}}, Stages: []MethodStageV1{{ID: "outline", Title: "核对设定", Target: "writing", RoleID: "script_editor", RoleRevision: 1, Recipe: "provider.text", Instructions: "写出一段供人审的视觉设定。", DependsOn: []string{}, TextInputs: []MethodStageTextV1{}, Output: "text_candidate", RequiresReview: true, Budget: textBudget}, {ID: "picture", Title: "制作画面", Target: "picture", RoleID: "media_producer", RoleRevision: 1, Recipe: "provider.image", Instructions: "依据明确接受的设定制作候选图。", DependsOn: []string{"outline"}, TextInputs: []MethodStageTextV1{{StageID: "outline", Output: "text_candidate"}}, Output: "image_candidate", RequiresReview: true, Budget: imageBudget}}, Results: []MethodResultV1{{Key: "outline", StageID: "outline", Output: "text_candidate"}, {Key: "picture", StageID: "picture", Output: "image_candidate"}}}}
}
func invocationRequestFixture(s Skill) SkillInvocationRequestV1 {
	return SkillInvocationRequestV1{SchemaVersion: 1, InvocationID: uuid.NewString(), BranchID: uuid.NewString(), SkillRef: methodRef(s), MethodSelection: MethodSelection{InstallID: uuid.NewString(), ExpectedRevision: 1, DependencyLockID: uuid.NewString()}, Goal: " 原话😀\n<海边> ", Bindings: map[string]Binding{"audience": {Value: "明确受众", Source: "user", Revision: 1}}, Targets: map[string]SkillInvocationTargetV1{"writing": {ObjectID: uuid.NewString(), ExpectedRevision: 2}, "picture": {ObjectID: uuid.NewString(), ExpectedRevision: 7}}, Budget: Budget{MaxSteps: 3, MaxImages: 2, MaxOutputTokens: 3000, MaxDurationSeconds: 900}, MaxConcurrent: 2}
}
func TestSkillInvocationCompilerActualStagesAndLegacy(t *testing.T) {
	for _, s := range BuiltinSkills() {
		if s.ID == "orafo.setting-image-sample" {
			continue // Its explicit multi-stage contract is covered by its builtin tests.
		}
		if s.Execution != nil || !ValidateMethod(s, nil).Valid {
			t.Fatalf("legacy changed: %s", s.ID)
		}
		if strings.Contains(string(marshal(s)), `"execution"`) {
			t.Fatal("legacy serialization changed")
		}
	}
	s := invocationMethodFixture()
	if v := ValidateMethod(s, nil); !v.Valid {
		t.Fatalf("%+v", v)
	}
	in := invocationRequestFixture(s)
	before := string(marshal(in))
	out, e := CompileSkillInvocation(s, in)
	if e != nil {
		t.Fatal(e)
	}
	if len(out.Spec.Tasks) != 2 || out.Spec.Tasks[0].Recipe != "provider.text" || out.Spec.Tasks[1].Recipe != "provider.image" || out.Spec.Tasks[0].TargetObjectID == out.Spec.Tasks[1].TargetObjectID {
		t.Fatalf("%+v", out)
	}
	if out.Spec.Tasks[1].DependsOn[0] != "outline" || out.TextInputs["picture"][0].StageID != "outline" {
		t.Fatal("missing actual handoff declaration")
	}
	if !strings.Contains(out.Spec.Tasks[0].Goal, "明确受众") || !strings.Contains(out.Spec.Tasks[0].Goal, "<海边>") {
		t.Fatal("explicit input lost")
	}
	if string(marshal(in)) != before {
		t.Fatal("mutated original request")
	}
	changed := in
	changed.Targets = map[string]SkillInvocationTargetV1{}
	json.Unmarshal(marshal(in.Targets), &changed.Targets)
	v := changed.Targets["picture"]
	v.ExpectedRevision++
	changed.Targets["picture"] = v
	newer, e := CompileSkillInvocation(s, changed)
	if e != nil {
		t.Fatal(e)
	}
	if newer.InputDigest == out.InputDigest {
		t.Fatal("revision not bound")
	}
}
func TestSkillInvocationCompilerRejectsUnsupportedOrIncompleteMethod(t *testing.T) {
	cases := map[string]func(*Skill){
		"cycle":                 func(s *Skill) { s.Execution.Stages[0].DependsOn = []string{"picture"} },
		"missing dependency":    func(s *Skill) { s.Execution.Stages[1].DependsOn = []string{} },
		"image as text":         func(s *Skill) { s.Execution.Stages[1].TextInputs[0].Output = "image_candidate" },
		"unknown target":        func(s *Skill) { s.Execution.Stages[1].Target = "undeclared" },
		"implicit tool":         func(s *Skill) { s.Tools = []string{"memory.search"} },
		"unsupported recipe":    func(s *Skill) { s.Execution.Stages[1].Recipe = "provider.video" },
		"missing human gate":    func(s *Skill) { s.Execution.Stages[0].RequiresReview = false },
		"extra capability":      func(s *Skill) { s.Capabilities = append(s.Capabilities, "video.generate") },
		"unresolved media slot": func(s *Skill) { s.Inputs[0].Type = "image-ref" },
		"unknown output":        func(s *Skill) { s.Execution.Results[1].Output = "text_candidate" },
		"template undeclared":   func(s *Skill) { s.Execution.Stages[1].Instructions = "{{secret}}" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s := invocationMethodFixture()
			change(&s)
			if _, e := CompileSkillInvocation(s, invocationRequestFixture(s)); e == nil {
				t.Fatal("accepted invalid method")
			}
		})
	}
}
func TestSkillInvocationCompilerRejectsMissingInputsAndExcessBudget(t *testing.T) {
	s := invocationMethodFixture()
	cases := map[string]func(*SkillInvocationRequestV1){
		"missing required": func(in *SkillInvocationRequestV1) { delete(in.Bindings, "audience") },
		"extra binding":    func(in *SkillInvocationRequestV1) { in.Bindings["secret"] = Binding{Value: "injected"} },
		"missing target":   func(in *SkillInvocationRequestV1) { delete(in.Targets, "picture") },
		"different method": func(in *SkillInvocationRequestV1) { in.SkillRef = "other@1.0.0" },
		"bad id":           func(in *SkillInvocationRequestV1) { in.InvocationID = "not-an-id" },
		"not enough steps": func(in *SkillInvocationRequestV1) { in.Budget.MaxSteps = 1 },
		"unclaimed audio":  func(in *SkillInvocationRequestV1) { in.Budget.MaxAudio = 1 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			in := invocationRequestFixture(s)
			change(&in)
			if _, e := CompileSkillInvocation(s, in); e == nil {
				t.Fatal("accepted invalid input")
			}
		})
	}
}
