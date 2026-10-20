package harness

import (
	"encoding/json"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func TestResearchMethodBuiltinActualContractAndExclusiveExecution(t *testing.T) {
	s, e := ResolveSkill("orafo.research-draft@2.0.0")
	if e != nil {
		t.Fatal(e)
	}
	if s.Execution != nil || s.DomainExecution == nil || s.DomainExecution.Research == nil || len(s.Tools) != 0 || len(s.Steps) != 0 || s.Verification != "adapter_implemented_live_unverified" {
		t.Fatal("domain method gained generic execution or claimed live quality")
	}
	if s.DomainExecution.Research.PackageSHA256 != domain.ScriptHash(string(researchMethodPackageV2)) || !ValidateMethod(s, nil).Valid {
		t.Fatal("actual fixed contract invalid")
	}
	var contract struct {
		SchemaVersion int      `json:"schemaVersion"`
		Kind          string   `json:"kind"`
		Version       string   `json:"version"`
		Adapter       string   `json:"adapter"`
		Stages        []string `json:"stages"`
	}
	if e = json.Unmarshal(researchMethodPackageV2, &contract); e != nil || contract.SchemaVersion != 1 || contract.Kind != "research-writing" || contract.Version != "2.0.0" || contract.Adapter != domain.ResearchMethodProfileV1 || !reflect.DeepEqual(contract.Stages, []string{"sources", "claims", "outline", "draft", "check-translate", "package"}) {
		t.Fatal(contract, e)
	}
	if _, e = CompileSkillInvocation(s, SkillInvocationRequestV1{}); e == nil {
		t.Fatal("research admitted through legacy G01")
	}
	old, e := ResolveSkill("orafo.research-draft@1.0.0")
	if e != nil || methodSkillHash(old) != "59410934b89ea03a73ca7df892543c84e4c5242e05a2c865e7cff2b68f8af58d" {
		t.Fatal("original source changed", e)
	}
	prior, e := ResolveSkill("orafo.research-draft@1.0.1")
	if e != nil || prior.DomainExecution != nil || old.DomainExecution != nil {
		t.Fatal("old draft silently became domain workflow", e)
	}
	bad := s
	bad.DomainExecution = &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "character-package", Research: s.DomainExecution.Research}
	if ValidateMethod(bad, nil).Valid {
		t.Fatal("cross-profile contract accepted")
	}
}
