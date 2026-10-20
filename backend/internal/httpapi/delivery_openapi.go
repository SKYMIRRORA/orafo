package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func deliveryCommandPayloadSchemas() map[string]domain.Row {
	id := UUIDSchema()
	return map[string]domain.Row{
		"delivery.saveDraft":         obj(domain.Row{"id": id, "briefId": id, "bindings": arr(briefTypeSchema(reflect.TypeOf(domain.DeliveryBinding{}))), "rebase": boolSchema(), "useContext": briefTypeSchema(reflect.TypeOf(domain.DeliveryUseContext{}))}, "id", "briefId", "bindings"),
		"delivery.freeze":            obj(domain.Row{"id": id, "draftId": id, "useCheckDigest": domain.Row{"type": "string"}, "useDecision": briefTypeSchema(reflect.TypeOf(domain.DeliveryUseDecisionInput{}))}, "id", "draftId"),
		"delivery.seal":              obj(domain.Row{"id": id, "deliveryRevisionId": id}, "id", "deliveryRevisionId"),
		"delivery.useDecision":       obj(domain.Row{"deliveryRevisionId": id, "useDecision": briefTypeSchema(reflect.TypeOf(domain.DeliveryUseDecisionInput{}))}, "deliveryRevisionId", "useDecision"),
		"delivery.revokeUseDecision": obj(domain.Row{"id": id, "deliveryRevisionId": id, "decisionId": id, "reason": domain.Row{"type": "string"}}, "id", "deliveryRevisionId", "decisionId", "reason"),
	}
}
func registerDeliveryOpenAPI(paths, schemas domain.Row) {
	paths["/projects/{projectID}/delivery/commands/{commandID}"] = domain.Row{"get": domain.Row{"summary": "Read original saved delivery command receipt without executing; viewer/reviewer allowed by current project visibility; missing remains unknown", "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Original identity/result plus exact hash input; legacy receipts explicitly cannot prove the complete request", "content": domain.Row{"application/json": domain.Row{"schema": ref("DeliveryCommandReceipt")}}}, "404": domain.Row{"description": "No completed receipt visible; never triggers a POST or proves failure"}, "503": domain.Row{"description": "Stored original request could not be verified; retain original identity and query only"}}}}
	schemas["DeliveryCommandReceipt"] = obj(domain.Row{
		"schemaVersion": domain.Row{"type": "integer", "enum": []int{1}},
		"state":         domain.Row{"type": "string", "enum": []string{"accepted", "legacy_unverifiable"}},
		"commandId":     UUIDSchema(), "type": domain.Row{"type": "string"}, "actorId": UUIDSchema(),
		"result":           ref("CommandResult"),
		"request":          domain.Row{"oneOf": []domain.Row{ref("Command"), {"type": "null"}}},
		"canonicalRequest": domain.Row{"type": []string{"string", "null"}, "description": "Exact UTF-8 Go JSON hash input with editLeases excluded; hash these bytes, then compare parsed request semantics to the original prepared command. Null only for legacy_unverifiable."},
		"requestHash":      domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"},
	}, "schemaVersion", "state", "commandId", "type", "actorId", "result", "request", "canonicalRequest", "requestHash")
	schemas["DeliveryBinding"] = briefTypeSchema(reflect.TypeOf(domain.DeliveryBinding{}))
	schemas["DeliveryFile"] = briefTypeSchema(reflect.TypeOf(domain.DeliveryFile{}))
	schemas["DeliveryPreflight"] = briefTypeSchema(reflect.TypeOf(domain.DeliveryPreflight{}))
	schemas["DeliverySourceSummary"] = briefTypeSchema(reflect.TypeOf(domain.DeliverySourceSummary{}))
	schemas["DeliveryUseCheck"] = briefTypeSchema(reflect.TypeOf(domain.DeliveryUseCheck{}))
	schemas["DeliveryUseDecision"] = briefTypeSchema(reflect.TypeOf(domain.DeliveryUseDecision{}))
	schemas["DeliveryUseDecisionInput"] = briefTypeSchema(reflect.TypeOf(domain.DeliveryUseDecisionInput{}))
	schemas["DeliveryUseContext"] = briefTypeSchema(reflect.TypeOf(domain.DeliveryUseContext{}))
	paths["/projects/{projectID}/delivery/source/{renderID}"] = domain.Row{"get": domain.Row{"summary": "Read-only SHA verification of original dependencies in the selected final render snapshot; creates no ZIP or revision", "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Verified fixed source graph and timestamp"}, "409": domain.Row{"description": "Source integrity mismatch"}}}}
	for suffix, summary := range map[string]string{"": "Read branch checklist, bound actual outputs and immutable delivery revisions", "/{deliveryID}": "Read exact delivery files, scoped review and fixed manifest", "/{deliveryID}/download": "Download deterministic fixed file ZIP; original approval remains historical on import"} {
		paths["/projects/{projectID}/delivery"+suffix] = domain.Row{"get": domain.Row{"summary": summary, "parameters": []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Authorized fixed delivery result"}}}}
	}
	for _, action := range []string{"freeze", "seal"} {
		paths["/projects/{projectID}/delivery/"+action] = domain.Row{"post": domain.Row{"summary": "Verify physical file SHA256 and commit delivery " + action, "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("Command")}}}, "responses": domain.Row{"200": domain.Row{"description": "Idempotent command receipt"}, "409": domain.Row{"description": "Stale revision or incomplete current scoped approval"}}}}
	}
}
