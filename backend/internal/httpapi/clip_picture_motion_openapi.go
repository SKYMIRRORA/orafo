package httpapi

import "orafo/internal/domain"

func clipPictureMotionSchema() domain.Row {
	integer := func(min, max int64) domain.Row { return domain.Row{"type": "integer", "minimum": min, "maximum": max} }
	return obj(domain.Row{"version": domain.Row{"type": "integer", "const": 1}, "timebase": domain.Row{"type": "integer", "const": 1000}, "interpolation": domain.Row{"type": "string", "const": "linear-bp-v1"}, "basisDurationTick": integer(1, 3600000), "offsetTick": integer(0, 3599999), "end": obj(domain.Row{"position": obj(domain.Row{"xBP": integer(-10000, 10000), "yBP": integer(-10000, 10000)}, "xBP", "yBP"), "scaleBP": integer(2500, 40000)}, "position", "scaleBP")}, "version", "timebase", "interpolation", "basisDurationTick", "offsetTick", "end")
}
func registerClipPictureMotionPayloadSchema(m map[string]domain.Row) {
	m["clip.picture-motion.set"] = obj(domain.Row{"usageId": UUIDSchema(), "visual": nullable(clipVisualSchema()), "pictureMotion": nullable(clipPictureMotionSchema())}, "usageId", "visual", "pictureMotion")
	m["clip.picture-motion.set"]["description"] = "Atomic complete visual and motion intent. Requires entity/usage scope, current usage revision and timeline edit lease. Both nullable fields must be present. The start endpoint comes only from visual."
	m["clip.upsert"]["properties"].(domain.Row)["pictureMotion"] = nullable(clipPictureMotionSchema())
}
func registerClipPictureMotionOpenAPI(paths, schemas domain.Row) {
	schemas["ClipPictureMotion"] = clipPictureMotionSchema()
	schemas["ClipSnapshot"].(domain.Row)["properties"].(domain.Row)["pictureMotion"] = nullable(ref("ClipPictureMotion"))
	id := UUIDSchema()
	positive := domain.Row{"type": "integer", "minimum": 1}
	schemas["ClipPictureMotionCommandReceipt"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "type": domain.Row{"type": "string", "const": "clip.picture-motion.set"}, "commandId": id, "workspaceId": id, "projectId": id, "branchId": id, "actorId": id, "usageId": id, "visual": nullable(ref("ClipVisual")), "pictureMotion": nullable(ref("ClipPictureMotion")), "usageRevision": positive, "durationTick": positive, "result": ref("CommandResult")}, "schemaVersion", "type", "commandId", "workspaceId", "projectId", "branchId", "actorId", "usageId", "visual", "pictureMotion", "usageRevision", "durationTick", "result")
	paths["/projects/{projectID}/clips/{usageID}/picture-motion/commands/{commandID}"] = domain.Row{"get": domain.Row{"summary": "Read the same actor's original atomic visual/motion receipt with exact +1 usage revision; 404 remains unknown and never resubmits", "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": id}, {"name": "usageID", "in": "path", "required": true, "schema": id}}, "responses": domain.Row{"200": domain.Row{"description": "Original immutable command receipt", "content": domain.Row{"application/json": domain.Row{"schema": ref("ClipPictureMotionCommandReceipt")}}}, "404": domain.Row{"description": "No visible original receipt; does not prove that the request was never sent"}}}}
}
