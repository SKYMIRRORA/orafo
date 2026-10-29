package creativeteam

import "testing"

func TestKnowledgePolicyOnlyExplicitWorkspaceSelectionWithinHardCaps(t *testing.T) {
	for _, tc := range []struct {
		name   string
		policy RetrievalPolicy
		valid  bool
	}{
		{"default-disabled", RetrievalPolicy{Mode: "disabled"}, true},
		{"explicit-default-caps", RetrievalPolicy{Mode: "confirmed_workspace"}, true},
		{"explicit-hard-caps", RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 3, MaxCharacters: 12000}, true},
		{"disabled-hidden-cap", RetrievalPolicy{Mode: "disabled", MaxEntries: 1}, false},
		{"four-entries", RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 4}, false},
		{"characters-over", RetrievalPolicy{Mode: "confirmed_workspace", MaxCharacters: 12001}, false},
		{"negative", RetrievalPolicy{Mode: "confirmed_workspace", MaxCharacters: -1}, false},
		{"automatic", RetrievalPolicy{Mode: "automatic"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := catalogDefinition(t, "episode_writer")
			d.KnowledgePolicy = tc.policy
			r := ValidateDefinition(d)
			if r.Valid != tc.valid || tc.valid && !r.Executable {
				t.Fatalf("unexpected policy validation: %+v", r)
			}
		})
	}
}
