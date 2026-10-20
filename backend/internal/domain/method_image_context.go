package domain

import (
	"bytes"
	"encoding/json"
)

const FrozenVisualImageContextV1 = "frozen-visual-v1"

func ValidateDomainImageContext(value string) error {
	if value != "" && value != FrozenVisualImageContextV1 {
		return E("method_image_context_invalid", "图像材料范围必须使用明确支持的固定版本")
	}
	return nil
}
func validateDomainImageContextJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	if value, ok := fields["imageContext"]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return E("method_image_context_invalid", "图像材料范围不可为null")
	}
	return nil
}
func (v *StoryMethodExecutionV1) UnmarshalJSON(raw []byte) error {
	if e := validateStoryIdeaContextJSON(raw); e != nil {
		return e
	}
	if e := validateDomainImageContextJSON(raw); e != nil {
		return e
	}
	type plain StoryMethodExecutionV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "kind", "adapter", "packageSHA256", "maxShots", "stages"}); e != nil {
		return e
	}
	*v = StoryMethodExecutionV1(p)
	return v.Validate()
}
