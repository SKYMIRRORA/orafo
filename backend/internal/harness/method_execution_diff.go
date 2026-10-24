package harness

import (
	"encoding/json"
	"reflect"
	"sort"
)

// Compare the published JSON contract, so new execution fields cannot disappear
// from previews when the contract grows. Stable stage IDs keep changed edges and
// budgets attached to their original stage rather than an array position.
func methodExecutionDifferences(before, after *MethodExecutionV1) []MethodDifference {
	if reflect.DeepEqual(before, after) {
		return nil
	}
	if before == nil {
		return []MethodDifference{{Kind: "execution.added", Name: "分阶段执行规则", After: after}}
	}
	if after == nil {
		return []MethodDifference{{Kind: "execution.removed", Name: "分阶段执行规则", Before: before}}
	}
	var old, next map[string]any
	_ = json.Unmarshal(marshal(before), &old)
	_ = json.Unmarshal(marshal(after), &next)
	result := []MethodDifference{}
	for _, field := range methodDiffKeys(old, next) {
		if reflect.DeepEqual(old[field], next[field]) {
			continue
		}
		if field == "stages" {
			result = append(result, methodStageDifferences(old[field], next[field])...)
		} else {
			result = append(result, MethodDifference{Kind: "execution." + field + ".changed", Name: methodExecutionFieldName(field), Before: old[field], After: next[field]})
		}
	}
	return result
}

func methodDiffKeys(before, after map[string]any) []string {
	keys := map[string]bool{}
	for key := range before {
		keys[key] = true
	}
	for key := range after {
		keys[key] = true
	}
	result := make([]string, 0, len(keys))
	for key := range keys {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

func methodExecutionFieldName(field string) string {
	names := map[string]string{
		"imageContext": "图像制作材料范围",
		"size":         "图像尺寸", "schemaVersion": "执行规则版本", "kind": "执行方式", "targets": "制作目标与允许类型", "results": "最终交付映射",
		"title": "阶段名称", "target": "制作目标", "roleId": "执行角色", "roleRevision": "角色版本", "recipe": "制作方式", "instructions": "阶段说明",
		"dependsOn": "前置阶段", "textInputs": "文字输入来源", "output": "阶段交付", "requiresReview": "人工确认要求",
		"maxSteps": "制作步骤上限", "maxImages": "图片数量上限", "maxAudio": "音频数量上限", "maxVideos": "视频数量上限", "maxOutputTokens": "输出 token 上限", "maxDurationSeconds": "最长执行时间",
	}
	if name := names[field]; name != "" {
		return name
	}
	return "执行字段「" + field + "」"
}

func methodStageIndex(value any) ([]string, map[string]map[string]any, bool) {
	stages, ok := value.([]any)
	if !ok {
		return nil, nil, false
	}
	ids, index := []string{}, map[string]map[string]any{}
	for _, item := range stages {
		stage, ok := item.(map[string]any)
		if !ok {
			return nil, nil, false
		}
		id, ok := stage["id"].(string)
		if !ok || id == "" || index[id] != nil {
			return nil, nil, false
		}
		ids = append(ids, id)
		index[id] = stage
	}
	return ids, index, true
}

func methodStageDifferences(before, after any) []MethodDifference {
	oldIDs, old, oldOK := methodStageIndex(before)
	newIDs, next, nextOK := methodStageIndex(after)
	if !oldOK || !nextOK {
		return []MethodDifference{{Kind: "execution.stages.changed", Name: "全部执行阶段", Before: before, After: after}}
	}
	result := []MethodDifference{}
	for _, id := range newIDs {
		stage, previous := next[id], old[id]
		title, _ := stage["title"].(string)
		name := title + "（" + id + "）"
		if previous == nil {
			result = append(result, MethodDifference{Kind: "execution.stage.added", Name: name, After: stage})
			continue
		}
		for _, field := range methodDiffKeys(previous, stage) {
			if reflect.DeepEqual(previous[field], stage[field]) {
				continue
			}
			if field == "budget" {
				oldBudget, oldValid := previous[field].(map[string]any)
				newBudget, newValid := stage[field].(map[string]any)
				if oldValid && newValid {
					for _, key := range methodDiffKeys(oldBudget, newBudget) {
						if !reflect.DeepEqual(oldBudget[key], newBudget[key]) {
							result = append(result, MethodDifference{Kind: "execution.stage.budget." + key + ".changed", Name: name + " · " + methodExecutionFieldName(key), Before: oldBudget[key], After: newBudget[key]})
						}
					}
					continue
				}
			}
			result = append(result, MethodDifference{Kind: "execution.stage." + field + ".changed", Name: name + " · " + methodExecutionFieldName(field), Before: previous[field], After: stage[field]})
		}
	}
	for _, id := range oldIDs {
		if next[id] == nil {
			title, _ := old[id]["title"].(string)
			result = append(result, MethodDifference{Kind: "execution.stage.removed", Name: title + "（" + id + "）", Before: old[id]})
		}
	}
	// Include insertion/removal positions as well as a reorder of existing stages.
	if !reflect.DeepEqual(oldIDs, newIDs) {
		result = append(result, MethodDifference{Kind: "execution.stages.order.changed", Name: "执行阶段顺序", Before: oldIDs, After: newIDs})
	}
	return result
}
