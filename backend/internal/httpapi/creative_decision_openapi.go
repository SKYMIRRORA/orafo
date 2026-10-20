package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/harness"
	"reflect"
	"sort"
)

func registerCreativeDecisionOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{"CreativeIdentityV1": harness.CreativeIdentityV1{}, "CreativeOptionV1": harness.CreativeOptionV1{}, "CreativeRejectionV1": harness.CreativeRejectionV1{}, "CreativeEvidenceV1": harness.CreativeEvidenceV1{}, "CreativeRecordV1": harness.CreativeRecordV1{}, "CreativePinV1": harness.CreativePinV1{}, "CreativeCreateV1": harness.CreativeCreateV1{}, "CreativeReceiptV1": harness.CreativeReceiptV1{}, "CreativeSourceV1": harness.CreativeSourceV1{}, "CreativeSourcesV1": harness.CreativeSourcesV1{}, "CreativeProductionTaskSpec": harness.ProductionTaskSpec{}, "CreativeProductionSpec": harness.ProductionSpec{}} {
		schemas[name] = memoryTypeSchema(reflect.TypeOf(value))
	}
	props := func(n string) domain.Row { return schemas[n].(domain.Row)["properties"].(domain.Row) }
	id, str, integer := UUIDSchema(), StringSchema(), intSchema()
	constant := func(v string) domain.Row { return domain.Row{"type": "string", "const": v} }
	enum := func(v ...string) domain.Row { return domain.Row{"type": "string", "enum": v} }
	schemas["CreativeSelectorV1"] = obj(domain.Row{"kind": constant("declared-default"), "optionSetDigest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}, "optionId": id}, "kind", "optionSetDigest", "optionId")
	schemas["CreativeProfileV1"] = domain.Row{"oneOf": []domain.Row{obj(domain.Row{"mode": enum("human-required", "offer-options"), "deciderId": id, "selector": domain.Row{"type": "null"}}, "mode", "deciderId", "selector"), obj(domain.Row{"mode": constant("autonomous"), "deciderId": id, "selector": ref("CreativeSelectorV1")}, "mode", "deciderId", "selector")}}
	props("CreativeCreateV1")["profile"] = ref("CreativeProfileV1")
	props("CreativeCreateV1")["options"] = domain.Row{"type": "array", "items": ref("CreativeOptionV1"), "minItems": 2, "maxItems": 8}
	props("CreativeCreateV1")["matter"] = enum("visual.palette", "visual.lighting")
	variants := []domain.Row{}
	for _, action := range []string{"create", "choose", "reject-options", "defer", "delegate", "configure", "cancel", "reopen"} {
		p := domain.Row{"schemaVersion": domain.Row{"type": "integer", "const": 1}, "messageId": id, "branchId": id, "requestId": id, "expectedRevision": domain.Row{"type": "integer", "minimum": 1}, "action": constant(action)}
		required := []string{"schemaVersion", "messageId", "branchId", "requestId", "expectedRevision", "action"}
		if action == "create" {
			p["expectedRevision"] = domain.Row{"type": "integer", "const": 0}
			p["create"] = ref("CreativeCreateV1")
			required = append(required, "create")
		} else {
			for _, k := range []string{"expectedPlanRevision", "expectedTaskRevision", "expectedProfileRevision"} {
				p[k] = domain.Row{"type": "integer", "minimum": 1}
				required = append(required, k)
			}
			switch action {
			case "choose":
				p["optionId"] = id
				p["reason"] = str
				required = append(required, "optionId")
			case "reject-options":
				p["rejections"] = domain.Row{"type": "array", "items": ref("CreativeRejectionV1"), "minItems": 1, "maxItems": 8}
				required = append(required, "rejections")
			default:
				p["reason"] = str
				required = append(required, "reason")
				if action == "delegate" {
					p["deciderId"] = id
					required = append(required, "deciderId")
				}
				if action == "configure" {
					p["profile"] = ref("CreativeProfileV1")
					required = append(required, "profile")
				}
			}
		}
		variants = append(variants, obj(p, required...))
	}
	schemas["CreativeCommandV1"] = domain.Row{"oneOf": variants}
	p := props("CreativeRecordV1")
	p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	p["scope"] = ref("CreativeIdentityV1")
	p["profile"] = ref("CreativeProfileV1")
	p["options"] = arr(ref("CreativeOptionV1"))
	p["evidence"] = arr(ref("CreativeEvidenceV1"))
	p["rejections"] = arr(ref("CreativeRejectionV1"))
	p["matter"] = enum("visual.palette", "visual.lighting")
	p["state"] = enum("pending", "deferred", "resolved", "cancelled")
	p["effectiveState"] = enum("pending", "deferred", "resolved", "cancelled", "invalidated", "superseded")
	schemas["CreativeListV1"] = obj(domain.Row{"items": arr(ref("CreativeRecordV1")), "nextAfter": str}, "items", "nextAfter")
	common := props("CreativeReceiptV1")
	receipts := []domain.Row{}
	for _, state := range []string{"accepted", "rejected", "not_found"} {
		p := domain.Row{}
		required := []string{}
		for k, v := range common {
			p[k] = v
			required = append(required, k)
		}
		p["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
		p["kind"] = constant("creative-decision-command")
		p["state"] = constant(state)
		p["scope"] = ref("CreativeIdentityV1")
		p["command"] = ref("CreativeCommandV1")
		p["record"] = ref("CreativeRecordV1")
		p["canonicalRequest"] = str
		p["requestHash"] = str
		p["recordedAt"] = domain.Row{"type": "string", "format": "date-time"}
		if state == "rejected" {
			p["record"] = domain.Row{"type": "null"}
		}
		if state == "not_found" {
			for _, k := range []string{"command", "record", "canonicalRequest", "requestHash", "recordedAt"} {
				p[k] = domain.Row{"type": "null"}
			}
			p["requestId"] = constant("")
		}
		sort.Strings(required)
		receipts = append(receipts, obj(p, required...))
	}
	schemas["CreativeReceiptV1"] = domain.Row{"oneOf": receipts}
	props("CreativeSourceV1")["payload"] = domain.Row{"type": "object", "additionalProperties": true}
	props("CreativeSourceV1")["changes"] = arr(domain.Row{"type": "object", "additionalProperties": true})
	props("CreativeSourceV1")["canonicalAvailability"] = enum("original_canonical_available", "legacy_unverifiable")
	props("CreativeSourcesV1")["items"] = arr(ref("CreativeSourceV1"))
	props("CreativeProductionTaskSpec")["creativeMatters"] = domain.Row{"type": "array", "items": enum("visual.palette", "visual.lighting"), "maxItems": 2, "uniqueItems": true}
	props("CreativeProductionSpec")["tasks"] = arr(ref("CreativeProductionTaskSpec"))
	props("MemoryPromptRender")["creativeDecisions"] = arr(ref("CreativePinV1"))
	for suffix, result := range map[string]string{"creative-decision-commands": "CreativeReceiptV1", "creative-decision-receipts/{messageID}": "CreativeReceiptV1", "creative-decisions/{requestID}": "CreativeRecordV1", "creative-decisions": "CreativeListV1", "creative-decision-sources": "CreativeSourcesV1"} {
		parameters := []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": id}}
		method := "get"
		op := domain.Row{"summary": "Read original scoped decisions; historical receipts remain distinct from current effective state"}
		if suffix == "creative-decision-commands" {
			method = "post"
			op["summary"] = "Commit one strict original decision command; no provider call, scheduler or adoption authorization"
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("CreativeCommandV1")}}}
		} else {
			parameters = append(parameters, domain.Row{"name": "branchId", "in": "query", "required": true, "schema": id})
		}
		if suffix == "creative-decision-receipts/{messageID}" {
			parameters = append(parameters, domain.Row{"name": "messageID", "in": "path", "required": true, "schema": id})
		}
		if suffix == "creative-decisions/{requestID}" {
			parameters = append(parameters, domain.Row{"name": "requestID", "in": "path", "required": true, "schema": id})
		}
		if suffix == "creative-decisions" || suffix == "creative-decision-sources" {
			parameters = append(parameters, domain.Row{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50}})
			if suffix == "creative-decisions" {
				parameters = append(parameters, domain.Row{"name": "after", "in": "query", "schema": id})
			} else {
				parameters = append(parameters, domain.Row{"name": "afterEvent", "in": "query", "schema": integer})
			}
		}
		op["parameters"] = parameters
		responses := domain.Row{"200": domain.Row{"description": "Original receipt or actual readonly projection", "content": domain.Row{"application/json": domain.Row{"schema": ref(result)}}}, "400": domain.Row{"description": "Strict shape invalid; no durable rejection"}, "403": domain.Row{"description": "Current permission unavailable"}, "404": domain.Row{"description": "No visible original resource"}, "503": domain.Row{"description": "Temporary failure, preserve original identity"}}
		if method == "post" {
			responses["409"] = domain.Row{"description": "Original durable business rejection or identity conflict", "content": domain.Row{"application/json": domain.Row{"schema": domain.Row{"oneOf": []domain.Row{ref("CreativeReceiptV1"), obj(domain.Row{"error": obj(domain.Row{"code": str, "message": str}, "code", "message")}, "error")}}}}}
		}
		op["responses"] = responses
		paths["/runtime/projects/{projectID}/"+suffix] = domain.Row{method: op}
	}
}
