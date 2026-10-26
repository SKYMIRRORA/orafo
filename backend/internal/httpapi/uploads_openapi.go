package httpapi

import "orafo/internal/domain"

func registerUploadsOpenAPI(paths, schemas domain.Row) {
	registerImportBatchesOpenAPI(paths, schemas)
	operation := func(summary string, input, output domain.Row) domain.Row {
		r := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Success", "content": domain.Row{"application/json": domain.Row{"schema": output}}}, "default": domain.Row{"description": "Structured error", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}}}
		if input != nil {
			r["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": input}}}
		}
		return r
	}
	id, str, n := UUIDSchema(), StringSchema(), intSchema()
	input := obj(domain.Row{"id": id, "projectId": id, "branchId": id, "entityId": id, "relativePath": str, "importBatchId": id, "importBatchItemId": id, "name": str, "kind": domain.Row{"type": "string", "enum": []string{"image", "audio", "video", "text", "brand-svg"}}, "mimeType": str, "size": domain.Row{"type": "integer", "minimum": 1}, "sha256": domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}}, "id", "projectId", "branchId", "name", "kind", "mimeType", "size", "sha256")
	props := domain.Row{}
	for k, v := range input["properties"].(domain.Row) {
		props[k] = v
	}
	for k, v := range (domain.Row{"chunkSize": n, "state": domain.Row{"type": "string", "enum": []string{"uploading", "checking", "completed", "failed", "cancelled", "expired"}}, "errorCode": str, "errorMessage": str, "receivedBytes": n, "parts": arr(obj(domain.Row{"part": n, "size": n, "sha256": str}, "part", "size", "sha256")), "result": obj(domain.Row{"asset": ref("Asset"), "take": ref("Take")}, "asset", "take"), "expiresAt": str, "createdAt": str, "updatedAt": str}) {
		props[k] = v
	}
	schemas["UploadInput"] = input
	schemas["UploadSession"] = obj(props, "id", "projectId", "branchId", "name", "kind", "mimeType", "size", "sha256", "chunkSize", "state", "receivedBytes", "parts", "expiresAt", "createdAt", "updatedAt")
	list := operation("List own durable upload sessions for an explicit project and branch", nil, obj(domain.Row{"items": arr(ref("UploadSession")), "quota": obj(domain.Row{"usedBytes": n, "reservedBytes": n, "limitBytes": n, "limits": domain.Row{"type": "object", "additionalProperties": n}}, "usedBytes", "reservedBytes", "limitBytes", "limits")}, "items", "quota"))
	list["parameters"] = []domain.Row{{"name": "projectId", "in": "query", "required": true, "schema": id}, {"name": "branchId", "in": "query", "required": true, "schema": id}}
	paths["/uploads"] = domain.Row{"get": list, "post": operation("Reserve quota and create idempotent frozen upload intent", ref("UploadInput"), ref("UploadSession"))}
	params := []domain.Row{{"name": "uploadID", "in": "path", "required": true, "schema": id}}
	paths["/uploads/{uploadID}"] = domain.Row{"parameters": params, "get": operation("Read confirmed chunks and reconcile lost completion receipt", nil, ref("UploadSession"))}
	put := operation("Upload exactly one immutable verified chunk; retry same bytes safely", nil, ref("UploadSession"))
	put["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/octet-stream": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}
	put["parameters"] = []domain.Row{{"name": "sha256", "in": "query", "required": true, "schema": str}}
	paths["/uploads/{uploadID}/parts/{part}"] = domain.Row{"parameters": append(append([]domain.Row{}, params...), domain.Row{"name": "part", "in": "path", "required": true, "schema": domain.Row{"type": "integer", "minimum": 0}}), "put": put}
	paths["/uploads/{uploadID}/complete"] = domain.Row{"parameters": params, "post": operation("Verify full file, probe actual media and register exactly one candidate Asset/Take", nil, ref("UploadSession"))}
	paths["/uploads/{uploadID}/cancel"] = domain.Row{"parameters": params, "post": operation("Cancel pending upload; registered assets cannot be cancelled", nil, ref("UploadSession"))}
}
