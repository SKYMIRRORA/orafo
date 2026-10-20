package httpapi

import "orafo/internal/domain"

func clipRateSchema() domain.Row {
	integer := domain.Row{"type": "integer", "minimum": 1, "maximum": 1000000}
	s := obj(domain.Row{"numerator": integer, "denominator": integer}, "numerator", "denominator")
	s["description"] = "Positive source-time/timeline-time ratio from 0.25 through 4 inclusive, exactly representable with at most two decimal places; stored and returned in lowest terms. Cross-field constraints are checked by the server."
	return s
}
func registerClipRatePayloadSchema(m map[string]domain.Row) {
	m["clip.rate.set"] = obj(domain.Row{"usageId": UUIDSchema(), "playbackRate": clipRateSchema()}, "usageId", "playbackRate")
	m["clip.rate.set"]["description"] = "Change one actual video/audio usage's constant rate while preserving its exact source interval. Requires entity and usage scope, current usage revision, current revisions for each newly invalidated source-anchored caption, and a timeline lease. New duration must be an exact positive safe integer millisecond; rate equality is no_change. Any resulting same-track intersection is rejected; other clips never ripple. Target locked track, or any locked caption track when changing caption review state, rejects the command. Caption text/timing remain unchanged; newly stale anchors receive needsReview and must be explicitly reviewed before media/subtitle export. Undo is field-safe and checks scope, locked tracks and restored interval intersections."
}
func registerClipRateOpenAPI(paths, schemas domain.Row) {
	schemas["ClipRate"] = clipRateSchema()
	schemas["ClipRateCommandReceipt"] = obj(domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "commandId": UUIDSchema(), "type": domain.Row{"type": "string", "const": "clip.rate.set"}, "workspaceId": UUIDSchema(), "projectId": UUIDSchema(), "branchId": UUIDSchema(), "actorId": UUIDSchema(), "usageId": UUIDSchema(), "playbackRate": ref("ClipRate"), "durationTick": domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}, "result": ref("CommandResult")}, "schemaVersion", "commandId", "type", "workspaceId", "projectId", "branchId", "actorId", "usageId", "playbackRate", "durationTick", "result")
	paths["/projects/{projectID}/clips/{usageID}/rate/commands/{commandID}"] = domain.Row{"get": domain.Row{"summary": "Read original same-actor clip.rate.set receipt; never submits or retries; later edits or deletion do not rewrite receipt", "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}, {"name": "usageID", "in": "path", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Canonical saved rate and duration from original result, not the current clip", "content": domain.Row{"application/json": domain.Row{"schema": ref("ClipRateCommandReceipt")}}}, "404": domain.Row{"description": "Original command not visible in exact actor/workspace/project/branch/usage scope; unknown request remains unknown"}}}}
}
