package httpapi

import "orafo/internal/domain"

func registerLayerAnimationOpenAPI(paths, schemas domain.Row) {
	security := []domain.Row{{"sessionCookie": []string{}}}
	read := func(summary string, schema any) domain.Row {
		return domain.Row{"summary": summary, "security": security, "responses": domain.Row{"200": domain.Row{"description": "Original scoped local animation receipt", "content": domain.Row{"application/json": domain.Row{"schema": schema}}}, "403": domain.Row{"description": "Current project/workspace authority required"}, "404": domain.Row{"description": "Original scoped identity not found"}}}
	}
	write := func(summary string, input any) domain.Row {
		op := read(summary, rwfResponse(schemas, domain.LayerAnimationRunV1{}))
		op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": input}}}
		op["description"] = "Deterministic local layer animation only, no model/provider request. Fresh editor authority, original operation ID, design revision/digest, original asset hashes and fixed runtime profile are required. Prepare records immutable input. Execute consumes prepared state at most once. Unknown only recovers original output; no automatic re-render. Published Take is an unselected candidate; original design and manual CAS adoption remain separate."
		op["responses"].(domain.Row)["409"] = domain.Row{"description": "Original request conflicts, or animation_busy explicitly confirms the local slot refused this operation before it started; only that busy refusal permits a later explicit confirmation of the same prepared original"}
		return op
	}
	base := "/projects/{projectID}/layer-animations"
	paths["/layer-animations/capabilities"] = domain.Row{"get": read("Read actual fixed local layer-animation runtime availability", obj(domain.Row{"available": boolSchema(), "reason": StringSchema(), "engine": StringSchema(), "execution": StringSchema(), "limits": domain.Row{"type": "object", "additionalProperties": true}}, "available", "reason", "engine", "execution", "limits"))}
	paths["/projects/{projectID}/layer-animation-designs"] = domain.Row{"get": read("Read current design layer documents with server-computed complete revision digests", obj(domain.Row{"designs": arr(rwfResponse(schemas, domain.LayerAnimationDesignV1{}))}, "designs"))}
	paths[base] = domain.Row{"post": write("Prepare one immutable local animation operation without rendering", rwfResponse(schemas, domain.LayerAnimationRequestV1{}))}
	paths[base+"/{operationID}"] = domain.Row{"get": read("Recover only the original local animation operation", rwfResponse(schemas, domain.LayerAnimationRunV1{}))}
	paths[base+"/{operationID}/execute"] = domain.Row{"post": write("Execute the original prepared animation once", obj(domain.Row{"branchId": UUIDSchema(), "expectedDigest": domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}}, "branchId", "expectedDigest"))}
	paths[base+"/{operationID}/cancel"] = domain.Row{"post": write("Cancel an original prepared/running local animation", obj(domain.Row{"branchId": UUIDSchema(), "expectedDigest": domain.Row{"type": "string"}}, "branchId"))}
	for path, value := range paths {
		if path != base && path != "/layer-animations/capabilities" && path != "/projects/{projectID}/layer-animation-designs" && path != base+"/{operationID}" && path != base+"/{operationID}/execute" && path != base+"/{operationID}/cancel" {
			continue
		}
		for method, raw := range value.(domain.Row) {
			op := raw.(domain.Row)
			params := []domain.Row{}
			if path != "/layer-animations/capabilities" {
				params = append(params, domain.Row{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()})
			}
			if path == base+"/{operationID}" || path == base+"/{operationID}/execute" || path == base+"/{operationID}/cancel" {
				params = append(params, domain.Row{"name": "operationID", "in": "path", "required": true, "schema": UUIDSchema()})
			}
			if method == "get" && path != "/layer-animations/capabilities" {
				params = append(params, domain.Row{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()})
			}
			if len(params) > 0 {
				op["parameters"] = params
			}
		}
	}
}
