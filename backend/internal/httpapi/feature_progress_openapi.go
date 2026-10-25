package httpapi

import "orafo/internal/domain"

func registerFeatureProgressOpenAPI(paths, schemas domain.Row) {
	schemas["FeatureProgress"] = obj(domain.Row{
		"status":         domain.Row{"type": "string", "enum": []string{"current", "stale"}},
		"changedSources": arr(StringSchema()),
		"snapshot":       domain.Row{"type": "object", "additionalProperties": true, "description": "Server-owned generated document projection; progress is not a deployment or acceptance claim."},
	}, "status", "changedSources", "snapshot")
	paths["/api/v1/feature-progress"] = domain.Row{"get": domain.Row{
		"operationId": "getFeatureProgress", "summary": "Read owner-only private feature progress projection with source integrity status",
		"responses": domain.Row{"200": domain.Row{"description": "Current or explicitly stale document snapshot", "content": domain.Row{"application/json": domain.Row{"schema": ref("FeatureProgress")}}}, "403": domain.Row{"description": "Owner browser session required; bearer tokens rejected"}, "503": domain.Row{"description": "Projection unavailable"}},
	}}
	paths["/api/v1/feature-progress/source"] = domain.Row{"get": domain.Row{
		"operationId": "getFeatureProgressSource", "summary": "Read a hash-matched registered Markdown source by snapshot index",
		"parameters": []domain.Row{
			{"name": "index", "in": "query", "required": true, "schema": domain.Row{"type": "integer", "minimum": 0}},
			{"name": "path", "in": "query", "required": true, "schema": StringSchema(), "description": "Exact registered path in the caller's snapshot"},
			{"name": "sha256", "in": "query", "required": true, "schema": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "description": "Exact UTF-8/LF source digest in the caller's snapshot"},
		},
		"responses": domain.Row{"200": domain.Row{"description": "Registered original source", "content": domain.Row{"application/json": domain.Row{"schema": obj(domain.Row{"path": StringSchema(), "sha256": StringSchema(), "text": StringSchema()}, "path", "sha256", "text")}}}, "403": domain.Row{"description": "Owner browser session or permitted source required"}, "404": domain.Row{"description": "Unknown source"}, "409": domain.Row{"description": "Source changed since projection"}},
	}}
}
