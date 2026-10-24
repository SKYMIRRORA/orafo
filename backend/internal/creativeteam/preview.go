package creativeteam

import (
	"encoding/json"
	"fmt"
)

// PreviewDocument is a deterministic assembly preview, never a model call,
// semantic quality evaluation, task, candidate, approval or billable action.
func PreviewDocument(in PreviewInput) (Preview, error) {
	raw, err := Normalize(in.Kind, in.Key, in.Document)
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Kind: in.Kind, Key: in.Key, Digest: Digest(raw), PublicPolicy: PublicPolicy, TaskTypes: []string{}, OperationIDs: []string{}, Slots: []Slot{}, ModelCalled: false, Evidence: "structural_and_synthetic_assembly_only"}
	if in.Kind == DefinitionKind {
		var d Definition
		json.Unmarshal(raw, &d)
		p.Report = ValidateDefinition(d)
		p.ProfessionalPrompt = d.ProfessionalPrompt
		p.TaskTypes = TaskTypes(d)
		p.OperationIDs = d.OperationIDs
		p.ContextPolicy = &d.ContextPolicy
		assembled := 0
		for _, tt := range p.TaskTypes {
			if CheckTask(d, tt) == nil {
				assembled++
			}
		}
		if assembled == 0 {
			p.Report.Add("no_executable_task", "operationIds", "零模型试装配未找到具备全部必需工具的已注册任务", false)
		}
		if in.TaskType != "" {
			if e := CheckTask(d, in.TaskType); e != nil {
				p.Report.Add("task_assembly_failed", "taskType", e.Error(), false)
			}
		}
	} else if in.Kind == RecipeKind {
		var d Recipe
		json.Unmarshal(raw, &d)
		p.Report = ValidateRecipe(d)
		p.Slots = d.Slots
		for _, s := range d.Slots {
			p.TaskTypes = append(p.TaskTypes, s.TaskTypes...)
		}
	} else {
		return Preview{}, fmt.Errorf("invalid kind")
	}
	return p, nil
}
