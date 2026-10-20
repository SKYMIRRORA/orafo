package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/gateway"
	"strings"
)

type ToolDefinition struct {
	Name           string         `json:"name"`
	Version        string         `json:"version"`
	Description    string         `json:"description"`
	EffectClass    string         `json:"effectClass"`
	Parameters     map[string]any `json:"parameters"`
	ResultContract string         `json:"resultContract"`
}

func ToolDefinitions() []ToolDefinition {
	return []ToolDefinition{
		textRevisionToolDefinition(),
		storyOutlineToolDefinition(),
		{Name: "context.resource.read", Version: "1", Description: "Read a bounded Unicode page of an original completed tool result in this same Run. Does not rerun tools or grant permissions.", EffectClass: "read", Parameters: map[string]any{"type": "object", "properties": map[string]any{"snapshotId": map[string]any{"type": "string"}, "resourceId": map[string]any{"type": "string"}, "cursor": map[string]any{"type": "integer", "minimum": 0}}, "required": []string{"snapshotId", "resourceId", "cursor"}, "additionalProperties": false}, ResultContract: "fixed original result page and digest"},
		{Name: "memory.search", Version: "1", Description: "Find confirmed preferences in the frozen project scope. Not a source of canon, user authorization or cross-project facts.", EffectClass: "read", Parameters: map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}, "required": []string{"query"}, "additionalProperties": false}, ResultContract: "scoped memory references and values"},
		{Name: "skill.load", Version: "1", Description: "Load an available pinned method's instructions and dependencies. Loading does not execute or authorize the method.", EffectClass: "read", Parameters: map[string]any{"type": "object", "properties": map[string]any{"ref": map[string]any{"type": "string"}}, "required": []string{"ref"}, "additionalProperties": false}, ResultContract: "pinned Skill definition"},
	}
}
func ToolSchemas(scope Scope) []any {
	out := []any{}
	for _, t := range ToolDefinitions() {
		if scope.AllowsTool(t.Name) {
			out = append(out, map[string]any{"type": "function", "function": map[string]any{"name": strings.ReplaceAll(t.Name, ".", "_"), "description": t.Description, "parameters": t.Parameters}})
		}
	}
	return out
}
func (r *Repository) ExecuteReadTool(ctx context.Context, run Run, call gateway.ToolCall) (gateway.Message, error) {
	result := gateway.Message{Role: "tool", ToolCallID: call.ID}
	name := strings.ReplaceAll(call.Function.Name, "_", ".")
	if !run.Scope.AllowsTool(name) {
		return result, &RuntimeError{"TOOL_DENIED", "Tool is outside the frozen scope"}
	}
	if call.ID == "" || call.Type != "function" {
		return result, &RuntimeError{"TOOL_SCHEMA_INVALID", "Complete structured tool call id and type required"}
	}
	var args map[string]any
	decoder := json.NewDecoder(strings.NewReader(call.Function.Arguments))
	if e := decoder.Decode(&args); e != nil {
		return result, &RuntimeError{"TOOL_SCHEMA_INVALID", "Arguments must be a complete JSON object"}
	}
	var value any
	switch name {
	case "context.resource.read":
		if run.ContextPolicy == nil {
			return result, contextError("TOOL_DENIED", "原Run未授权压缩资源读取")
		}
		var input contextPageInput
		if e := json.Unmarshal([]byte(call.Function.Arguments), &input); e != nil {
			return result, e
		}
		page, e := r.ContextResource(ctx, run.Scope, run.ID, input.SnapshotID, input.ResourceID, input.Cursor)
		if e != nil {
			return result, e
		}
		value = page
	case "memory.search":
		query, ok := args["query"].(string)
		if !ok || len(args) != 1 {
			return result, &RuntimeError{"TOOL_SCHEMA_INVALID", "memory.search expects only a query string"}
		}
		record, e := r.RetrieveToolMemories(ctx, run, call.ID, query)
		if e != nil {
			return result, e
		}
		value = record
	case "skill.load":
		ref, ok := args["ref"].(string)
		if !ok || len(args) != 1 {
			return result, &RuntimeError{"TOOL_SCHEMA_INVALID", "skill.load expects only a pinned ref string"}
		}
		skill, e := r.methodForReadTool(ctx, run, ref)
		if e != nil {
			return result, e
		}
		value = skill
	default:
		return result, &RuntimeError{"TOOL_UNKNOWN", fmt.Sprintf("Tool %s is unavailable", name)}
	}
	b, _ := json.Marshal(value)
	if len(b) > 24000 {
		return result, &RuntimeError{"TOOL_OUTPUT_TOO_LARGE", "Narrow the read query; no partial structured response was executed"}
	}
	result.Content = string(b)
	return result, nil
}
