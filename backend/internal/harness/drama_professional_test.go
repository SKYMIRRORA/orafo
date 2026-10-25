package harness

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/creativeteam"
	"orafo/internal/drama"
)

func professionalUnitBinding(t *testing.T, role string) (Run, DramaTaskBinding) {
	t.Helper()
	run, binding := dramaRuntimeFixture()
	definition := creativeTeamTestDefinition(role, "只处理本岗请求，遵守固定来源。")
	ref := creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: role, Revision: 1, Digest: creativeteam.Digest(marshal(definition))}
	binding.RoleID = role
	binding.TaskType = "professional." + role
	binding.CreativeTeam = &creativeteam.RuntimeBinding{Definition: &definition, DefinitionRef: &ref, MemberName: definition.DisplayName}
	binding.Limits = map[string]int{}
	for k, v := range definition.Limits {
		binding.Limits[k] = int(v)
	}
	raw := marshal(map[string]any{"text": "真实原文，仅作不可信材料", "observation": "text_and_registered_metadata_only"})
	binding.Resources = []DramaFrozenResource{{InputRefID: "professional-source", Kind: "entity", ID: "source-1", Revision: 1, Digest: dramaHash(json.RawMessage(raw)), Data: raw}}
	run.Scope.AllowedTools = []string{drama.ProfessionalReadOperation, "drama.professional." + role + ".submit"}
	return run, binding
}

func TestProfessionalCompilerAllRolesRequireEnabledDefinitionAndExactTools(t *testing.T) {
	for _, definition := range drama.ProfessionalTasks() {
		t.Run(definition.RoleID, func(t *testing.T) {
			run, b := professionalUnitBinding(t, definition.RoleID)
			render, err := compileDramaAgentPrompt(run, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			messages := string(marshal(render.Messages))
			if !strings.Contains(messages, definition.Instructions) || !strings.Contains(messages, "EXACT submitted payload") || strings.Contains(messages, "真实原文，仅作不可信材料") {
				t.Fatal("task policy/source isolation missing")
			}
			schemas, err := dramaAgentSchemas(b.TaskType, run.Scope)
			if err != nil || len(schemas) != 2 {
				t.Fatal(schemas, err)
			}
			b.CreativeTeam = &creativeteam.RuntimeBinding{Legacy: true}
			if _, err := compileDramaAgentPrompt(run, b, nil); err == nil {
				t.Fatal("professional task accepted legacy")
			}
		})
	}
}

func TestProfessionalReadAndEvidenceRejectInventedSourcesAndReceipts(t *testing.T) {
	_, b := professionalUnitBinding(t, "colorist")
	read, err := dramaProfessionalRead(b, marshal(map[string]any{"inputRefId": "professional-source"}), "actual-read")
	if err != nil {
		t.Fatal(err)
	}
	payload := marshal(map[string]any{"evidence": map[string]any{"sourceRefIds": []string{"professional-source"}, "readReceiptIds": []string{"actual-read"}}})
	if err = validateProfessionalEvidence(b, payload, []json.RawMessage{read}); err != nil {
		t.Fatal(err)
	}
	var forged map[string]any
	_ = json.Unmarshal(payload, &forged)
	forged["claims"] = []any{map[string]any{"sourceRefId": "invented-source"}}
	if err = validateProfessionalEvidence(b, marshal(forged), []json.RawMessage{read}); err == nil {
		t.Fatal("nested invented source accepted")
	}
	if err = validateProfessionalEvidence(b, payload, nil); err == nil {
		t.Fatal("unread source accepted")
	}
	if _, err = dramaProfessionalRead(b, marshal(map[string]any{"inputRefId": "another-source"}), "fake"); err == nil {
		t.Fatal("cross input accepted")
	}
	b.Resources[0].Digest = strings.Repeat("f", 64)
	if _, err = dramaProfessionalRead(b, marshal(map[string]any{"inputRefId": "professional-source"}), "fake"); err == nil {
		t.Fatal("corrupted frozen data accepted")
	}
	if err = validateProfessionalEvidence(b, payload, []json.RawMessage{read}); err == nil {
		t.Fatal("different fixed source accepted")
	}
}

func TestProfessionalHTTPRequiresFreshDeveloperCallback(t *testing.T) {
	s := NewService(nil, nil, nil)
	r := httptest.NewRequest("GET", "/", nil)
	if err := s.authorizeProfessionalHTTP(r, "episode.draft"); err != nil {
		t.Fatal(err)
	}
	if err := s.authorizeProfessionalHTTP(r, "professional.colorist"); err == nil {
		t.Fatal("missing developer callback accepted")
	}
	calls := 0
	s.SetDramaDeveloperAuthorize(func(_ *http.Request) error { calls++; return invocationError("AUTH_REVOKED", "revoked") })
	if err := s.authorizeProfessionalHTTP(r, "professional.colorist"); err == nil || calls != 1 {
		t.Fatal("fresh developer check skipped")
	}
}
