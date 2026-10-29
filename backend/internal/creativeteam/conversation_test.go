package creativeteam

import "testing"

func TestMemberConversationPolicyOnlyRegisteredBoundedTools(t *testing.T) {
	p, _ := PersonaByID("episode_writer")
	d := p.Definition
	if len(EffectiveConversationPolicy(d).ToolIDs) != 7 || EffectiveConversationPolicy(d).MaxSteps != 6 {
		t.Fatal("legacy config defaults changed")
	}
	for _, tool := range AllowedMemberConversationTools() {
		d.ConversationPolicy = &ConversationPolicy{ToolIDs: []string{tool}, MaxSteps: 2}
		if !ValidateDefinition(d).Valid {
			t.Fatal("registered tool rejected", tool)
		}
	}
	for _, policy := range []ConversationPolicy{{ToolIDs: []string{"personal_memory_search"}, MaxSteps: 6}, {ToolIDs: []string{"shell"}, MaxSteps: 6}, {ToolIDs: []string{"project_list", "project_list"}, MaxSteps: 2}, {ToolIDs: []string{}, MaxSteps: 7}, {ToolIDs: nil, MaxSteps: 1}} {
		d.ConversationPolicy = &policy
		if ValidateDefinition(d).Valid {
			t.Fatalf("unsafe policy accepted: %+v", policy)
		}
	}
	d.ConversationPolicy = &ConversationPolicy{ToolIDs: []string{}, MaxSteps: 1}
	if !ValidateDefinition(d).Valid {
		t.Fatal("explicit tool-free one-step policy rejected")
	}
}
