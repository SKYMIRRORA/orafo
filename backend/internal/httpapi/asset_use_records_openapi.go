package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func assetUseValuesSchema() domain.Row {
	v := briefTypeSchema(reflect.TypeOf(domain.AssetUseValues{}))
	p := v["properties"].(domain.Row)
	str := func(n int) domain.Row { return domain.Row{"type": "string", "maxLength": n} }
	enum := func(s ...string) domain.Row { return domain.Row{"type": "string", "enum": s} }
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	p["sourceName"], p["creator"] = str(300), str(300)
	p["sourceUrl"] = str(2048)
	p["sourceNotes"], p["restrictionsText"] = str(4000), str(4000)
	p["proofs"] = domain.Row{"type": "array", "maxItems": 10, "items": obj(domain.Row{"id": UUIDSchema(), "title": str(200), "text": str(4000), "url": str(2048)}, "id", "title", "text", "url")}
	p["purposes"] = obj(domain.Row{"mode": enum("unspecified", "unrestricted", "only"), "values": domain.Row{"type": "array", "uniqueItems": true, "maxItems": 3, "items": enum("internal_review", "client_delivery", "public_distribution")}}, "mode", "values")
	p["commercialUse"] = enum("unspecified", "allowed", "forbidden")
	p["originalDistribution"] = enum("unspecified", "allowed", "forbidden")
	p["validFrom"] = str(64)
	p["expiry"] = obj(domain.Row{"mode": enum("unspecified", "none", "at"), "at": str(64)}, "mode", "at")
	p["timeZone"] = str(100)
	v["description"] = "User declarations only; serialized max64KiB. No unknown/null/duplicate keys. HTTP(S) URLs without credentials, whitespace, control or backslash. only requires nonempty purposes; other modes require []. Proof requires text or URL. RFC3339 instants include offset matching IANA timeZone, from inclusive and expiry exclusive; no implicit date conversion."
	return v
}
func assetUsePayloadSchemas() map[string]domain.Row {
	return map[string]domain.Row{"assetUse.save": obj(domain.Row{"assetId": UUIDSchema(), "values": assetUseValuesSchema(), "reason": domain.Row{"type": "string", "minLength": 1, "maxLength": 1000}, "confirmImported": boolSchema()}, "assetId", "values", "reason")}
}
func registerAssetUseRecordsOpenAPI(paths, schemas domain.Row) {
	schemas["AssetUseValues"] = assetUseValuesSchema()
	schemas["AssetUseRecord"] = briefTypeSchema(reflect.TypeOf(domain.AssetUseRecord{}))
	schemas["AssetUseRecord"].(domain.Row)["properties"].(domain.Row)["values"] = ref("AssetUseValues")
	schemas["AssetUseHistory"] = briefTypeSchema(reflect.TypeOf(domain.AssetUseHistoryPage{}))
	historyItem := schemas["AssetUseHistory"].(domain.Row)["properties"].(domain.Row)["items"].(domain.Row)["items"].(domain.Row)
	historyItem["properties"].(domain.Row)["record"] = ref("AssetUseRecord")
	if s, ok := schemas["Snapshot"].(domain.Row); ok {
		s["properties"].(domain.Row)["assetUseRecords"] = arr(ref("AssetUseRecord"))
	}
	response := func(v domain.Row) domain.Row {
		return domain.Row{"description": "Authenticated current scope, no-store; user records are not a licence certificate", "content": domain.Row{"application/json": domain.Row{"schema": v}}}
	}
	base := "/projects/{projectID}/assets/{assetID}/use-record"
	branch := domain.Row{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}
	for suffix, output := range map[string]domain.Row{"": obj(domain.Row{"record": ref("AssetUseRecord"), "limits": domain.Row{"type": "object", "additionalProperties": intSchema()}}, "record", "limits"), "/history": ref("AssetUseHistory"), "/commands/{commandID}": obj(domain.Row{"commandId": UUIDSchema(), "type": domain.Row{"type": "string", "const": "assetUse.save"}, "actorId": UUIDSchema(), "branchId": UUIDSchema(), "assetId": UUIDSchema(), "result": ref("CommandResult")}, "commandId", "type", "actorId", "branchId", "assetId", "result")} {
		params := []domain.Row{branch}
		if suffix == "/history" {
			params = append(params, domain.Row{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50, "default": 20}}, domain.Row{"name": "cursor", "in": "query", "schema": domain.Row{"type": "string", "maxLength": 1024}})
		}
		paths[base+suffix] = domain.Row{"get": domain.Row{"summary": "Read exact project asset use record, immutable history or original command receipt", "parameters": params, "responses": domain.Row{"200": response(output), "400": domain.Row{"description": "Unknown/duplicate/invalid query"}, "401": domain.Row{"description": "Unauthenticated"}, "403": domain.Row{"description": "Access revoked"}, "404": domain.Row{"description": "Scoped resource or receipt unavailable; no automatic resubmission"}, "503": domain.Row{"description": "Stored identity/declaration unavailable"}}}}
	}
	paths[base+"/commands"] = domain.Row{"post": domain.Row{"summary": "Atomic exact-asset declaration revision with explicit reason, CAS and stable commandId; imported allowance confirmation is explicit", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("Command")}}}, "responses": domain.Row{"200": response(ref("CommandResult")), "400": domain.Row{"description": "Invalid declaration"}, "403": domain.Row{"description": "Current role cannot edit"}, "409": domain.Row{"description": "CAS/identity conflict or archived project"}}}}
}
