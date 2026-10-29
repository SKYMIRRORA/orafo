package creativeteam

import (
	"encoding/json"
	"fmt"
	"orafo/internal/drama"
)

type SpecialtyProfileRef struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}

// Profile and its complete task contracts are frozen in the original task.
// Neither a generic role prompt nor a newly installed profile replaces them.
type SpecialtyBinding struct {
	Ref       SpecialtyProfileRef             `json:"ref"`
	Profile   SpecialtyProfile                `json:"profile"`
	Contracts []drama.SpecialtyTaskDefinition `json:"contracts"`
}

func SpecialtyRuntimeProfile(id string) (SpecialtyBinding, error) {
	var source struct {
		SpecialtyProfiles []SpecialtyProfile `json:"specialtyProfiles"`
	}
	if err := json.Unmarshal(catalogJSON, &source); err != nil {
		return SpecialtyBinding{}, err
	}
	for _, p := range source.SpecialtyProfiles {
		if p.ID != id {
			continue
		}
		binding := SpecialtyBinding{Ref: SpecialtyProfileRef{Kind: "specialty_profile", ID: p.ID, Revision: 1}, Profile: p, Contracts: []drama.SpecialtyTaskDefinition{}}
		for _, task := range drama.SpecialtyTasks() {
			if task.ProfileID == id {
				if task.RoleID != p.PersonaID {
					return SpecialtyBinding{}, fmt.Errorf("specialty role mismatch")
				}
				binding.Contracts = append(binding.Contracts, task)
			}
		}
		if len(binding.Contracts) != 2 {
			return SpecialtyBinding{}, fmt.Errorf("specialty requires two independent registered tasks")
		}
		binding.Ref.Digest = SpecialtyBindingDigest(binding)
		return binding, nil
	}
	return SpecialtyBinding{}, fmt.Errorf("unregistered specialty profile")
}

func SpecialtyBindingDigest(binding SpecialtyBinding) string {
	binding.Ref.Digest = ""
	raw, _ := json.Marshal(binding)
	return Digest(raw)
}

func CheckSpecialtyBinding(binding *SpecialtyBinding, taskType, roleID string) error {
	definition, ok := drama.SpecialtyTask(taskType)
	if !ok || binding == nil || binding.Ref.Kind != "specialty_profile" || binding.Ref.ID != definition.ProfileID || binding.Ref.Revision != 1 || binding.Profile.ID != definition.ProfileID || binding.Profile.PersonaID != roleID || definition.RoleID != roleID || binding.Ref.Digest == "" || binding.Ref.Digest != SpecialtyBindingDigest(*binding) {
		return fmt.Errorf("fixed specialty profile, role and task do not match")
	}
	// Frozen prose may differ from a future catalog. Executable contracts must
	// still be exactly supported; unknown contracts fail closed, never migrate.
	if len(binding.Contracts) != 2 {
		return fmt.Errorf("fixed specialty needs exactly its two contracts")
	}
	seen, matched := map[string]bool{}, false
	for _, contract := range binding.Contracts {
		registered, ok := drama.SpecialtyTask(contract.TaskType)
		left, _ := json.Marshal(contract)
		right, _ := json.Marshal(registered)
		if !ok || seen[contract.TaskType] || registered.ProfileID != binding.Ref.ID || registered.RoleID != roleID || Digest(left) != Digest(right) {
			return fmt.Errorf("frozen specialty task contract is not supported")
		}
		seen[contract.TaskType] = true
		matched = matched || contract.TaskType == taskType
	}
	if !matched {
		return fmt.Errorf("frozen specialty task contract is not supported")
	}
	return nil
}

func ResolveSpecialtyProfile(ref SpecialtyProfileRef, taskType, roleID string) (SpecialtyBinding, error) {
	binding, err := SpecialtyRuntimeProfile(ref.ID)
	if err != nil {
		return SpecialtyBinding{}, err
	}
	if ref != binding.Ref {
		return SpecialtyBinding{}, fmt.Errorf("selected specialty revision changed or cannot be verified")
	}
	if err = CheckSpecialtyBinding(&binding, taskType, roleID); err != nil {
		return SpecialtyBinding{}, err
	}
	return binding, nil
}
