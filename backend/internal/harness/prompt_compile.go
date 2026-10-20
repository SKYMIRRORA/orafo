package harness

import (
	"encoding/json"
	"fmt"
	"math"
	"orafo/internal/gateway"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// This limited schema is data, never executable code. Required object keys are
// explicit, and unknown keys are rejected unless additionalFields is declared.
type PromptValueSchema struct {
	Type             string                       `json:"type"`
	Required         bool                         `json:"required,omitempty"`
	AllowEmpty       bool                         `json:"allowEmpty,omitempty"`
	Unit             string                       `json:"unit,omitempty"`
	Enum             []string                     `json:"enum,omitempty"`
	Minimum          *float64                     `json:"minimum,omitempty"`
	Maximum          *float64                     `json:"maximum,omitempty"`
	MaxItems         int                          `json:"maxItems,omitempty"`
	Items            *PromptValueSchema           `json:"items,omitempty"`
	Properties       map[string]PromptValueSchema `json:"properties,omitempty"`
	AdditionalFields bool                         `json:"additionalFields,omitempty"`
}
type PromptDiagnostic struct {
	Code         string `json:"code"`
	Severity     string `json:"severity"`
	Message      string `json:"message"`
	FieldPath    string `json:"fieldPath"`
	VariableName string `json:"variableName,omitempty"`
	SectionID    string `json:"sectionId,omitempty"`
	Start        int    `json:"start,omitempty"`
	End          int    `json:"end,omitempty"`
}
type PromptSource struct {
	Kind         string                `json:"kind"`
	FieldPath    string                `json:"fieldPath"`
	Source       string                `json:"source"`
	Revision     int64                 `json:"revision"`
	Variable     string                `json:"variable,omitempty"`
	SectionID    string                `json:"sectionId,omitempty"`
	MessageIndex int                   `json:"messageIndex"`
	Start        int                   `json:"start"`
	End          int                   `json:"end"`
	Pointer      string                `json:"pointer,omitempty"`
	Reference    *FrozenReferenceInput `json:"reference,omitempty"`
}
type PromptCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

func promptIssue(code, message, path, variable string) PromptDiagnostic {
	return PromptDiagnostic{Code: code, Severity: "blocking", Message: message, FieldPath: path, VariableName: variable}
}

var promptVariableName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]*$`)

func promptSchema(v Variable) PromptValueSchema {
	if v.Schema != nil {
		s := *v.Schema
		s.Type = v.Type
		s.Required = v.Required
		if s.Unit == "" {
			s.Unit = v.Unit
		}
		if len(s.Enum) == 0 {
			s.Enum = v.Enum
		}
		return s
	}
	return PromptValueSchema{Type: v.Type, Required: v.Required, Unit: v.Unit, Enum: v.Enum}
}
func validatePromptValue(schema PromptValueSchema, value any, path, name string, depth int) []PromptDiagnostic {
	bad := func(code, message string) []PromptDiagnostic {
		return []PromptDiagnostic{promptIssue(code, message, path, name)}
	}
	if depth > 8 {
		return bad("SCHEMA_DEPTH_EXCEEDED", "结构嵌套最多8层")
	}
	if value == nil {
		return bad("VARIABLE_REQUIRED", "此输入尚未绑定")
	}
	switch schema.Type {
	case "text":
		v, ok := value.(string)
		if !ok {
			return bad("VARIABLE_TYPE_INVALID", "需要文字")
		}
		if schema.Required && !schema.AllowEmpty && strings.TrimSpace(v) == "" {
			return bad("VARIABLE_REQUIRED", "请填写此必填文字")
		}
	case "enum":
		v, ok := value.(string)
		if !ok {
			return bad("VARIABLE_TYPE_INVALID", "需要选项文字")
		}
		found := false
		for _, item := range schema.Enum {
			if item == v {
				found = true
			}
		}
		if !found {
			return bad("VARIABLE_ENUM_INVALID", "保留的值不在当前允许选项中，请明确重新选择")
		}
	case "number-with-unit":
		v, ok := value.(float64)
		if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
			return bad("VARIABLE_TYPE_INVALID", "需要有限数值；空白不是0")
		}
		if schema.Minimum != nil && v < *schema.Minimum || schema.Maximum != nil && v > *schema.Maximum {
			return bad("VARIABLE_RANGE_INVALID", "数值超出声明范围")
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return bad("VARIABLE_TYPE_INVALID", "需要是或否；未绑定与否不同")
		}
	case "list":
		list, ok := value.([]any)
		if !ok {
			return bad("VARIABLE_TYPE_INVALID", "需要逐项列表")
		}
		if schema.Items == nil {
			return bad("SCHEMA_ITEM_REQUIRED", "列表需要声明每项类型")
		}
		max := schema.MaxItems
		if max == 0 {
			max = 100
		}
		if max < 1 || max > 100 || len(list) > max {
			return bad("VARIABLE_RANGE_INVALID", "列表超出声明的项目数量（最多100）")
		}
		issues := []PromptDiagnostic{}
		for i, item := range list {
			issues = append(issues, validatePromptValue(*schema.Items, item, fmt.Sprintf("%s/%d", path, i), name, depth+1)...)
		}
		return issues
	case "structured-data":
		obj, ok := value.(map[string]any)
		if !ok {
			return bad("VARIABLE_TYPE_INVALID", "需要结构化对象")
		}
		if schema.Properties == nil {
			return bad("SCHEMA_PROPERTIES_REQUIRED", "结构化输入需要声明字段")
		}
		keys := []string{}
		for k := range schema.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		issues := []PromptDiagnostic{}
		for _, k := range keys {
			s := schema.Properties[k]
			v, exists := obj[k]
			if !exists {
				if s.Required {
					issues = append(issues, promptIssue("VARIABLE_REQUIRED", "缺少必填字段", path+"/"+escapePointer(k), name))
				}
				continue
			}
			issues = append(issues, validatePromptValue(s, v, path+"/"+escapePointer(k), name, depth+1)...)
		}
		if !schema.AdditionalFields {
			unknown := []string{}
			for k := range obj {
				if _, ok := schema.Properties[k]; !ok {
					unknown = append(unknown, k)
				}
			}
			sort.Strings(unknown)
			for _, k := range unknown {
				issues = append(issues, promptIssue("VARIABLE_FIELD_UNSUPPORTED", "未声明的字段不会被默默忽略", path+"/"+escapePointer(k), name))
			}
		}
		return issues
	case "asset-ref", "object-ref", "time-range":
		m, ok := value.(map[string]any)
		if !ok {
			return bad("VARIABLE_TYPE_INVALID", "需要来源身份与明确版本")
		}
		if _, ok := m["id"].(string); !ok {
			return bad("SOURCE_ID_REQUIRED", "缺少来源ID")
		}
		revision, ok := m["revision"].(float64)
		if !ok || revision < 1 || math.Trunc(revision) != revision {
			return bad("SOURCE_REVISION_REQUIRED", "缺少已核对的来源修订")
		}
		if schema.Type == "time-range" {
			start, a := m["start"].(float64)
			end, b := m["end"].(float64)
			if !a || !b || !finite(start) || !finite(end) || start < 0 || end <= start || m["unit"] != "seconds" || m["mode"] != "data" {
				return bad("CONTROL_UNSUPPORTED", "时间范围仅支持显式seconds区间数据；不会裁剪媒体")
			}
		}
	case "region-ref":
		return bad("CONTROL_UNSUPPORTED", "当前适配器不支持区域输入；不会降级为整图或文字")
	default:
		return bad("VARIABLE_TYPE_UNSUPPORTED", "未实现此输入类型")
	}
	return nil
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func escapePointer(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}
func promptValueText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return string(marshal(v))
}
func normalizedPrompt(p PromptDefinition) PromptDefinition {
	var out PromptDefinition
	_ = json.Unmarshal(marshal(p), &out)
	if out.Bindings == nil {
		out.Bindings = map[string]Binding{}
	}
	for _, v := range out.Variables {
		if _, ok := out.Bindings[v.Name]; !ok && v.Default != nil {
			b := *v.Default
			b.Source = "definition.default:" + v.Name
			b.Revision = p.Version
			b.Locked = false
			out.Bindings[v.Name] = b
		}
	}
	return out
}

// CompilePromptAuthor never invokes a provider. Resolved values must be supplied
// by the domain resolver, not by an API caller's source/trusted claims.
func CompilePromptAuthor(p PromptDefinition, goal string, resolved map[string]Binding, memories []MemoryEntry) (PromptRender, []PromptDiagnostic) {
	p = normalizedPrompt(p)
	out := PromptRender{Compiler: "orafo-prompt-v2", DefinitionID: p.ID, Version: p.Version, Messages: []gateway.Message{}, Sources: []SourceMap{}, DetailedSources: []PromptSource{}, MemoryIDs: []string{}, Excluded: []string{}}
	issues := []PromptDiagnostic{}
	names := map[string]Variable{}
	for i, v := range p.Variables {
		path := fmt.Sprintf("/variables/%d", i)
		if !promptVariableName.MatchString(v.Name) {
			issues = append(issues, promptIssue("VARIABLE_NAME_INVALID", "名称仅支持字母开头的命名空间名称", path+"/name", v.Name))
		}
		if _, exists := names[v.Name]; exists {
			issues = append(issues, promptIssue("VARIABLE_DUPLICATE", "输入名称重复", path+"/name", v.Name))
		}
		names[v.Name] = v
		schema := promptSchema(v)
		if v.Type == "list" && schema.Items == nil {
			issues = append(issues, promptIssue("SCHEMA_ITEM_REQUIRED", "列表需要明确每项类型", path+"/schema/items", v.Name))
		}
		if v.Type == "structured-data" && schema.Properties == nil {
			issues = append(issues, promptIssue("SCHEMA_PROPERTIES_REQUIRED", "结构化输入需要明确字段", path+"/schema/properties", v.Name))
		}
		if v.Type == "region-ref" {
			issues = append(issues, promptIssue("CONTROL_UNSUPPORTED", "当前适配器不支持区域输入", path+"/type", v.Name))
		}
		b, ok := p.Bindings[v.Name]
		if !ok {
			if v.Required {
				issues = append(issues, promptIssue("VARIABLE_REQUIRED", "此必填输入尚未绑定", "/bindings/"+escapePointer(v.Name), v.Name))
			}
			continue
		}
		issues = append(issues, validatePromptValue(promptSchema(v), b.Value, "/bindings/"+escapePointer(v.Name), v.Name, 0)...)
		if v.Type == "number-with-unit" && (schema.Unit == "" || b.Unit != schema.Unit) {
			issues = append(issues, promptIssue("UNIT_MISMATCH", "单位与声明不一致；不会自动换算", "/bindings/"+escapePointer(v.Name)+"/unit", v.Name))
		}
	}
	for name := range p.Bindings {
		if _, ok := names[name]; !ok {
			issues = append(issues, promptIssue("VARIABLE_UNDECLARED", "绑定没有对应变量声明", "/bindings/"+escapePointer(name), name))
		}
	}
	sectionIDs := map[string]bool{}
	for i, section := range p.Sections {
		path := fmt.Sprintf("/sections/%d/content", i)
		if section.ID == "" || sectionIDs[section.ID] {
			issues = append(issues, promptIssue("SECTION_ID_INVALID", "段落需要唯一稳定ID", path, ""))
		}
		sectionIDs[section.ID] = true
		if section.Role != "user" && section.Role != "assistant" {
			issues = append(issues, promptIssue("UNTRUSTED_INSTRUCTION", "作者段落不能自授system或工具权限", path, ""))
		}
		if section.Required && strings.TrimSpace(section.Content) == "" {
			issues = append(issues, promptIssue("SECTION_REQUIRED", "必需段落不可为空", path, ""))
		}
		matches := variablePattern.FindAllStringSubmatchIndex(section.Content, -1)
		cursor := 0
		text := ""
		mi := len(out.Messages)
		appendPiece := func(piece string, source string, revision int64, variable string) {
			start := utf8.RuneCountInString(text)
			text += piece
			out.DetailedSources = append(out.DetailedSources, PromptSource{Kind: "text", FieldPath: path, Source: source, Revision: revision, Variable: variable, SectionID: section.ID, MessageIndex: mi, Start: start, End: utf8.RuneCountInString(text)})
		}
		for _, match := range matches {
			appendPiece(section.Content[cursor:match[0]], "section:"+section.ID, section.Revision, "")
			name := section.Content[match[2]:match[3]]
			v, known := names[name]
			binding, bound := p.Bindings[name]
			if !known {
				issues = append(issues, promptIssue("VARIABLE_UNDECLARED", "段落引用了未声明的输入", path, name))
			}
			if !bound {
				issues = append(issues, promptIssue("VARIABLE_REQUIRED", "段落引用的输入尚未绑定", path, name))
			}
			if v.Type == "asset-ref" {
				issues = append(issues, promptIssue("MEDIA_IN_TEXT_UNSUPPORTED", "媒体输入是附件，不能把引用JSON当作文字替换", path, name))
			}
			if v.Type == "object-ref" || v.Type == "time-range" {
				if b, ok := resolved[name]; ok {
					binding = b
				} else {
					issues = append(issues, promptIssue("SOURCE_UNRESOLVED", "领域来源尚未授权解析", path, name))
				}
			}
			source := "input:" + name
			if strings.HasPrefix(binding.Source, "definition.default:") || strings.HasPrefix(binding.Source, "domain:") {
				source = binding.Source
			}
			appendPiece(promptValueText(binding.Value), source, binding.Revision, name)
			out.Sources = append(out.Sources, SourceMap{MessageIndex: mi, Source: source, Revision: binding.Revision, Variable: name})
			cursor = match[1]
		}
		appendPiece(section.Content[cursor:], "section:"+section.ID, section.Revision, "")
		// Check template syntax, not substituted material (a user's text may contain braces).
		stripped := variablePattern.ReplaceAllString(section.Content, "")
		if strings.Contains(stripped, "{{") || strings.Contains(stripped, "}}") {
			issues = append(issues, promptIssue("EXPRESSION_UNSUPPORTED", "只支持命名槽替换，不运行表达式代码", path, ""))
		}
		out.Messages = append(out.Messages, gateway.Message{Role: section.Role, Content: text})
		out.Sources = append(out.Sources, SourceMap{MessageIndex: mi, Source: section.ID, Revision: section.Revision})
	}
	if len(p.Sections) == 0 {
		issues = append(issues, promptIssue("SECTION_REQUIRED", "至少需要一个表达段落", "/sections", ""))
	}
	if strings.TrimSpace(goal) == "" {
		issues = append(issues, promptIssue("GOAL_REQUIRED", "填写本次编译目标", "/goal", ""))
	}
	mi := len(out.Messages)
	out.Messages = append(out.Messages, gateway.Message{Role: "user", Content: goal})
	out.Sources = append(out.Sources, SourceMap{MessageIndex: mi, Source: "run.goal", Revision: 1})
	out.DetailedSources = append(out.DetailedSources, PromptSource{Kind: "text", FieldPath: "/goal", Source: "run.goal", Revision: 1, MessageIndex: mi, Start: 0, End: utf8.RuneCountInString(goal)})
	for _, m := range memories {
		if m.Status != "confirmed" {
			continue
		}
		mi = len(out.Messages)
		text := memoryPromptText(m)
		out.Messages = append(out.Messages, gateway.Message{Role: "user", Content: text})
		out.MemoryIDs = append(out.MemoryIDs, m.ID)
		out.Sources = append(out.Sources, SourceMap{MessageIndex: mi, Source: "memory:" + m.ID, Revision: m.Revision})
		out.DetailedSources = append(out.DetailedSources, PromptSource{Kind: "text", FieldPath: "/memories", Source: "memory:" + m.ID, Revision: m.Revision, MessageIndex: mi, Start: 0, End: utf8.RuneCountInString(text)})
	}
	out.EstimatedTokens = (utf8.RuneCount(marshal(out.Messages)) + 2) / 3
	if out.EstimatedTokens > 24000 {
		issues = append(issues, promptIssue("CONTEXT_TOO_LARGE", "必需材料超出编译上限；没有截断", "/sections", ""))
	}
	RefreshRenderHash(&out)
	return out, issues
}
func PromptCompilerChecks(p PromptDefinition, goal string, resolved map[string]Binding, memories []MemoryEntry) []PromptCheck {
	_, issues := CompilePromptAuthor(p, goal, resolved, memories)
	checks := []PromptCheck{{Name: "正常输入编译", Passed: len(issues) == 0, Detail: "实际执行纯编译；不调用模型"}}
	for _, v := range p.Variables {
		if !v.Required {
			continue
		}
		clone := normalizedPrompt(p)
		delete(clone.Bindings, v.Name)
		for i := range clone.Variables {
			if clone.Variables[i].Name == v.Name {
				clone.Variables[i].Default = nil
			}
		}
		_, negative := CompilePromptAuthor(clone, goal, resolved, memories)
		found := false
		for _, d := range negative {
			if d.Code == "VARIABLE_REQUIRED" && d.VariableName == v.Name {
				found = true
			}
		}
		checks = append(checks, PromptCheck{Name: "必填缺项：" + v.Name, Passed: found, Detail: "实际删除该输入并核验可定位的缺项诊断"})
	}
	return checks
}
