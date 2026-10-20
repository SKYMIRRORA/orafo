package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
)

func registerLongVideoHistoryOpenAPI(paths, schemas domain.Row) {
	b := researchSchemaBuilder{schemas: schemas}
	for name, v := range map[string]any{"LongVideoHistoryItemV1": harness.LongVideoHistoryItemV1{}, "LongVideoHistoryPageV1": harness.LongVideoHistoryPageV1{}, "LongVideoHistorySummaryV1": harness.LongVideoHistorySummaryV1{}, "LongVideoHistoryRecordV1": harness.LongVideoHistoryRecordV1{}, "LongVideoHistoryRecordsV1": harness.LongVideoHistoryRecordsV1{}} {
		schemas[name] = b.structure(reflect.TypeOf(v))
	}
	props := func(n string) domain.Row { return schemas[n].(domain.Row)["properties"].(domain.Row) }
	enum := func(v ...string) domain.Row { return domain.Row{"type": "string", "enum": v} }
	for _, n := range []string{"LongVideoHistoryPageV1", "LongVideoHistorySummaryV1", "LongVideoHistoryRecordsV1"} {
		props(n)["schemaVersion"] = domain.Row{"const": 1}
	}
	item := props("LongVideoHistoryItemV1")
	item["invocationId"] = UUIDSchema()
	item["admissionState"] = enum("accepted", "rejected")
	item["stage"] = enum("rejected", "suggestion", "authoring", "adopted", "complete")
	item["availability"] = enum("rejected", "complete", "ended", "ending", "read-only", "expired", "install-disabled", "paused", "available")
	item["control"] = enum("", "pause", "cancel")
	states := enum("", "queued", "running", "waiting_input", "waiting_approval", "waiting_external", "pausing", "paused", "interrupted", "cancel_requested", "succeeded", "failed", "cancelled")
	item["parentState"] = states
	item["modelState"] = states
	props("LongVideoHistoryPageV1")["items"] = domain.Row{"type": "array", "items": ref("LongVideoHistoryItemV1"), "maxItems": 50}
	records := props("LongVideoHistoryRecordsV1")
	records["recordsDigest"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	records["records"] = domain.Row{"type": "array", "items": ref("LongVideoHistoryRecordV1"), "minItems": 1, "maxItems": 4096}
	rec := props("LongVideoHistoryRecordV1")
	rec["id"] = UUIDSchema()
	rec["kind"] = enum("admission", "action", "adopt", "cover", "cover-review", "package")
	rec["state"] = enum("accepted", "applied", "rejected")
	rec["requestHash"] = domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	const base = "/projects/{projectID}/long-video-methods/invocations"
	for _, kind := range []string{"list", "summary", "records"} {
		p, out := base, "LongVideoHistoryPageV1"
		parameters := []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}
		if kind == "list" {
			parameters = append(parameters, domain.Row{"in": "query", "name": "limit", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50}}, domain.Row{"in": "query", "name": "cursor", "schema": domain.Row{"type": "string", "maxLength": 4096}})
		} else {
			p += "/{invocationID}/" + kind
			if kind == "summary" {
				out = "LongVideoHistorySummaryV1"
			} else {
				out = "LongVideoHistoryRecordsV1"
			}
		}
		entry, ok := paths[p].(domain.Row)
		if !ok {
			entry = domain.Row{}
		}
		entry["get"] = domain.Row{"parameters": parameters, "responses": domain.Row{"200": domain.Row{"description": "Current authorized server history; GET never advances original production", "content": domain.Row{"application/json": domain.Row{"schema": ref(out)}}}, "403": domain.Row{"description": "Current membership denied"}, "404": domain.Row{"description": "Original author record unavailable in this scope"}}}
		paths[p] = entry
	}
}
