package httpapi

import "orafo/internal/domain"

func leaseProofSchema() domain.Row {
	return obj(domain.Row{"resourceKind": domain.Row{"type": "string", "enum": []string{"timeline", "mask", "document"}}, "resourceId": UUIDSchema(), "clientId": UUIDSchema(), "token": domain.Row{"type": "string", "minLength": 32, "maxLength": 128, "pattern": "^[A-Za-z0-9_-]+$", "description": "Credential for this authenticated window only; omitted from shared snapshots and audit."}, "generation": domain.Row{"type": "integer", "minimum": 1}}, "resourceKind", "resourceId", "clientId", "token", "generation")
}
func registerCollaborationOpenAPI(paths, schemas domain.Row) {
	id, str, integer := UUIDSchema(), StringSchema(), intSchema()
	stamp := domain.Row{"type": "string", "format": "date-time"}
	secret := domain.Row{"type": "string", "minLength": 32, "maxLength": 128, "pattern": "^[A-Za-z0-9_-]+$", "writeOnly": true}
	kind := domain.Row{"type": "string", "enum": []string{"timeline", "mask", "document"}}
	schemas["EditLeaseProof"] = leaseProofSchema()
	person := obj(domain.Row{"id": id, "name": str, "role": domain.Row{"type": "string", "enum": []string{"owner", "editor", "reviewer", "viewer"}}}, "id", "name", "role")
	schemas["CollaborationPerson"] = person
	resourceProps := domain.Row{"resourceKind": kind, "resourceId": id, "branchId": id, "title": str}
	schemas["LeaseResource"] = obj(resourceProps, "resourceKind", "resourceId", "branchId", "title")
	point := obj(domain.Row{"x": numberSchema(), "y": numberSchema()}, "x", "y")
	state := obj(domain.Row{"surface": domain.Row{"type": "string", "enum": []string{"canvas", "storyboard", "timeline", "overview", "brief", "mask", "text", "design"}}, "activity": domain.Row{"type": "string", "enum": []string{"viewing", "editing"}}, "objectId": id, "selection": domain.Row{"type": "array", "items": id, "maxItems": 30}, "cursor": point, "camera": obj(domain.Row{"x": numberSchema(), "y": numberSchema(), "zoom": domain.Row{"type": "number", "minimum": 0.01, "maximum": 20}}, "x", "y", "zoom"), "followingClientId": id}, "surface", "activity", "selection")
	schemas["PresenceState"] = state
	schemas["PresenceHeartbeat"] = obj(domain.Row{"clientToken": secret, "branchId": id, "sequence": domain.Row{"type": "integer", "minimum": 1, "maximum": 9007199254740991}, "state": ref("PresenceState")}, "clientToken", "branchId", "sequence", "state")
	schemas["Participant"] = obj(domain.Row{"clientId": id, "branchId": id, "user": person, "sequence": integer, "state": state, "updatedAt": stamp, "expiresAt": stamp}, "clientId", "branchId", "user", "sequence", "state", "updatedAt", "expiresAt")
	schemas["TakeoverRequest"] = obj(domain.Row{"id": id, "generation": integer, "requester": person, "clientId": id, "reason": str, "status": domain.Row{"type": "string", "enum": []string{"pending", "declined", "withdrawn", "offered", "claimed", "superseded", "expired", "revoked"}}, "createdAt": stamp, "expiresAt": stamp}, "id", "generation", "requester", "clientId", "reason", "status", "createdAt", "expiresAt")
	leaseProps := domain.Row{"generation": integer, "status": domain.Row{"type": "string", "enum": []string{"available", "held", "expired", "reserved"}}, "holder": person, "clientId": id, "expiresAt": stamp, "reservedFor": person, "reservedClientId": id, "reservedUntil": stamp, "requests": arr(ref("TakeoverRequest"))}
	for k, v := range resourceProps {
		leaseProps[k] = v
	}
	schemas["EditLease"] = obj(leaseProps, "resourceKind", "resourceId", "branchId", "title", "generation", "status", "requests")
	schemas["LeaseAction"] = obj(domain.Row{"operationId": id, "action": domain.Row{"type": "string", "enum": []string{"acquire", "renew", "release", "requestTakeover", "deny", "requestWithdraw", "takeover"}}, "clientId": id, "clientToken": secret, "token": secret, "expectedGeneration": domain.Row{"type": "integer", "minimum": 0}, "requestId": id, "reason": domain.Row{"type": "string", "maxLength": 1000}}, "operationId", "action", "clientId", "clientToken", "expectedGeneration")
	schemas["LeaseReceipt"] = obj(domain.Row{"operationId": id, "action": str, "replayed": boolSchema(), "lease": ref("EditLease"), "proof": ref("EditLeaseProof"), "requestId": id, "serverTime": stamp}, "operationId", "action", "replayed", "lease", "serverTime")
	schemas["LeaseRequirements"] = obj(domain.Row{"commandId": id, "branchId": id, "required": arr(ref("LeaseResource")), "replayed": boolSchema()}, "commandId", "branchId", "required", "replayed")
	schemas["CollaborationSnapshot"] = obj(domain.Row{"projectId": id, "branchId": id, "serverTime": stamp, "heartbeatEverySeconds": domain.Row{"type": "integer", "const": 10}, "presenceTtlSeconds": domain.Row{"type": "integer", "const": 45}, "leaseTtlSeconds": domain.Row{"type": "integer", "const": 60}, "participants": arr(ref("Participant")), "leases": arr(ref("EditLease"))}, "projectId", "branchId", "serverTime", "heartbeatEverySeconds", "presenceTtlSeconds", "leaseTtlSeconds", "participants", "leases")
	op := func(summary string, input, output domain.Row) domain.Row {
		r := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Success", "content": domain.Row{"application/json": domain.Row{"schema": output}}}, "default": domain.Row{"description": "Structured error; no work mutation", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}}}
		if input != nil {
			r["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": input}}}
		}
		return r
	}
	paths["/projects/{projectID}/presence/{clientID}"] = domain.Row{"put": op("Publish authenticated per-window heartbeat; no project revision", ref("PresenceHeartbeat"), ref("Participant")), "delete": op("Leave this authenticated window; does not silently release a lease", obj(domain.Row{"clientToken": secret}, "clientToken"), obj(domain.Row{"left": boolSchema()}, "left"))}
	paths["/projects/{projectID}/edit-leases/{resourceKind}/{resourceID}"] = domain.Row{"get": op("Read actual holder, fencing generation and takeover requests", nil, ref("EditLease")), "post": op("Owner/editor lifecycle action, exact window and generation, stable operationId", ref("LeaseAction"), ref("LeaseReceipt"))}
	paths["/projects/{projectID}/commands/lease-requirements"] = domain.Row{"post": op("Execute authorized rollback-only trial to discover exact undo/merge/timeline/mask lease resources", ref("Command"), ref("LeaseRequirements"))}
	snapshot := op("Read live branch participants and persistent leases with server time", nil, ref("CollaborationSnapshot"))
	snapshot["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "schema": id}}
	paths["/projects/{projectID}/collaboration"] = domain.Row{"get": snapshot}
	events := op("SSE snapshot each second, membership rechecked; access-revoked or unavailable closes stream", nil, nil)
	events["parameters"] = []domain.Row{{"name": "branchId", "in": "query", "schema": id}}
	events["responses"].(domain.Row)["200"] = domain.Row{"description": "snapshot data is CollaborationSnapshot; access-revoked/unavailable are structured code/message", "content": domain.Row{"text/event-stream": domain.Row{"schema": str}}}
	paths["/projects/{projectID}/collaboration/events"] = domain.Row{"get": events}
	audit := op("Read durable lease lifecycle audit; no credentials or cursor/camera history", nil, obj(domain.Row{"items": arr(domain.Row{"type": "object", "additionalProperties": true})}, "items"))
	audit["parameters"] = []domain.Row{{"name": "after", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 0}}}
	paths["/projects/{projectID}/collaboration/audit"] = domain.Row{"get": audit}
}
