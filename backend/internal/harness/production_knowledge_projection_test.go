package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

func TestKnowledgePreparePolicyChangesFixedDigestWithoutProfessionalLeak(t *testing.T) {
	d := creativeTeamTestDefinition("episode_writer", "private-professional-never-in-public")
	ref := creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: d.PersonaID, Revision: 1, Digest: creativeteam.Digest(marshal(d))}
	team := creativeteam.RuntimeBinding{Definition: &d, DefinitionRef: &ref}
	task, _ := drama.Task("episode.draft")
	base, err := assembleDramaPreparePolicy(dramaPolicyTestScope(), domain.ID(), task, team)
	if err != nil {
		t.Fatal(err)
	}
	d.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 2, MaxCharacters: 4000}
	ref.Revision++
	ref.Digest = creativeteam.Digest(marshal(d))
	changed, err := assembleDramaPreparePolicy(dramaPolicyTestScope(), base.TargetObjectID, task, team)
	if err != nil || changed.PolicyDigest == base.PolicyDigest || changed.KnowledgePolicy != d.KnowledgePolicy || strings.Contains(string(marshal(changed)), d.ProfessionalPrompt) {
		t.Fatal(changed, err)
	}
}

func TestKnowledgePurgeProjectionPreservesExactKindAndCanonicalReceipt(t *testing.T) {
	result := domain.Result{CommandID: domain.ID(), Changes: []domain.Change{{ResourceType: "entity", After: domain.Row{"content": "PRIVATE_SOURCE"}}}}
	raw := marshal(dramaContextResultProjection(result, map[string]any{"knowledgePayloadDeleted": true, "memoryPayloadDeleted": false}))
	if strings.Contains(string(raw), "PRIVATE_SOURCE") || strings.Contains(string(raw), "memoryPayloadDeleted") || !strings.Contains(string(raw), `"knowledgePayloadDeleted":true`) || len(result.Changes) != 1 {
		t.Fatal(string(raw))
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil || out["commandId"] != result.CommandID {
		t.Fatal("original receipt identity lost", string(raw))
	}
}

func TestKnowledgeAbsentKeepsLegacyCompiledPayloadAndHash(t *testing.T) {
	run, binding := dramaRuntimeFixture()
	old, err := compileDramaAgentPrompt(run, binding, nil)
	if err != nil {
		t.Fatal(err)
	}
	combined, err := compileDramaAgentPromptWithKnowledge(run, binding, nil, nil, nil)
	if err != nil || string(marshal(old)) != string(marshal(combined)) || strings.Contains(string(marshal(combined)), "knowledge") {
		t.Fatal("unused knowledge changed original compilation", err)
	}
}

func TestHistoricalPreparePolicyDoesNotInventRetrievalMode(t *testing.T) {
	var old DramaPreparePolicy
	if err := json.Unmarshal([]byte(`{"projectId":"original","policyDigest":"original-digest","memoryPolicy":{"mode":"disabled"}}`), &old); err != nil {
		t.Fatal(err)
	}
	raw := marshal(old)
	if strings.Contains(string(raw), "knowledgePolicy") || !strings.Contains(string(raw), `"memoryPolicy":{"mode":"disabled"}`) {
		t.Fatal(string(raw))
	}
	old.MemoryPolicy = creativeteam.RetrievalPolicy{}
	if strings.Contains(string(marshal(old)), "memoryPolicy") {
		t.Fatal("pre-retrieval original receipt gained a mode")
	}
	old.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 3, MaxCharacters: 12000}
	if !strings.Contains(string(marshal(old)), `"knowledgePolicy":{"mode":"confirmed_workspace","maxEntries":3,"maxCharacters":12000}`) {
		t.Fatal("current policy disappeared")
	}
}
