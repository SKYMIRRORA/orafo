package harness

import (
	"reflect"
	"testing"

	"orafo/internal/creativeteam"
)

func TestMemberConversationToolDefinitionsMatchRegisteredSet(t *testing.T) {
	defs := MemberConversationToolDefinitions()
	allowed := creativeteam.AllowedMemberConversationTools()
	if len(defs) != len(allowed) {
		t.Fatalf("definitions %d do not match registered set %d", len(defs), len(allowed))
	}
	seen := map[string]bool{}
	for _, def := range defs {
		if def.Name == "" || def.Version == "" || def.Description == "" || def.EffectClass == "" {
			t.Fatalf("incomplete member tool definition: %+v", def)
		}
		seen[def.Name] = true
	}
	for _, id := range allowed {
		if !seen[id] {
			t.Fatalf("registered member tool %s has no definition", id)
		}
	}
	// The registry must never include the private memory search: member
	// conversations disable personal memories.
	for _, def := range defs {
		if def.Name == "personal_memory_search" {
			t.Fatal("personal memory search leaked into member registry")
		}
	}
	// Definitions must be the exact private adapters, not re-declared copies.
	all := personalToolDefinitions()
	byName := map[string]ToolDefinition{}
	for _, def := range all {
		byName[def.Name] = def
	}
	for _, def := range defs {
		if !reflect.DeepEqual(def, byName[def.Name]) {
			t.Fatalf("member definition diverged from the private adapter: %s", def.Name)
		}
	}
}
