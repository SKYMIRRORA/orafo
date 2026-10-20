package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

var methodSlotName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,79}$`)

func validateMethodExecution(skill Skill) error {
	if skill.DomainExecution != nil {
		return errors.New("METHOD_DOMAIN_INVOCATION_REQUIRED")
	}
	x := skill.Execution
	if skill.DomainExecution != nil || x == nil || x.SchemaVersion != 1 || x.Kind != "production-plan" {
		return errors.New("METHOD_EXECUTION_UNSUPPORTED")
	}
	if len(x.Stages) < 2 || len(x.Stages) > 16 || len(x.Targets) < 1 || len(x.Targets) > 16 || len(x.Results) < 1 || len(x.Results) > 16 {
		return errors.New("METHOD_EXECUTION_SIZE")
	}
	// A stage cannot silently inherit the old dynamic tool or step grammar.
	if len(skill.Tools) != 0 || len(skill.Steps) != 0 {
		return errors.New("METHOD_EXECUTION_TOOL_OR_STEP_UNSUPPORTED")
	}
	targets := map[string]bool{}
	for _, t := range x.Targets {
		if !methodSlotName.MatchString(t.Key) || targets[t.Key] || len(t.AllowedObjectTypes) == 0 {
			return errors.New("METHOD_TARGET_INVALID")
		}
		types := map[string]bool{}
		for _, v := range t.AllowedObjectTypes {
			if strings.TrimSpace(v) == "" || types[v] {
				return errors.New("METHOD_TARGET_TYPE_INVALID")
			}
			types[v] = true
		}
		targets[t.Key] = true
	}
	inputs := map[string]bool{}
	for _, v := range skill.Inputs {
		if !methodSlotName.MatchString(v.Name) || v.Name == "goal" || inputs[v.Name] {
			return errors.New("METHOD_INPUT_INVALID")
		}
		switch v.Type {
		case "text", "enum", "number-with-unit", "boolean":
		default:
			return errors.New("METHOD_INPUT_RESOLVER_UNAVAILABLE")
		}
		if v.Default != nil {
			if e := ValidateBinding(v, *v.Default); e != nil {
				return fmt.Errorf("METHOD_INPUT_DEFAULT_INVALID: %s: %w", v.Name, e)
			}
			if _, e := json.Marshal(v.Default); e != nil {
				return fmt.Errorf("METHOD_INPUT_DEFAULT_INVALID: %s", v.Name)
			}
		}
		inputs[v.Name] = true
	}
	stages := map[string]MethodStageV1{}
	capabilities := map[string]bool{}
	checks := map[string]bool{"candidate_registered": true}
	for _, s := range x.Stages {
		if s.ImageContext != "" && (s.ImageContext != "accepted-text-v1" || s.Recipe != "provider.image" || len(s.TextInputs) == 0) {
			return errors.New("METHOD_IMAGE_CONTEXT_UNSUPPORTED")
		}
		if e := validateProductionImageSize(s.Recipe, s.Size); e != nil {
			return e
		}
		if !methodSlotName.MatchString(s.ID) || stages[s.ID].ID != "" || strings.TrimSpace(s.Title) == "" || len(s.Title) > 600 || !targets[s.Target] || !s.RequiresReview || strings.TrimSpace(s.Instructions) == "" || len(s.Instructions) > 16000 {
			return errors.New("METHOD_STAGE_INVALID")
		}
		if s.RoleRevision != 1 {
			return errors.New("METHOD_ROLE_REVISION_UNSUPPORTED")
		}
		switch s.Recipe {
		case "provider.text":
			if s.RoleID != "script_editor" || s.Output != "text_candidate" || s.Budget.MaxImages != 0 {
				return errors.New("METHOD_STAGE_OUTPUT_MISMATCH")
			}
			capabilities["text.generate"] = true
			checks["nonempty_output"] = true
		case "provider.image":
			if s.RoleID != "media_producer" || s.Output != "image_candidate" || s.Budget.MaxImages != 1 {
				return errors.New("METHOD_STAGE_OUTPUT_MISMATCH")
			}
			capabilities["image.generate"] = true
			checks["image_decode"] = true
		default:
			return errors.New("METHOD_STAGE_RECIPE_UNSUPPORTED")
		}
		if e := s.Budget.Validate(); e != nil {
			return e
		}
		if s.Budget.MaxSteps != 1 || s.Budget.MaxAudio != 0 || s.Budget.MaxVideos != 0 {
			return errors.New("METHOD_STAGE_SINGLE_OPERATION_REQUIRED")
		}
		for _, template := range []string{s.Instructions, skill.Instructions} {
			for _, m := range variablePattern.FindAllStringSubmatch(template, -1) {
				if m[1] != "goal" && !inputs[m[1]] {
					return fmt.Errorf("METHOD_UNDECLARED_INPUT: %s", m[1])
				}
			}
		}
		stages[s.ID] = s
	}
	exact := func(values []string, want map[string]bool) bool {
		if len(values) != len(want) {
			return false
		}
		seen := map[string]bool{}
		for _, v := range values {
			if !want[v] || seen[v] {
				return false
			}
			seen[v] = true
		}
		return true
	}
	if !exact(skill.Capabilities, capabilities) || !exact(skill.Checks, checks) {
		return errors.New("METHOD_EXECUTION_CAPABILITIES_OR_CHECKS_MISMATCH")
	}
	visited := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if visited[id] == 1 {
			return errors.New("METHOD_STAGE_CYCLE")
		}
		if visited[id] == 2 {
			return nil
		}
		visited[id] = 1
		s := stages[id]
		deps := map[string]bool{}
		for _, dep := range s.DependsOn {
			if stages[dep].ID == "" || deps[dep] {
				return errors.New("METHOD_DEPENDENCY_INVALID")
			}
			deps[dep] = true
			if e := visit(dep); e != nil {
				return e
			}
		}
		consumed := map[string]bool{}
		for _, binding := range s.TextInputs {
			if !deps[binding.StageID] || consumed[binding.StageID] || binding.Output != "text_candidate" || stages[binding.StageID].Output != binding.Output {
				return errors.New("METHOD_TEXT_HANDOFF_INVALID")
			}
			consumed[binding.StageID] = true
		}
		visited[id] = 2
		return nil
	}
	for _, s := range x.Stages {
		if e := visit(s.ID); e != nil {
			return e
		}
	}
	resultKeys := map[string]bool{}
	for _, r := range x.Results {
		if !methodSlotName.MatchString(r.Key) || resultKeys[r.Key] || stages[r.StageID].ID == "" || stages[r.StageID].Output != r.Output {
			return errors.New("METHOD_RESULT_INVALID")
		}
		resultKeys[r.Key] = true
	}
	if !exact(skill.Outputs, resultKeys) {
		return errors.New("METHOD_RESULT_KEYS_MISMATCH")
	}
	return nil
}

func compileSkillStage(skill Skill, stage MethodStageV1, goal string, bindings map[string]Binding) (string, error) {
	known := map[string]bool{}
	for _, v := range skill.Inputs {
		known[v.Name] = true
	}
	for k := range bindings {
		if !known[k] {
			return "", fmt.Errorf("METHOD_UNDECLARED_INPUT: %s", k)
		}
	}
	if strings.TrimSpace(goal) == "" || len(goal) > 8000 {
		return "", errors.New("GOAL_REQUIRED_OR_TOO_LONG")
	}
	resolved := map[string]Binding{}
	for key, value := range bindings {
		resolved[key] = value
	}
	// Defaults are frozen method material, visible in preview.DependencyLock.Skill.
	// Presence, rather than truthiness, preserves explicit false, zero and empty text.
	for _, v := range skill.Inputs {
		if _, present := resolved[v.Name]; !present && v.Default != nil {
			value := *v.Default
			value.Source = "method-default:" + methodRef(skill) + "#" + v.Name
			value.Revision, value.Locked = 1, true
			resolved[v.Name] = value
		}
	}
	resolved["goal"] = Binding{Value: goal, Source: "invocation.goal", Revision: 1, Locked: true}
	variables := append(append([]Variable{}, skill.Inputs...), Variable{Name: "goal", Type: "text", Required: true})
	p := PromptDefinition{ID: skill.ID + ".stage." + stage.ID, Version: 1, Variables: variables, Bindings: resolved, Sections: []Section{
		{ID: "method-instructions", Role: "user", Content: skill.Instructions, Required: true},
		{ID: "stage-instructions", Role: "user", Content: stage.Instructions, Required: true},
	}}
	render, e := Compile(p, goal, nil, 24000)
	if e != nil {
		return "", e
	}
	// This bounded representation contains only user-authored scalar data. Actual
	// accepted artifact text is loaded and source-mapped later, never supplied here.
	parts := []string{}
	visualMessages := map[int]bool{}
	for _, source := range render.Sources {
		if source.Source == "stage-instructions" && source.Variable == "" {
			visualMessages[source.MessageIndex] = true
		}
	}
	for i, message := range render.Messages {
		// This opt-in published contract sends only the image stage's declared
		// visual instructions plus verified accepted text. The overall goal and
		// method execution rules remain in the durable admission, not the image.
		if stage.ImageContext == "accepted-text-v1" && !visualMessages[i] {
			continue
		}
		parts = append(parts, message.Content)
	}
	compiled := strings.Join(parts, "\n\n")
	if len(compiled) > 8000 {
		return "", errors.New("METHOD_STAGE_CONTEXT_TOO_LARGE")
	}
	return compiled, nil
}

func CompileSkillInvocation(skill Skill, in SkillInvocationRequestV1) (SkillInvocationCompilationV1, error) {
	out := SkillInvocationCompilationV1{}
	if e := validateMethodExecution(skill); e != nil {
		return out, e
	}
	if in.SchemaVersion != 1 || in.SkillRef != methodRef(skill) || in.MethodSelection.ExpectedRevision < 1 {
		return out, errors.New("METHOD_INVOCATION_IDENTITY_INVALID")
	}
	for _, id := range []string{in.InvocationID, in.BranchID, in.MethodSelection.InstallID, in.MethodSelection.DependencyLockID} {
		if _, e := uuid.Parse(id); e != nil {
			return out, errors.New("METHOD_INVOCATION_IDENTITY_INVALID")
		}
	}
	if len(in.Targets) != len(skill.Execution.Targets) {
		return out, errors.New("METHOD_TARGETS_REQUIRED")
	}
	for _, target := range skill.Execution.Targets {
		v, ok := in.Targets[target.Key]
		if !ok || v.ExpectedRevision < 1 {
			return out, errors.New("METHOD_TARGETS_REQUIRED")
		}
		if _, e := uuid.Parse(v.ObjectID); e != nil {
			return out, e
		}
	}
	if e := in.Budget.Validate(); e != nil {
		return out, e
	}
	if in.Budget.MaxAudio != 0 || in.Budget.MaxVideos != 0 {
		return out, errors.New("METHOD_BUDGET_CAPABILITY_MISMATCH")
	}
	spec := ProductionSpec{Goal: in.Goal, MaxConcurrent: in.MaxConcurrent, Budget: in.Budget, Tasks: []ProductionTaskSpec{}}
	bindings := map[string][]MethodStageTextV1{}
	for _, stage := range skill.Execution.Stages {
		goal, e := compileSkillStage(skill, stage, in.Goal, in.Bindings)
		if e != nil {
			return out, e
		}
		spec.Tasks = append(spec.Tasks, ProductionTaskSpec{Size: stage.Size, LocalID: stage.ID, RoleID: stage.RoleID, RoleRevision: stage.RoleRevision, Recipe: stage.Recipe, TargetObjectID: in.Targets[stage.Target].ObjectID, Goal: goal, DependsOn: append([]string{}, stage.DependsOn...), RequiresReview: true, Budget: stage.Budget})
		bindings[stage.ID] = append([]MethodStageTextV1{}, stage.TextInputs...)
	}
	if e := spec.Validate(); e != nil {
		return out, e
	}
	return SkillInvocationCompilationV1{SchemaVersion: 1, SkillHash: methodSkillHash(skill), InputDigest: imageHash(marshal(in)), Spec: spec, TextInputs: bindings, Results: append([]MethodResultV1{}, skill.Execution.Results...)}, nil
}

func validatePipelineMethod(skill Skill, capabilities []gateway.Capability) MethodValidation {
	r := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_validation_only"}
	check := func(name string, e error) {
		passed := e == nil
		message := "通过"
		if e != nil {
			r.Valid = false
			message = e.Error()
		}
		r.Checks = append(r.Checks, ValidationCheck{name, passed, message})
	}
	if strings.TrimSpace(skill.Title) == "" || !semver.MatchString(skill.Version) || strings.TrimSpace(skill.Description) == "" || strings.TrimSpace(skill.Instructions) == "" || len(skill.WhenNotToUse) == 0 {
		check("method-metadata", errors.New("METHOD_METADATA_REQUIRED"))
	}
	e := validateMethodExecution(skill)
	check("production-execution-contract", e)
	normal, negative := false, false
	if e == nil {
		for _, ex := range skill.Examples {
			if ex.ExpectValid {
				normal = true
			} else {
				negative = true
			}
			var compileError error
			for _, s := range skill.Execution.Stages {
				if _, err := compileSkillStage(skill, s, ex.Goal, ex.Bindings); err != nil {
					compileError = err
					break
				}
			}
			if (compileError == nil) != ex.ExpectValid {
				check("example:"+ex.Name, errors.New("METHOD_EXAMPLE_EXPECTATION_MISMATCH"))
			} else {
				check("example:"+ex.Name, nil)
			}
		}
	}
	if !normal || !negative {
		check("regression-cases", errors.New("METHOD_NORMAL_AND_NEGATIVE_EXAMPLES_REQUIRED"))
	}
	for _, required := range skill.Capabilities {
		found := false
		for _, cap := range capabilities {
			if cap.ID == required && cap.Available {
				found = true
			}
		}
		if !found {
			r.MissingCapabilities = append(r.MissingCapabilities, required)
		}
	}
	return r
}
