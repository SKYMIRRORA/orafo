package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

// Read-only current-author navigation, separate from the ordinary Run contract.
func registerRunTraceOpenAPI(paths, schemas domain.Row) {
	b := runtimeCoreTypes{schemas}
	schemas["RuntimeRunTraceV1"] = b.object(reflect.TypeOf(harness.RunTraceV1{}), false)
	parameter := func(name, in string) domain.Row {
		return domain.Row{"name": name, "in": in, "required": true, "schema": domain.Row{"type": "string", "format": "uuid"}}
	}
	paths["/runtime/runs/{runID}/trace"] = domain.Row{"get": domain.Row{
		"operationId": "getRuntimeRunTrace", "summary": "Read verified original Run navigation and current output usage",
		"description": "Read-only, private/no-store. Requires the original Run's existing specialized read authority AND its exact current actor/workspace/project/branch. Only projectId and branchId are accepted, once each; no body. Does not expose conversation text, prompts, execution requests or media URLs. Original attempt references and registration command/event proofs must agree before returning current Take/Asset links. Adoption requires an original complete take.select proof; selected is independently the current fact. Deleted/archived sources have no navigation pointers. Unknown outcomes retain their original IDs and this GET never dispatches, adopts or publishes. Clip ticks preserve their actual timebase/rate; no replacement sourceMap is invented.",
		"tags":        []string{"Runtime"}, "security": []domain.Row{{"sessionCookie": []string{}}, {"bearerAuth": []string{}}},
		"parameters": []domain.Row{parameter("runID", "path"), parameter("projectId", "query"), parameter("branchId", "query")},
		"responses":  domain.Row{"200": domain.Row{"description": "Verified metadata and explicit omissions, never private bodies", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"$ref": "#/components/schemas/RuntimeRunTraceV1"}}}}, "400": domain.Row{"description": "Invalid or extra query/body"}, "401": domain.Row{"description": "Current identity required"}, "403": domain.Row{"description": "Current authority revoked"}, "404": domain.Row{"description": "Original Run unavailable, foreign actor or scope mismatch"}, "409": domain.Row{"description": "Current trace proof unavailable"}},
	}}
}
