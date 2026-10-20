package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

func validateSeriesStep(v domain.SeriesStepPlanV1) error {
	if e := v.Request.Validate(); e != nil {
		return e
	}
	if e := v.Command.Validate(); e != nil {
		return e
	}
	v = normalizeSeriesStep(v)
	copy := v
	copy.Digest = ""
	c, r, s := v.Command, v.Request, v.Scope
	expectedType := map[string]string{"output-create": "entity.create", "candidate-adopt": "take.select", "package-publish": "asset.import"}[r.Kind]
	if r.Kind == "speech" {
		expectedType = seriesSpeechCommandType(*r.Speech)
	}
	if v.SchemaVersion != 1 || v.Kind != "series-step-plan" || Hash(string(marshalJSON(copy))) != v.Digest || !domain.ValidSHA256(v.DraftDigest) || len(v.Changes) < 1 || len(c.EditLeases) != 0 || c.Type != expectedType || c.CommandID != domain.SeriesAdaptationDerivedIDV1(r.OperationID, "command", r.Kind) || c.CorrelationID != r.OperationID || c.CausationID != "" || c.WorkspaceID != s.WorkspaceID || c.ProjectID != s.ProjectID || c.BranchID != s.BranchID || c.BranchID != r.BranchID || c.Actor.Kind != "user" || c.Actor.ID != s.ActorID {
		return seriesStepConflict("原适配操作计划身份或摘要不完整")
	}
	if r.Kind == "speech" {
		return validateSeriesSpeechChanges(v)
	}
	if r.Kind == "package-publish" {
		return validateSeriesPackageChanges(v)
	}
	if r.Kind == "candidate-adopt" {
		return validateSeriesAdoptChanges(v)
	}
	if len(v.RequiredEditLeases) != 0 || len(v.Changes) != 2 {
		return seriesStepConflict("建立位置的完整变更组不一致")
	}
	var body domain.Row
	if json.Unmarshal(c.Payload, &body) != nil || !domain.ValidProjectRecipeID(domain.String(body, "id")) || len(body) != 6 {
		return seriesStepConflict("输出位置内容无法核对")
	}
	target := domain.String(body, "id")
	if len(c.Scope.EntityIDs) != 1 || c.Scope.EntityIDs[0] != target || c.ExpectedRevisions[target] != 0 {
		return seriesStepConflict("输出位置范围不能扩大")
	}
	seen := map[string]bool{}
	for _, ch := range v.Changes {
		if !domain.ValidProjectRecipeID(ch.ResourceID) || seen[ch.ResourceType] || ch.Before != nil || ch.After == nil || domain.String(ch.After, "id") != ch.ResourceID {
			return seriesStepConflict("原计划必须完整创建一组输出位置")
		}
		seen[ch.ResourceType] = true
		switch ch.ResourceType {
		case "entity":
			if ch.ResourceID != target {
				return seriesStepConflict("输出对象身份不一致")
			}
		case "boardItem":
			if ch.ResourceID != domain.FilmDerivedID(c.CommandID, "series-output-create", "boardItem/0") || domain.String(ch.After, "entity_id") != target {
				return seriesStepConflict("画布入口身份不一致")
			}
		default:
			return seriesStepConflict("建立输出位置不能包含其他修改")
		}
	}
	if !seen["entity"] || !seen["boardItem"] {
		return seriesStepConflict("输出位置修改组不完整")
	}
	return nil
}

func validateSeriesAdoptChanges(v domain.SeriesStepPlanV1) error {
	c := v.Command
	var body domain.Row
	if json.Unmarshal(c.Payload, &body) != nil || len(body) != 1 || domain.String(body, "id") != v.Request.Candidate.TakeID || len(c.Scope.EntityIDs) != 1 || len(c.Scope.UsageIDs) != 0 || len(c.Scope.BoardItemIDs) != 0 {
		return seriesStepConflict("采用候选不能扩大到其他对象或使用范围")
	}
	target := c.Scope.EntityIDs[0]
	seen := map[string]bool{}
	entities, chosen := 0, 0
	for _, ch := range v.Changes {
		key := ch.ResourceType + ":" + ch.ResourceID
		if seen[key] || ch.Before == nil || ch.After == nil || domain.String(ch.Before, "id") != ch.ResourceID || domain.String(ch.After, "id") != ch.ResourceID {
			return seriesStepConflict("采用修改组重复或不完整")
		}
		seen[key] = true
		if ch.ResourceType == "entity" {
			if ch.ResourceID != target {
				return seriesStepConflict("采用修改了其他对象")
			}
			entities++
		} else if ch.ResourceType == "take" {
			if domain.String(ch.Before, "entity_id") != target || domain.String(ch.After, "entity_id") != target {
				return seriesStepConflict("采用修改了其他候选")
			}
			selected, ok := ch.After["selected"].(bool)
			if !ok {
				return seriesStepConflict("候选选择事实不完整")
			}
			if ch.ResourceID == v.Request.Candidate.TakeID {
				if !selected || domain.String(ch.After, "status") != "accepted" {
					return seriesStepConflict("原候选未被明确采用")
				}
				chosen++
			} else if selected {
				return seriesStepConflict("不能同时采用其他候选")
			}
		} else {
			return seriesStepConflict("采用候选不能包含其他修改")
		}
	}
	if entities != 1 || chosen != 1 {
		return seriesStepConflict("原采用完整修改组缺项")
	}
	return nil
}
