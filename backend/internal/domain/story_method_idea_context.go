package domain

import (
	"bytes"
	"encoding/json"
)

const AdmittedStoryGoalV1 = "admitted-goal-v1"

func ValidateStoryIdeaContext(value string) error {
	if value != "" && value != AdmittedStoryGoalV1 {
		return E("story_method_idea_context_invalid", "原话起稿材料范围必须使用明确支持的固定版本")
	}
	return nil
}
func validateStoryIdeaContextJSON(raw []byte) error {
	var f map[string]json.RawMessage
	if e := json.Unmarshal(raw, &f); e != nil {
		return e
	}
	if v, ok := f["ideaContext"]; ok && bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
		return E("story_method_idea_context_invalid", "原话起稿材料范围不可为null")
	}
	return nil
}
