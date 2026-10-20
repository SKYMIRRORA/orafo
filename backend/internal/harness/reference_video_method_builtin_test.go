package harness

import (
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

func TestReferenceVideoExecutionFixedMethodContract(t *testing.T) {
	s := ReferenceVideoMethodDefinitionV1()
	if !ValidateMethod(s, nil).Valid || s.DomainExecution.ReferenceVideo == nil || len(s.Capabilities) != 0 {
		t.Fatal("local method contract", s)
	}
	b := marshal(s)
	var decoded Skill
	if e := json.Unmarshal(b, &decoded); e != nil || string(marshal(decoded)) != string(b) {
		t.Fatal("exact definition", e)
	}
	decoded.DomainExecution.ReferenceVideo.MaxWallSeconds = 91
	if ValidateMethod(decoded, nil).Valid {
		t.Fatal("unsupported budget accepted")
	}
	s = ReferenceVideoMethodDefinitionV1()
	s.Capabilities = []string{"image.generate"}
	if ValidateMethod(s, nil).Valid {
		t.Fatal("silent provider authorization")
	}
	ref := ReferenceVideoMethodSelectionV1{SkillRef: "orafo.reference-video@1.0.0", MethodSelection: MethodSelection{InstallID: domain.ID(), ExpectedRevision: 1, DependencyLockID: domain.ID()}}
	base := string(marshal(ref))
	for _, raw := range []string{base[:len(base)-1] + `,"secret":true}`, `{"skillRef":"orafo.reference-video@1.0.0","methodSelection":{"installId":"` + ref.MethodSelection.InstallID + `","dependencyLockId":"` + ref.MethodSelection.DependencyLockID + `"}}`, `{"skillRef":"x","methodSelection":null}`} {
		var v ReferenceVideoMethodSelectionV1
		if json.Unmarshal([]byte(raw), &v) == nil {
			t.Fatal("accepted nonclosed method", raw)
		}
	}
}
