package creativeteam

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"

	"orafo/internal/drama"
)

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,79}$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func ValidKey(kind DocumentKind, key string) bool {
	return (kind == DefinitionKind || kind == RecipeKind) && keyPattern.MatchString(key)
}
func ValidRef(ref Ref) bool {
	return ValidKey(ref.Kind, ref.ID) && ref.Revision > 0 && digestPattern.MatchString(ref.Digest)
}
func Digest(raw []byte) string {
	var v any
	if drama.StrictDecode(raw, &v) != nil {
		return ""
	}
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func Normalize(kind DocumentKind, key string, raw []byte) (json.RawMessage, error) {
	if !ValidKey(kind, key) || len(raw) > 131072 {
		return nil, fmt.Errorf("invalid document identity or document exceeds 128 KiB")
	}
	var value any
	switch kind {
	case DefinitionKind:
		var d Definition
		if e := drama.StrictDecode(raw, &d); e != nil {
			return nil, e
		}
		if d.PersonaID != key {
			return nil, fmt.Errorf("personaId must equal key")
		}
		r := ValidateDefinition(d)
		if !r.Valid {
			return nil, fmt.Errorf("%s: %s", r.Issues[0].Path, r.Issues[0].Message)
		}
		value = d
	case RecipeKind:
		var d Recipe
		if e := drama.StrictDecode(raw, &d); e != nil {
			return nil, e
		}
		if d.WorkType != key {
			return nil, fmt.Errorf("workType must equal key")
		}
		r := ValidateRecipe(d)
		if !r.Valid {
			return nil, fmt.Errorf("%s: %s", r.Issues[0].Path, r.Issues[0].Message)
		}
		value = d
	}
	return json.Marshal(value)
}
func newReport() ValidationReport {
	return ValidationReport{Valid: true, Executable: true, Issues: []Issue{}}
}
func (r *ValidationReport) Add(code, path, msg string, structural bool) {
	r.Issues = append(r.Issues, Issue{code, path, msg})
	r.Executable = false
	if structural {
		r.Valid = false
	}
}
func ValidateDefinition(d Definition) ValidationReport {
	r := newReport()
	p, known := PersonaByID(d.PersonaID)
	if !known {
		r.Add("unknown_persona", "personaId", "职责未在目录注册", true)
	}
	if !cleanText(d.DisplayName, 100) || !cleanText(d.Purpose, 2000) || !cleanText(d.ProfessionalPrompt, 20000) {
		r.Add("text_required", "professionalPrompt", "名称、目的和专业提示词必须有内容且不超限", true)
	}
	if known && ((p.Definition.RoleID == nil) != (d.RoleID == nil) || d.RoleID != nil && p.Definition.RoleID != nil && *d.RoleID != *p.Definition.RoleID) {
		r.Add("role_identity_fixed", "roleId", "目录职责与已注册Runtime role的映射不能由配置重写", true)
	}
	if d.ModelPolicy.Mode != "workspace_default" || d.ModelPolicy.Method != "text.generate" {
		r.Add("model_policy_fixed", "modelPolicy", "仅使用工作室默认 text.generate；配置不接受模型名、URL或凭据", true)
	}
	if d.ContextPolicy.Mode != "frozen_inputs" || !d.ContextPolicy.IncludeRequiredInputs || !d.ContextPolicy.IncludeAcceptedHandoffs {
		r.Add("context_policy_fixed", "contextPolicy", "上下文仅原必需输入和已签收交接，不可关闭或扩充为live读取", true)
	}
	switch d.KnowledgePolicy.Mode {
	case "disabled":
		if d.KnowledgePolicy.MaxEntries != 0 || d.KnowledgePolicy.MaxCharacters != 0 {
			r.Add("knowledge_policy_invalid", "knowledgePolicy", "关闭知识选用时不接受隐藏上限", true)
		}
	case "confirmed_workspace":
		if d.KnowledgePolicy.MaxEntries < 0 || d.KnowledgePolicy.MaxEntries > 3 || d.KnowledgePolicy.MaxCharacters < 0 || d.KnowledgePolicy.MaxCharacters > 12000 {
			r.Add("knowledge_policy_invalid", "knowledgePolicy", "工作室知识须逐批确认；整组上限3条、12000字符，省略时使用该上限", true)
		}
	default:
		r.Add("knowledge_policy_invalid", "knowledgePolicy", "只支持关闭或显式确认的工作室知识", true)
	}
	switch d.MemoryPolicy.Mode {
	case "disabled":
		if d.MemoryPolicy.MaxEntries != 0 || d.MemoryPolicy.MaxCharacters != 0 {
			r.Add("memory_policy_invalid", "memoryPolicy", "关闭记忆时不接受隐藏检索上限", true)
		}
	case "confirmed_project":
		if d.MemoryPolicy.MaxEntries < 0 || d.MemoryPolicy.MaxEntries > 20 || d.MemoryPolicy.MaxCharacters < 0 || d.MemoryPolicy.MaxCharacters > 8000 {
			r.Add("memory_policy_invalid", "memoryPolicy", "项目记忆上限不得超过20条、8000字符；省略时使用该上限", true)
		}
	default:
		r.Add("memory_policy_invalid", "memoryPolicy", "只支持关闭或显式确认的项目记忆", true)
	}
	if d.OperationIDs == nil || len(d.OperationIDs) > 64 {
		r.Add("operations_required", "operationIds", "操作清单须为有限数组", true)
	}
	runtimeCatalog := drama.Catalog()
	ops := runtimeCatalog.Operations
	seen := map[string]bool{}
	for _, id := range d.OperationIDs {
		if seen[id] {
			r.Add("duplicate_operation", "operationIds", id, true)
		}
		seen[id] = true
		found := false
		for _, op := range ops {
			if op.OperationID == id && d.RoleID != nil && contains(op.AllowedRoles, *d.RoleID) {
				found = true
				if !op.Available {
					r.Add("operation_unavailable", "operationIds", id, false)
				}
			}
		}
		if !found {
			r.Add("operation_not_allowed", "operationIds", id, true)
		}
	}
	if !known || !p.Available {
		r.Add("role_unavailable", "roleId", "职责可维护草稿，当前没有可执行的Runtime适配器", false)
	}
	if len(d.QualityChecklist) == 0 || len(d.QualityChecklist) > 32 {
		r.Add("quality_required", "qualityChecklist", "需要1至32条可审阅检查项", true)
	}
	for _, q := range d.QualityChecklist {
		if !cleanText(q, 1000) {
			r.Add("quality_invalid", "qualityChecklist", "检查项为空或过长", true)
		}
	}
	hard := HardLimits()
	if len(d.Limits) != len(hard) {
		r.Add("limits_required", "limits", "须逐项提供原11项限制，不接受隐藏扩权字段", true)
	}
	for key, max := range hard {
		v, ok := d.Limits[key]
		min := int64(1)
		if max == 0 || key == "maxSemanticReworkRounds" {
			min = 0
		}
		if key == "inputTokenLimit" || key == "maxContextBytes" {
			min = 1024
		}
		if key == "deadlineMs" {
			min = 1000
		}
		if !ok || v < min || v > max {
			r.Add("limit_out_of_bounds", "limits."+key, fmt.Sprintf("范围 %d..%d", min, max), true)
		}
	}
	for _, issue := range ValidateMediaDefinition(d).Issues {
		r.Add(issue.Code, issue.Path, issue.Message, true)
	}
	for _, issue := range validateConversationPolicy(d).Issues {
		r.Add(issue.Code, issue.Path, issue.Message, true)
	}
	return r
}
func ValidateRecipe(d Recipe) ValidationReport {
	r := newReport()
	if !KnownWorkType(d.WorkType) || !cleanText(d.DisplayName, 100) || !cleanText(d.Description, 4000) {
		r.Add("recipe_identity_invalid", "workType", "需要已知作品类型、名称与用途说明", true)
	}
	if len(d.Slots) < 1 || len(d.Slots) > 36 {
		r.Add("slots_required", "slots", "配方须含1至36个固定槽位", true)
	}
	seen := map[string]bool{}
	taskSeen := map[string]bool{}
	writer, reviewer := "", ""
	runtimeCatalog := drama.Catalog()
	for _, s := range d.Slots {
		path := "slots." + s.SlotID
		if !keyPattern.MatchString(s.SlotID) || seen[s.SlotID] || !cleanText(s.MemberName, 100) {
			r.Add("slot_invalid", path, "槽位ID须唯一且具有成员名", true)
		}
		seen[s.SlotID] = true
		p, ok := PersonaByID(s.PersonaID)
		if !ok || s.DefinitionRef.Kind != DefinitionKind || s.DefinitionRef.ID != s.PersonaID || !ValidRef(s.DefinitionRef) {
			r.Add("slot_definition_invalid", path, "固定定义引用与职责不符或摘要无效", true)
		}
		if s.HandoffStrategy != "accepted_only" {
			r.Add("handoff_policy_fixed", path, "仅允许原合同已签收交接", true)
		}
		if !ok || !p.Available {
			r.Add("slot_unavailable", path, "职责适配器尚未就绪", false)
		}
		if len(s.TaskTypes) == 0 {
			r.Add("slot_tasks_unavailable", path, "没有该槽位的可执行任务", false)
		}
		for _, tt := range s.TaskTypes {
			if _, ok := drama.SpecialtyTask(tt); ok {
				r.Add("specialty_requires_explicit_entry", path, "专项任务须独立选择专业画像和真实来源，不可加入通用配方", true)
			}
			found := false
			for _, t := range runtimeCatalog.Tasks {
				if t.TaskType == tt && p.Definition.RoleID != nil && t.RoleID == *p.Definition.RoleID {
					found = true
					if !t.Available {
						r.Add("task_unavailable", path, tt, false)
					}
				}
			}
			if !found {
				r.Add("task_not_allowed", path, tt, true)
			}
			if taskSeen[tt] {
				r.Add("duplicate_task", path, "每个任务只能有一个确定槽位", true)
			}
			taskSeen[tt] = true
		}
		if s.PersonaID == "episode_writer" {
			writer = s.SlotID
		}
		if s.PersonaID == "script_reviewer" {
			reviewer = s.SlotID
		}
	}
	if d.WorkType == "short_drama" && (writer == "" || reviewer == "" || writer == reviewer) {
		r.Add("independent_review_required", "slots", "短剧须分别保留分集编剧和独立剧本审校槽位", true)
	}
	return r
}

// CheckTask does not register tasks; it proves the frozen definition contains
// every operation already required by the original executable task contract.
func CheckTask(d Definition, taskType string) error {
	r := ValidateDefinition(d)
	if !r.Valid || !r.Executable {
		return fmt.Errorf("definition is not executable")
	}
	runtimeCatalog := drama.Catalog()
	for _, t := range runtimeCatalog.Tasks {
		if t.TaskType != taskType {
			continue
		}
		if !t.Available || d.RoleID == nil || t.RoleID != *d.RoleID {
			return fmt.Errorf("task role unavailable")
		}
		for _, op := range t.OperationIDs {
			for _, registered := range runtimeCatalog.Operations {
				if registered.OperationID == op && registered.Available && !contains(d.OperationIDs, op) {
					return fmt.Errorf("required operation missing: %s", op)
				}
			}
		}
		return nil
	}
	return fmt.Errorf("task not registered")
}
func TaskTypes(d Definition) []string {
	out := []string{}
	if d.RoleID == nil {
		return out
	}
	for _, t := range drama.Catalog().Tasks {
		if t.RoleID == *d.RoleID && t.Available {
			out = append(out, t.TaskType)
		}
	}
	sort.Strings(out)
	return out
}
