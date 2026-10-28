package creativeteam

// MemberConversationTools is intentionally separate from professional operation
// IDs. Only these existing read adapters may be selected by a member chat.
func MemberConversationTools() []string {
	return []string{"project_list", "current_project_read", "current_objects_list", "current_object_read", "conversation_history_read", "current_runs_read", "sandbox_report_read"}
}

func AllowedMemberConversationTools() []string {
	return append(MemberConversationTools(), "sandbox_inspect", "image_propose")
}

func EffectiveConversationPolicy(d Definition) ConversationPolicy {
	if d.ConversationPolicy == nil {
		return ConversationPolicy{ToolIDs: MemberConversationTools(), MaxSteps: 6}
	}
	return ConversationPolicy{ToolIDs: append([]string{}, d.ConversationPolicy.ToolIDs...), MaxSteps: d.ConversationPolicy.MaxSteps}
}

func validateConversationPolicy(d Definition) ValidationReport {
	r := newReport()
	if d.ConversationPolicy == nil {
		return r
	}
	p := d.ConversationPolicy
	if p.MaxSteps < 1 || p.MaxSteps > 6 {
		r.Add("conversation_steps_invalid", "conversationPolicy.maxSteps", "对话循环须为1至6步", true)
	}
	if p.ToolIDs == nil || len(p.ToolIDs) > len(AllowedMemberConversationTools()) {
		r.Add("conversation_tools_invalid", "conversationPolicy.toolIds", "须提供有限的已注册工具数组", true)
	}
	seen := map[string]bool{}
	for _, id := range p.ToolIDs {
		if seen[id] || !contains(AllowedMemberConversationTools(), id) {
			r.Add("conversation_tool_not_allowed", "conversationPolicy.toolIds", id, true)
		}
		seen[id] = true
	}
	return r
}
