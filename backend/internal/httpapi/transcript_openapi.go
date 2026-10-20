package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func transcriptCommandPayloadSchemas() map[string]domain.Row {
	id, str, integer := UUIDSchema(), StringSchema(), intSchema()
	return map[string]domain.Row{
		"transcript.start":         obj(domain.Row{"entityId": id, "takeId": id, "startTick": integer, "endTick": integer, "language": str, "granularity": domain.Row{"type": "string", "enum": []string{"sentence", "word"}}}, "entityId", "takeId", "startTick", "endTick", "language", "granularity"),
		"transcript.correct":       transcriptCorrectionSchema("id", false),
		"transcript.speakers":      obj(domain.Row{"id": id, "speakers": arr(briefTypeSchema(reflect.TypeOf(domain.TranscriptSpeaker{}))), "reason": str}, "id", "speakers"),
		"transcript.applyCaptions": obj(domain.Row{"id": id, "usageId": id, "segmentIds": arr(id), "replaceCaptionIds": arr(id), "allowClipped": boolSchema()}, "id", "usageId", "segmentIds"),
	}
}
func transcriptCorrectionSchema(idField string, film bool) domain.Row {
	patches := arr(obj(domain.Row{"id": UUIDSchema(), "text": StringSchema(), "speakerId": StringSchema(), "startTick": intSchema(), "endTick": intSchema(), "confirmTiming": boolSchema()}, "id"))
	required := []string{idField, "patches"}
	if film {
		required = append(required, "reason")
	}
	old := obj(domain.Row{idField: UUIDSchema(), "patches": patches, "reason": StringSchema()}, required...)
	replacement := obj(domain.Row{idField: UUIDSchema(), "resegment": ref("TranscriptResegmentV1"), "reason": StringSchema()}, idField, "resegment", "reason")
	branches := []domain.Row{old, replacement}
	if film {
		branches = append(branches, obj(domain.Row{idField: UUIDSchema(), "undoOriginalCommandId": UUIDSchema(), "reason": StringSchema()}, idField, "undoOriginalCommandId", "reason"))
	}
	return domain.Row{"oneOf": branches}
}
func registerTranscriptOpenAPI(paths, schemas domain.Row) {
	schemas["TranscriptResegmentV1"] = briefTypeSchema(reflect.TypeOf(domain.TranscriptResegmentV1{}))
	schemas["TranscriptResegmentSegmentV1"] = briefTypeSchema(reflect.TypeOf(domain.TranscriptResegmentSegmentV1{}))
	schemas["TranscriptResegmentV1"].(domain.Row)["properties"].(domain.Row)["segments"] = arr(ref("TranscriptResegmentSegmentV1"))
	schemas["TranscriptResegmentV1"].(domain.Row)["properties"].(domain.Row)["confirmTiming"] = domain.Row{"type": "boolean", "const": true}
	schemas["TranscriptSource"] = briefTypeSchema(reflect.TypeOf(domain.TranscriptSource{}))
	schemas["TranscriptDocument"] = briefTypeSchema(reflect.TypeOf(domain.TranscriptDocument{}))
	params := []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
	paths["/projects/{projectID}/transcriptions"] = domain.Row{"get": domain.Row{"summary": "List frozen ASR jobs and editable transcript revisions", "parameters": params, "responses": domain.Row{"200": domain.Row{"description": "Scoped jobs, transcripts and actual adapter capability"}}}, "post": domain.Row{"summary": "Commit one immutable transcription dispatch intent", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("Command")}}}, "responses": domain.Row{"202": domain.Row{"description": "Persisted command, never subtitle adoption"}}}}
	for suffix, summary := range map[string]string{"history": "Read original and corrected immutable revisions", "preview-captions": "Preview exact source to usage mapping with project and usage revisions", "reconcile": "Recover existing receipt without another provider request"} {
		method := "post"
		if suffix == "history" {
			method = "get"
		}
		paths["/projects/{projectID}/transcriptions/{transcriptID}/"+suffix] = domain.Row{method: domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Authenticated scoped result"}}}}
	}
}
