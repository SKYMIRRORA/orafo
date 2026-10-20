package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func speechCommandPayloadSchemas() map[string]domain.Row {
	id := UUIDSchema()
	return map[string]domain.Row{
		"speech.initialize":   obj(domain.Row{"id": id, "entityId": id}, "id", "entityId"),
		"speech.voice.create": obj(domain.Row{"id": id, "voice": briefTypeSchema(reflect.TypeOf(domain.VoiceVersion{}))}, "id", "voice"),
		"speech.save":         obj(domain.Row{"id": id, "segments": arr(obj(domain.Row{"id": id, "text": StringSchema(), "voiceVersionId": StringSchema(), "pauseAfterMs": intSchema()}, "id", "text", "voiceVersionId", "pauseAfterMs"))}, "id", "segments"),
		"speech.lock":         obj(domain.Row{"id": id, "segmentId": id, "locked": boolSchema()}, "id", "segmentId", "locked"),
		"speech.adopt":        obj(domain.Row{"id": id, "segmentId": id, "takeId": id}, "id", "segmentId", "takeId"),
	}
}
