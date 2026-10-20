package harness

import (
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

func TestCharacterMethodBuiltinFrozenActualPackageContract(t *testing.T) {
	skill, e := ResolveSkill("orafo.character-package@1.0.0")
	if e != nil {
		t.Fatal(e)
	}
	if skill.Execution != nil || skill.DomainExecution == nil || skill.DomainExecution.Character == nil || len(skill.Tools) != 0 || len(skill.Steps) != 0 {
		t.Fatal("character fell back to arbitrary runtime execution")
	}
	if skill.DomainExecution.Character.PackageSHA256 != domain.ScriptHash(string(characterMethodPackageV1)) {
		t.Fatal("builtin is not pinned to actual embedded package bytes")
	}
	var contract struct {
		SchemaVersion int      `json:"schemaVersion"`
		Adapter       string   `json:"adapter"`
		Size          string   `json:"size"`
		Stages        []string `json:"stages"`
	}
	if e = json.Unmarshal(characterMethodPackageV1, &contract); e != nil || contract.SchemaVersion != 1 || contract.Adapter != domain.CharacterMethodProfileV1 || contract.Size != "1024x1024" || len(contract.Stages) != 6 {
		t.Fatal(contract, e)
	}
	if !ValidateMethod(skill, nil).Valid {
		t.Fatal("actual builtin invalid")
	}
	bad := skill
	bad.DomainExecution = &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "story-short", Character: skill.DomainExecution.Character}
	if ValidateMethod(bad, nil).Valid {
		t.Fatal("character content admitted under wrong profile")
	}
	if _, e = CompileSkillInvocation(skill, SkillInvocationRequestV1{}); e == nil {
		t.Fatal("character allowed legacy G01 execution path")
	}
}
