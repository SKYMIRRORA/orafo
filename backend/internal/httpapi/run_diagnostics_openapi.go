package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerRunDiagnosticsOpenAPI(paths, schemas domain.Row) {
	b := runtimeCoreTypes{schemas}
	schemas["RuntimeRunDiagnosticsV1"] = b.object(reflect.TypeOf(harness.RunDiagnosticsV1{}), false)
	parameter := func(name, in string) domain.Row {
		return domain.Row{"name": name, "in": in, "required": true, "schema": domain.Row{"type": "string", "format": "uuid"}}
	}
	paths["/runtime/runs/{runID}/diagnostics"] = domain.Row{"get": domain.Row{
		"operationId": "getRuntimeRunDiagnostics", "summary": "Read original Run parameters, attempts, lifecycle events and ledger fee records",
		"description": "Private/no-store GET, freshly reauthenticated developer browser cookie plus original author/workspace/project/branch and specialized Run access. Only projectId and branchId, once each; no request body. Bounded readonly repeatable-read projection: at most32 original attempts and200 allowlisted event metadata rows. The original Run is loaded internally for scope/authority. The response has no prompt, conversation, request/result bodies, endpoint or credential. No execution, replay, adoption or ledger writes. Parameters identify original Run snapshot vs original attempt request; configuration-layer provenance and per-HTTP spans currently unrecorded remain explicit omissions. Attempt record timestamps are not provider latency. Quote/version/reservation/settlement/release come only from the original operation's ledger record as exact int64 decimal strings, never current model pricing or inferred zero. A recorded reservation is not an independently proven quote approval or supplier settlement. Unknown preserves original IDs and holds.",
		"tags":        []string{"Runtime"}, "security": []domain.Row{{"sessionCookie": []string{}}}, "parameters": []domain.Row{parameter("runID", "path"), parameter("projectId", "query"), parameter("branchId", "query")},
		"responses": domain.Row{"200": domain.Row{"description": "Original metadata snapshot with explicit collection boundaries", "headers": domain.Row{"Cache-Control": domain.Row{"schema": domain.Row{"type": "string", "const": "private, no-store"}}}, "content": domain.Row{"application/json": domain.Row{"schema": ref("RuntimeRunDiagnosticsV1")}}}, "400": domain.Row{"description": "Invalid scope/body or malformed original ledger"}, "401": domain.Row{"description": "Current identity required"}, "403": domain.Row{"description": "Developer session or original access required"}, "404": domain.Row{"description": "Original author or exact scope mismatch"}, "409": domain.Row{"description": "Original Run changed during read"}},
	}}
}
