package creativeteam

import (
	"fmt"

	"orafo/internal/drama"
)

// MediaLimits applies only to the separate user-confirmed media entry. It does
// not change the original eleven text-task limits or approve any provider cost.
type MediaLimits struct {
	MaxImages           int `json:"maxImages"`
	MaxSpeechCharacters int `json:"maxSpeechCharacters"`
	MaxVideoSeconds     int `json:"maxVideoSeconds"`
	MaxDurationSeconds  int `json:"maxDurationSeconds"`
}

func MediaOperationFor(personaID, modality string) (string, bool) {
	return drama.MediaOperationFor(personaID, modality)
}

// ValidateMediaDefinition checks only media authority. ValidateDefinition also
// checks the immutable persona/role mapping, original limits and text policies.
func ValidateMediaDefinition(d Definition) ValidationReport {
	r := newReport()
	selected := map[string]bool{}
	for _, operationID := range d.OperationIDs {
		if !drama.IsAgentMediaOperation(operationID) {
			continue
		}
		selected[operationID] = true
		modality := map[string]string{
			drama.AgentMediaImageOperation: "image", drama.AgentMediaSpeechOperation: "speech", drama.AgentMediaVideoOperation: "video",
		}[operationID]
		allowed, ok := MediaOperationFor(d.PersonaID, modality)
		if !ok || allowed != operationID || d.RoleID == nil || *d.RoleID != d.PersonaID {
			r.Add("media_operation_not_allowed", "operationIds", "该职责不能获得此媒体制作通道: "+operationID, true)
		}
	}
	if d.MediaLimits == nil {
		if len(selected) != 0 {
			r.Add("media_limits_required", "mediaLimits", "明确开启媒体操作时必须同时保存独立媒体限制", true)
		}
		return r
	}
	limits := d.MediaLimits
	for _, bound := range []struct {
		operationID, field string
		value, maximum     int
	}{
		{drama.AgentMediaImageOperation, "maxImages", limits.MaxImages, 1},
		{drama.AgentMediaSpeechOperation, "maxSpeechCharacters", limits.MaxSpeechCharacters, 600},
		{drama.AgentMediaVideoOperation, "maxVideoSeconds", limits.MaxVideoSeconds, 30},
	} {
		if !selected[bound.operationID] {
			if bound.value != 0 {
				r.Add("media_limit_without_operation", "mediaLimits."+bound.field, "未开启对应媒体操作时限制必须为0", true)
			}
		} else if bound.value < 1 || bound.value > bound.maximum {
			r.Add("media_limit_out_of_bounds", "mediaLimits."+bound.field, fmt.Sprintf("范围 1..%d", bound.maximum), true)
		}
	}
	if len(selected) == 0 {
		if limits.MaxDurationSeconds != 0 {
			r.Add("media_limit_without_operation", "mediaLimits.maxDurationSeconds", "未开启媒体操作时媒体期限必须为0", true)
		}
	} else if limits.MaxDurationSeconds < 1 || limits.MaxDurationSeconds > 1800 {
		r.Add("media_limit_out_of_bounds", "mediaLimits.maxDurationSeconds", "范围 1..1800秒；实际期限还须与原deadlineMs取较小值", true)
	}
	return r
}

// CheckMediaDefinition never falls back to a default or legacy definition.
// Save/stage/activation, current authorization, quote, inputs, provider and
// effective deadline checks remain mandatory in the dedicated runtime path.
func CheckMediaDefinition(d Definition, operationID string) error {
	if !drama.IsAgentMediaOperation(operationID) {
		return fmt.Errorf("media operation not registered")
	}
	r := ValidateDefinition(d)
	if !r.Valid || !r.Executable {
		return fmt.Errorf("media definition is not executable")
	}
	if !contains(d.OperationIDs, operationID) || d.MediaLimits == nil {
		return fmt.Errorf("media operation was not explicitly enabled")
	}
	return nil
}
