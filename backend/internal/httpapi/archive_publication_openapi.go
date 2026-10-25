package httpapi

import "orafo/internal/domain"

func registerArchivePublicationOpenAPI(paths, schemas domain.Row) {
	text := StringSchema()
	nonnegative := domain.Row{"type": "integer", "format": "int64", "minimum": 0}
	identity := domain.Row{"type": "string", "minLength": 1, "maxLength": 300}
	state := domain.Row{"type": "string", "enum": []string{"reserved", "publishing", "awaiting_reconciliation", "not_published", "committed"}}
	hash := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	schemas["ArchiveImportPending"] = obj(domain.Row{"operationId": identity, "name": text, "state": state, "reservedBytes": nonnegative, "updatedAt": domain.Row{"type": "string", "format": "date-time"}}, "operationId", "name", "state", "reservedBytes", "updatedAt")
	schemas["ArchiveImportObject"] = obj(domain.Row{"sourceAssetId": UUIDSchema(), "sha256": hash, "storageKey": text, "size": domain.Row{"type": "integer", "format": "int64", "minimum": 1}, "state": domain.Row{"type": "string", "enum": []string{"planned", "publishing", "published"}}, "observedExisting": boolSchema()}, "sourceAssetId", "sha256", "storageKey", "size", "state", "observedExisting")
	schemas["ArchiveImportOperation"] = obj(domain.Row{"operationId": identity, "archiveSha256": hash, "name": text, "state": state, "reservedBytes": nonnegative, "projectId": nullable(UUIDSchema()), "branchId": nullable(UUIDSchema()), "updatedAt": domain.Row{"type": "string", "format": "date-time"}, "objects": arr(ref("ArchiveImportObject"))}, "operationId", "archiveSha256", "name", "state", "reservedBytes", "projectId", "branchId", "objects")
	jsonResponse := func(description string, schema domain.Row) domain.Row {
		return domain.Row{"description": description, "content": domain.Row{"application/json": domain.Row{"schema": schema}}}
	}
	paths["/projects/import-operations/{operationID}"] = domain.Row{"get": domain.Row{
		"summary":    "Read only the current author's original import operation after rechecking current editing membership; private, no-store; no republish or automatic execution",
		"parameters": []domain.Row{{"name": "operationID", "in": "path", "required": true, "schema": identity}},
		"responses": domain.Row{
			"200": jsonResponse("Original durable journal or legacy committed import receipt; object storage and SQL remain independent effects", ref("ArchiveImportOperation")),
			"400": domain.Row{"description": "Invalid original operation identity"},
			"401": domain.Row{"description": "Authentication required"},
			"403": domain.Row{"description": "Current author no longer has editing membership"},
			"404": domain.Row{"description": "No visible original receipt; not proof that an earlier external publication did not occur. Retain the same operation ID"},
			"503": domain.Row{"description": "Observation unavailable; retain the original operation and quota reservation"},
		},
	}}
	post := paths["/projects/import"].(domain.Row)["post"].(domain.Row)
	post["summary"] = "Validate a ZIP and durably reserve full media capacity before object publication; atomically commit only SQL graph, receipt and journal; retry only the original Idempotency-Key"
	post["parameters"].([]domain.Row)[0]["schema"] = identity
	responses := post["responses"].(domain.Row)
	responses["503"] = jsonResponse("archive_import_unconfirmed: publication or SQL acknowledgement remains unknown. Retain the full reservation and original operation; GET its receipt before an explicit same-ID retry with the same archive. No automatic expiry or physical deletion", ref("Error"))
	for _, status := range []string{"200", "201", "503"} {
		responses[status].(domain.Row)["headers"] = domain.Row{"X-Archive-Operation-Id": domain.Row{"description": "Original Idempotency-Key, or server-created identity if it was omitted; preserve on an unconfirmed response", "schema": identity}}
	}
}
