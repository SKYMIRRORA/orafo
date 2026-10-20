package domain

import (
	"bytes"
	"encoding/json"
)

// This is a proposal-only wire schema. Byte budgets, unique local identities and
// scene/source relationships are checked by DecodeStoryOutlineSuggestion.
// Each call returns fresh maps so a future tool registry cannot mutate the
// compiler's contract through a shared schema instance.
func StoryOutlineSuggestionSchema() Row {
	text := func(limit int) Row { return Row{"type": "string", "minLength": 1, "maxLength": limit} }
	key := func() Row { return Row{"type": "string", "pattern": storyLocalKey.String()} }
	object := func(properties Row, required []string) Row {
		return Row{"type": "object", "additionalProperties": false, "properties": properties, "required": required}
	}
	scene := object(Row{"localKey": key(), "heading": text(200), "actionKey": key(), "action": text(16000)}, []string{"localKey", "heading", "actionKey", "action"})
	shot := object(Row{"localKey": key(), "sceneKey": key(), "sourceKey": key(), "title": text(200), "description": text(10000), "durationSeconds": Row{"type": "number", "exclusiveMinimum": 0, "maximum": 3600}}, []string{"localKey", "sceneKey", "sourceKey", "title", "description", "durationSeconds"})
	return object(Row{
		"schemaVersion": Row{"type": "integer", "const": 1},
		"title":         text(200), "synopsis": text(16000),
		"scenes":      Row{"type": "array", "minItems": 1, "maxItems": 12, "items": scene},
		"shots":       Row{"type": "array", "minItems": 1, "maxItems": 36, "items": shot},
		"assumptions": Row{"type": "array", "maxItems": 32, "items": text(1000)},
	}, []string{"schemaVersion", "title", "synopsis", "scenes", "shots", "assumptions"})
}

func storyObject(raw []byte, out any, required []string) error {
	if len(raw) > StoryOutlineMaxPlanBytes {
		return storyError("body", "起稿资料超过可提交大小")
	}
	if e := DecodeTextRevisionObjectStrict(raw, out, required, nil); e != nil {
		return storyError("body", "起稿 JSON 缺少字段、含未知字段、重复字段或无效文字")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return storyError("body", "起稿 JSON 含未知字段或错误类型")
	}
	return nil
}
func (v *StoryOutlineScene) UnmarshalJSON(raw []byte) error {
	type plain StoryOutlineScene
	return storyObject(raw, (*plain)(v), []string{"localKey", "heading", "actionKey", "action"})
}
func (v *StoryOutlineShot) UnmarshalJSON(raw []byte) error {
	type plain StoryOutlineShot
	return storyObject(raw, (*plain)(v), []string{"localKey", "sceneKey", "sourceKey", "title", "description", "durationSeconds"})
}
func (v *StoryOutlineSuggestion) UnmarshalJSON(raw []byte) error {
	type plain StoryOutlineSuggestion
	return storyObject(raw, (*plain)(v), []string{"schemaVersion", "title", "synopsis", "scenes", "shots", "assumptions"})
}
func (v *StoryOutlineInput) UnmarshalJSON(raw []byte) error {
	type plain StoryOutlineInput
	return storyObject(raw, (*plain)(v), []string{"schemaVersion", "runId", "sessionId", "branchId", "idea", "briefId", "briefRevision", "briefDigest", "readReferences", "budget"})
}
func (v *StoryOutlineBudget) UnmarshalJSON(raw []byte) error {
	type plain StoryOutlineBudget
	return storyObject(raw, (*plain)(v), []string{"maxSteps", "maxImages", "maxAudio", "maxVideos", "maxOutputTokens", "maxDurationSeconds"})
}
func (v *StoryOutlineProposal) UnmarshalJSON(raw []byte) error {
	type plain StoryOutlineProposal
	return storyObject(raw, (*plain)(v), []string{"schemaVersion", "id", "runId", "inputDigest", "suggestion"})
}
func (v *StoryOutlineDraft) UnmarshalJSON(raw []byte) error {
	type plain StoryOutlineDraft
	return storyObject(raw, (*plain)(v), []string{"revision", "suggestion", "selectedSceneKeys", "selectedShotKeys"})
}
func (v *StoryOutlineScope) UnmarshalJSON(raw []byte) error {
	type plain StoryOutlineScope
	return storyObject(raw, (*plain)(v), []string{"workspaceId", "projectId", "branchId", "actorId", "boardId", "briefId", "projectRevision", "branchRevision", "boardRevision", "briefRevision", "briefDigest"})
}
func DecodeStoryOutlineSuggestion(raw []byte) (StoryOutlineSuggestion, error) {
	var v StoryOutlineSuggestion
	if len(raw) > StoryOutlineMaxBytes {
		return v, storyError("suggestion", "结构化建议超过 128 KiB")
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	return v, ValidateStoryOutlineSuggestion(v)
}
func DecodeStoryOutlinePlan(raw []byte) (StoryOutlinePlan, error) {
	var v StoryOutlinePlan
	e := storyObject(raw, &v, []string{"kind", "schemaVersion", "compilerVersion", "scope", "commandId", "inputDigest", "proposalId", "proposalDigest", "draftRevision", "draftDigest", "scriptEntityId", "scriptDocumentId", "document", "entities", "boardItems", "commandScope", "expectedRevisions", "digest"})
	return v, e
}
