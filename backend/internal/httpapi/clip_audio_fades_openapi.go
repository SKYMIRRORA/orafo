package httpapi

import "orafo/internal/domain"

func clipAudioFadesSchema() domain.Row {
	tick := domain.Row{"type": "integer", "minimum": 0, "maximum": domain.MaxAudioFadesDurationTick}
	s := obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "curve": domain.Row{"type": "string", "const": "linear-amplitude"}, "basisDurationTick": domain.Row{"type": "integer", "minimum": 1, "maximum": domain.MaxAudioFadesDurationTick}, "offsetTick": tick, "fadeInTick": tick, "fadeOutTick": tick}, "schemaVersion", "curve", "basisDurationTick", "offsetTick", "fadeInTick", "fadeOutTick")
	s["description"] = "Per audio-track usage linear-amplitude envelope in 1000 ticks/s. Retained current window length is clip.durationTick. offset+duration<=basis; fadeIn+fadeOut<=basis. Zero/zero canonicalizes to null. At 48kHz effective endpoints use samples-1; trim/split retain the basis and increment offset, never restart a slope."
	return s
}
func registerClipAudioFadesPayloadSchema(m map[string]domain.Row) {
	tick := domain.Row{"type": "integer", "minimum": 0, "maximum": domain.MaxAudioFadesDurationTick}
	m["clip.audio.fades.set"] = obj(domain.Row{"usageId": UUIDSchema(), "audioFades": nullable(obj(domain.Row{"fadeInTick": tick, "fadeOutTick": tick}, "fadeInTick", "fadeOutTick"))}, "usageId", "audioFades")
	m["clip.audio.fades.set"]["description"] = "Requires target entity+usage scope, usage+track expected revisions, current timeline lease and unlocked audio track. A non-null save probes the original bytes and supported first audio stream; null clears without probing. Server builds basis=current duration and offset=0. Independent audio usages may reference a video asset. Only audioFades changes; captions are untouched. Later envelope writes including ABA prevent undo."
	m["clip.upsert"]["properties"].(domain.Row)["audioFades"] = nullable(clipAudioFadesSchema())
}
func registerClipAudioFadesOpenAPI(paths, schemas domain.Row) {
	schemas["ClipAudioFades"] = clipAudioFadesSchema()
	schemas["ClipSnapshot"].(domain.Row)["properties"].(domain.Row)["audioFades"] = nullable(ref("ClipAudioFades"))
	id := UUIDSchema()
	nonnegative := domain.Row{"type": "integer", "minimum": 0, "maximum": 9007199254740991}
	positive := domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}
	props := domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "usageRevision": positive, "trackRevision": positive, "startTick": nonnegative, "sourceInTick": nonnegative, "durationTick": positive, "timebase": domain.Row{"type": "integer", "const": 1000}, "sourceTimebase": domain.Row{"type": "integer", "const": 1000}, "playbackRate": obj(domain.Row{"numerator": positive, "denominator": positive}, "numerator", "denominator"), "volume": domain.Row{"type": "number", "minimum": 0, "maximum": 4}, "trackMuted": boolSchema(), "audioFades": nullable(ref("ClipAudioFades")), "sourceSHA256": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "sourceSize": positive, "audio": obj(domain.Row{"streamIndex": domain.Row{"type": "integer", "minimum": 0, "maximum": 63}, "sampleRate": domain.Row{"type": "integer", "minimum": 1, "maximum": 192000}, "channels": domain.Row{"type": "integer", "enum": []int{1, 2}}}, "streamIndex", "sampleRate", "channels")}
	for _, k := range []string{"workspaceId", "projectId", "branchId", "usageId", "entityId", "takeId", "assetId", "trackId"} {
		props[k] = id
	}
	schemas["ClipAudioFadesCheck"] = obj(props, "schemaVersion", "workspaceId", "projectId", "branchId", "usageId", "entityId", "takeId", "assetId", "trackId", "usageRevision", "trackRevision", "startTick", "sourceInTick", "durationTick", "timebase", "sourceTimebase", "playbackRate", "volume", "trackMuted", "audioFades", "sourceSHA256", "sourceSize", "audio")
	schemas["ClipAudioFadesCommandReceipt"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "commandId": id, "type": domain.Row{"type": "string", "const": "clip.audio.fades.set"}, "workspaceId": id, "projectId": id, "branchId": id, "actorId": id, "usageId": id, "durationTick": positive, "audioFades": nullable(ref("ClipAudioFades")), "result": ref("CommandResult")}, "schemaVersion", "commandId", "type", "workspaceId", "projectId", "branchId", "actorId", "usageId", "durationTick", "audioFades", "result")
	params := []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": id}, {"name": "usageID", "in": "path", "required": true, "schema": id}}
	paths["/projects/{projectID}/clips/{usageID}/audio-fades"] = domain.Row{"get": domain.Row{"summary": "Read current authorized audio usage and actual source audio; no writes or provider requests", "parameters": params, "responses": domain.Row{"200": domain.Row{"description": "Fresh current descriptor; not write authorization", "content": domain.Row{"application/json": domain.Row{"schema": ref("ClipAudioFadesCheck")}}}, "409": domain.Row{"description": "Locked or changed usage"}, "422": domain.Row{"description": "Unsupported source or missing real audio"}, "429": domain.Row{"description": "Bounded probe capacity busy"}}}}
	paths["/projects/{projectID}/clips/{usageID}/audio-fades/commands/{commandID}"] = domain.Row{"get": domain.Row{"summary": "Read only the exact actor/workspace/project/branch/usage original saved receipt, including after undo/deletion; 404 remains unknown", "parameters": params, "responses": domain.Row{"200": domain.Row{"description": "Canonical envelope and duration from original result", "content": domain.Row{"application/json": domain.Row{"schema": ref("ClipAudioFadesCommandReceipt")}}}, "404": domain.Row{"description": "Original receipt not visible; preserve identity and only retry GET"}}}}
}
