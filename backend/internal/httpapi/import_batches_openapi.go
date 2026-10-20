package httpapi

import "orafo/internal/domain"

func registerImportBatchesOpenAPI(paths, schemas domain.Row) {
	id, str, num := UUIDSchema(), StringSchema(), intSchema()
	operation := func(summary string, input, output domain.Row) domain.Row {
		v := domain.Row{"summary": summary, "responses": domain.Row{"200": domain.Row{"description": "Success", "content": domain.Row{"application/json": domain.Row{"schema": output}}}, "default": domain.Row{"description": "Structured error", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}}}}
		if input != nil {
			v["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": input}}}
		}
		return v
	}
	item := obj(domain.Row{"id": id, "relativePath": str, "name": str, "size": domain.Row{"type": "integer", "minimum": 0}, "mimeType": str, "kind": str}, "id", "relativePath", "name", "size", "mimeType", "kind")
	schemas["ImportItemInput"] = item
	schemas["ImportBatchInput"] = obj(domain.Row{"id": id, "projectId": id, "branchId": id, "name": str, "items": domain.Row{"type": "array", "minItems": 1, "maxItems": 1000, "items": ref("ImportItemInput")}}, "id", "projectId", "branchId", "name", "items")
	props := domain.Row{}
	for k, v := range item["properties"].(domain.Row) {
		props[k] = v
	}
	for k, v := range (domain.Row{"ordinal": num, "sha256": str, "uploadId": id, "state": str, "decision": str, "duplicateAssetId": id, "duplicateItemId": id, "errorCode": str, "errorMessage": str, "result": obj(domain.Row{"asset": ref("Asset"), "take": ref("Take")}, "asset", "take"), "revision": num, "receivedBytes": num}) {
		props[k] = v
	}
	schemas["ImportItem"] = obj(props, "id", "relativePath", "name", "size", "mimeType", "kind", "ordinal", "sha256", "state", "revision", "receivedBytes")
	schemas["ImportBatch"] = obj(domain.Row{"id": id, "projectId": id, "branchId": id, "name": str, "revision": num, "createdAt": str, "items": arr(ref("ImportItem"))}, "id", "projectId", "branchId", "name", "revision", "createdAt", "items")
	schemas["ImportDuplicate"] = obj(domain.Row{"kind": domain.Row{"type": "string", "enum": []string{"asset", "item"}}, "id": id, "name": str, "relativePath": str, "size": num, "sha256": str, "usageCount": num}, "kind", "id", "name", "size", "sha256", "usageCount")
	schemas["ImportInspection"] = obj(domain.Row{"item": ref("ImportItem"), "exact": arr(ref("ImportDuplicate")), "sameName": arr(ref("ImportDuplicate"))}, "item", "exact", "sameName")
	listing := operation("Read own import manifests in one authorized project and branch", nil, obj(domain.Row{"items": arr(ref("ImportBatch")), "maxItems": num}, "items", "maxItems"))
	listing["parameters"] = []domain.Row{{"name": "projectId", "in": "query", "required": true, "schema": id}, {"name": "branchId", "in": "query", "required": true, "schema": id}}
	paths["/import-batches"] = domain.Row{"get": listing, "post": operation("Persist complete ordered manifest before hashing; reject invalid files independently", ref("ImportBatchInput"), ref("ImportBatch"))}
	params := []domain.Row{{"name": "batchID", "in": "path", "required": true, "schema": id}}
	paths["/import-batches/{batchID}"] = domain.Row{"parameters": params, "get": operation("Read stable item identities and authoritative upload outcomes", nil, ref("ImportBatch"))}
	itemParams := append(append([]domain.Row{}, params...), domain.Row{"name": "itemID", "in": "path", "required": true, "schema": id})
	paths["/import-batches/{batchID}/items/{itemID}/inspect"] = domain.Row{"parameters": itemParams, "post": operation("Freeze full-file hash and check authorized project or earlier batch item duplicates", obj(domain.Row{"expectedRevision": num, "sha256": domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}}, "expectedRevision", "sha256"), ref("ImportInspection"))}
	paths["/import-batches/{batchID}/items/{itemID}/decision"] = domain.Row{"parameters": itemParams, "post": operation("Record explicit keep, skipped, or cancelled outcome without adopting existing content", obj(domain.Row{"expectedRevision": num, "action": domain.Row{"type": "string", "enum": []string{"keep", "skip", "cancel"}}, "duplicateAssetId": id, "duplicateItemId": id}, "expectedRevision", "action"), ref("ImportInspection"))}
}
