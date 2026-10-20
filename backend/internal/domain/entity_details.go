package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Knowledge is presence, not approval. Confirmation belongs to a saved version.
type DetailValue struct {
	Value     string `json:"value"`
	Knowledge string `json:"knowledge"`
}
type DetailBody struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Name          string                 `json:"name"`
	Fields        map[string]DetailValue `json:"fields"`
	SourceNature  string                 `json:"sourceNature"`
	SourceNote    string                 `json:"sourceNote"`
	SourceTakeID  string                 `json:"sourceTakeId,omitempty"`
}
type DetailPin struct {
	IdentityVersionID string                 `json:"identityVersionId"`
	StateVersionIDs   []string               `json:"stateVersionIds"`
	Overrides         map[string]DetailValue `json:"overrides,omitempty"`
}
type DetailFieldDefinition struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}
type ResolvedDetailPin struct {
	IdentityVersionID string                 `json:"identityVersionId"`
	StateVersionIDs   []string               `json:"stateVersionIds"`
	Versions          []Row                  `json:"versions"`
	Effective         map[string]DetailValue `json:"effective"`
	Sources           map[string]Row         `json:"sources"`
	Text              string                 `json:"text"`
	Digest            string                 `json:"digest"`
}

func DetailFields(entityType, kind string) []DetailFieldDefinition {
	if kind == "identity" {
		switch entityType {
		case "character":
			return []DetailFieldDefinition{{"distinctiveTraits", "识别特征"}, {"bodyDescription", "体貌说明"}, {"identityDescription", "身份说明"}}
		case "product":
			return []DetailFieldDefinition{{"model", "型号 / SKU"}, {"capacity", "容量"}, {"shape", "形体"}, {"dimensions", "尺寸说明"}, {"function", "功能事实"}}
		case "location":
			return []DetailFieldDefinition{{"layout", "空间关系"}, {"fixedElements", "固定物"}, {"unseenStructure", "未见区域"}}
		}
	}
	switch entityType + ":" + kind {
	case "character:costume":
		return []DetailFieldDefinition{{"clothing", "服装"}, {"material", "材质"}, {"props", "画面道具"}}
	case "character:expression":
		return []DetailFieldDefinition{{"description", "表情描述"}}
	case "character:pose":
		return []DetailFieldDefinition{{"description", "姿势描述"}}
	case "product:productVariant":
		return []DetailFieldDefinition{{"material", "材质"}, {"finish", "表面"}, {"packagingText", "包装文字"}}
	case "location:environment":
		return []DetailFieldDefinition{{"timeOfDay", "时段"}, {"weather", "天气"}, {"lighting", "光照"}}
	}
	return nil
}
func DetailKindLabel(kind string) string {
	return map[string]string{"identity": "身份 / 空间基准", "costume": "服装", "expression": "表情", "pose": "姿势", "productVariant": "材质与包装", "environment": "天气与时段"}[kind]
}
func ValidateDetailValue(v DetailValue) error {
	if v.Knowledge != "known" && v.Knowledge != "unknown" && v.Knowledge != "none" {
		return E("invalid_argument", "字段需要已知、未知或明确无的状态")
	}
	if utf8.RuneCountInString(v.Value) > 4000 {
		return E("invalid_argument", "实体字段最多4000字符")
	}
	if v.Knowledge != "known" && strings.TrimSpace(v.Value) != "" {
		return E("invalid_argument", "未知或明确无的字段不能同时保存推测值")
	}
	if v.Knowledge == "known" && strings.TrimSpace(v.Value) == "" {
		return E("invalid_argument", "已知字段需要具体内容；未提供请选择未知")
	}
	return nil
}
func ValidateDetailBody(entityType, kind string, b DetailBody) error {
	defs := DetailFields(entityType, kind)
	if len(defs) == 0 {
		return E("invalid_argument", "此实体类型不支持该资料维度")
	}
	if b.SchemaVersion != 1 || strings.TrimSpace(b.Name) == "" || utf8.RuneCountInString(b.Name) > 100 {
		return E("invalid_argument", "资料需要schemaVersion 1及最多100字符的名称")
	}
	if b.SourceNature != "recorded" && b.SourceNature != "creative" && b.SourceNature != "unspecified" {
		return E("invalid_argument", "来源性质无效")
	}
	if utf8.RuneCountInString(b.SourceNote) > 4000 {
		return E("invalid_argument", "来源说明最多4000字符")
	}
	if b.SourceTakeID != "" && !ValidID(b.SourceTakeID) {
		return E("invalid_argument", "原件Take身份无效")
	}
	if len(b.Fields) != len(defs) {
		return E("invalid_argument", "必须明确各字段为已知、未知或明确无")
	}
	for _, d := range defs {
		v, ok := b.Fields[d.Key]
		if !ok {
			return E("invalid_argument", "缺少字段："+d.Label)
		}
		if e := ValidateDetailValue(v); e != nil {
			return e
		}
	}
	return nil
}

// IDs may change during branch/archive remapping; semantic content and source
// bytes remain hash protected. The scoped resolver separately checks ownership.
func DetailContentHash(kind string, b DetailBody, source Row) string {
	b.SourceTakeID = ""
	encoded, _ := json.Marshal(Row{"kind": kind, "body": b, "sourceSHA256": source["sha256"], "sourceMIME": source["mimeType"], "sourceSize": source["size"]})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
func ValidateDetailPinShape(p DetailPin) error {
	if !ValidID(p.IdentityVersionID) || len(p.StateVersionIDs) > 3 {
		return E("invalid_argument", "资料引用需要一个身份版本及最多三个状态版本")
	}
	seen := map[string]bool{p.IdentityVersionID: true}
	for _, id := range p.StateVersionIDs {
		if !ValidID(id) || seen[id] {
			return E("invalid_argument", "资料版本身份无效或重复")
		}
		seen[id] = true
	}
	if len(p.Overrides) > 10 {
		return E("invalid_argument", "目标字段覆盖过多")
	}
	for k, v := range p.Overrides {
		if strings.HasPrefix(k, "identity.") || len(strings.Split(k, ".")) != 2 {
			return E("invalid_argument", "目标覆盖只能修改选定状态的有限字段")
		}
		if e := ValidateDetailValue(v); e != nil {
			return e
		}
	}
	return nil
}
func DetailValueText(v DetailValue) string {
	if v.Knowledge == "unknown" {
		return "未知（未作推断）"
	}
	if v.Knowledge == "none" {
		return "明确无"
	}
	return v.Value
}
func DetailEffectiveText(effective map[string]DetailValue, sources map[string]Row) string {
	keys := make([]string, 0, len(effective))
	for k := range effective {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := []string{"固定实体资料（资料确认不等于模型输出符合；不得把未知补成事实）："}
	for _, k := range keys {
		lines = append(lines, fmt.Sprintf("%s = %s；来源=%s", k, DetailValueText(effective[k]), String(sources[k], "label")))
	}
	return strings.Join(lines, "\n")
}
