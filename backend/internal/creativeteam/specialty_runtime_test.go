package creativeteam

import (
	"encoding/json"
	"orafo/internal/drama"
	"testing"
)

func TestSpecialtyProfileFixedSelectionAndOriginalSnapshot(t *testing.T) {
	for _, task := range drama.SpecialtyTasks() {
		binding, err := SpecialtyRuntimeProfile(task.ProfileID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = ResolveSpecialtyProfile(binding.Ref, task.TaskType, task.RoleID); err != nil {
			t.Fatal(err)
		}
		changed := binding.Ref
		changed.Revision++
		if _, err = ResolveSpecialtyProfile(changed, task.TaskType, task.RoleID); err == nil {
			t.Fatal("silently replaced selected profile revision")
		}
		if _, err = ResolveSpecialtyProfile(binding.Ref, "professional."+task.RoleID, task.RoleID); err == nil {
			t.Fatal("profile borrowed old generic task")
		}
		binding.Profile.ProfessionalPrompt += " Original frozen prose remains explicit."
		if CheckSpecialtyBinding(&binding, task.TaskType, task.RoleID) == nil {
			t.Fatal("tampered snapshot kept old digest")
		}
		binding.Ref.Digest = SpecialtyBindingDigest(binding)
		if err = CheckSpecialtyBinding(&binding, task.TaskType, task.RoleID); err != nil {
			t.Fatal("explicit original snapshot cannot be read independently of latest catalog prose", err)
		}
		binding.Contracts = append(binding.Contracts, binding.Contracts[0])
		binding.Ref.Digest = SpecialtyBindingDigest(binding)
		if CheckSpecialtyBinding(&binding, task.TaskType, task.RoleID) == nil {
			t.Fatal("unknown or duplicate frozen contract was accepted")
		}
	}
}

func TestSpecialtyTasksCannotBeSavedAsGenericRecipeSlots(t *testing.T) {
	for _, task := range drama.SpecialtyTasks() {
		var recipe Recipe
		for _, template := range Catalog().RecipeTemplates {
			if template.WorkType != "short_drama" {
				recipe = template
				break
			}
		}
		p, ok := PersonaByID(task.RoleID)
		if !ok {
			t.Fatal(task.RoleID)
		}
		raw, _ := json.Marshal(p.Definition)
		recipe.Slots = []Slot{{SlotID: "specialty_slot", PersonaID: task.RoleID, MemberName: p.Name, DefinitionRef: Ref{DefinitionKind, task.RoleID, 1, Digest(raw)}, TaskTypes: []string{task.TaskType}, HandoffStrategy: "accepted_only"}}
		report := ValidateRecipe(recipe)
		found := false
		for _, issue := range report.Issues {
			if issue.Code == "specialty_requires_explicit_entry" {
				found = true
			}
		}
		if report.Valid || !found {
			t.Fatal("independent specialty saved as generic recipe", task.TaskType, report)
		}
	}
}
