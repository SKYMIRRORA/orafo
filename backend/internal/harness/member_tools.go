package harness

import (
	"orafo/internal/creativeteam"
)

// MemberConversationToolDefinitions returns the registered member conversation
// tools with their schemas. The allowed set is the single source in
// creativeteam.AllowedMemberConversationTools; the definitions come from the
// existing private conversation adapters. Discovery neither executes tools
// nor grants permission.
func MemberConversationToolDefinitions() []ToolDefinition {
	allowed := map[string]bool{}
	for _, id := range creativeteam.AllowedMemberConversationTools() {
		allowed[id] = true
	}
	out := []ToolDefinition{}
	for _, def := range personalToolDefinitions() {
		if allowed[def.Name] {
			out = append(out, def)
		}
	}
	return out
}
