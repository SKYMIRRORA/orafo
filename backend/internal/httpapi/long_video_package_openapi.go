package httpapi

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func registerLongVideoPackageOpenAPI(paths, schemas domain.Row) {
	b := researchSchemaBuilder{schemas: schemas}
	for _, v := range []any{data.LongVideoPackageRequestV1{}, data.LongVideoPackagePlanV1{}, data.LongVideoPackageManifestV1{}, data.LongVideoPackageReceiptV1{}, LongVideoPackagePublishHTTPV1{}} {
		t := reflect.TypeOf(v)
		schemas[t.Name()] = b.structure(t)
	}
	props := func(n string) domain.Row { return schemas[n].(domain.Row)["properties"].(domain.Row) }
	constant := func(v any) domain.Row { return domain.Row{"const": v} }
	sha := domain.Row{"type": "string", "pattern": "^[a-f0-9]{64}$"}
	integer := func(a, z int64) domain.Row { return domain.Row{"type": "integer", "minimum": a, "maximum": z} }
	for _, n := range []string{"LongVideoPackageRequestV1", "LongVideoPackagePlanV1", "LongVideoPackageManifestV1", "LongVideoPackageReceiptV1"} {
		props(n)["schemaVersion"] = constant(1)
	}
	for _, key := range []string{"invocationId", "branchId", "operationId"} {
		props("LongVideoPackageRequestV1")[key] = UUIDSchema()
	}
	props("LongVideoPackageRequestV1")["name"] = domain.Row{"type": "string", "minLength": 1, "maxLength": 120}
	props("LongVideoPackageRequestV1")["expectedRevision"] = integer(1, 9007199254740991)
	props("LongVideoPackageRequestV1")["variants"] = domain.Row{"type": "array", "items": ref("LongVideoPackageSelectionV1"), "minItems": 1, "maxItems": 6}
	for _, key := range []string{"variantBranchId", "deliveryRevisionId", "coverReviewId"} {
		props("LongVideoPackageSelectionV1")[key] = UUIDSchema()
	}
	props("LongVideoPackagePlanV1")["kind"] = constant("long-video-fixed-package-preview")
	props("LongVideoPackageManifestV1")["kind"] = constant("long-video-fixed-package")
	props("LongVideoPackageReceiptV1")["kind"] = constant("long-video-fixed-package-receipt")
	props("LongVideoPackageReceiptV1")["state"] = domain.Row{"enum": []string{"not_found", "applied", "rejected"}}
	props("LongVideoPackagePlanV1")["archiveBytes"] = integer(1, 100<<20)
	for _, key := range []string{"manifestSHA256", "archiveSHA256", "digest"} {
		props("LongVideoPackagePlanV1")[key] = sha
	}
	private := b.structure(reflect.TypeOf(domain.Command{}))
	cp := private["properties"].(domain.Row)
	cp["schemaVersion"], cp["type"] = constant(1), constant("asset.import")
	cp["actor"] = obj(domain.Row{"kind": constant("user"), "id": UUIDSchema()}, "kind", "id")
	for _, key := range []string{"commandId", "workspaceId", "projectId", "branchId"} {
		cp[key] = UUIDSchema()
	}
	asset := obj(domain.Row{"id": UUIDSchema(), "name": StringSchema(), "mime_type": constant("application/zip"), "sha256": sha, "size": integer(1, 100<<20), "storage_key": StringSchema(), "width": constant(0), "height": constant(0), "duration_ms": constant(0), "metadata": obj(domain.Row{"format": constant("zip")}, "format")}, "id", "name", "mime_type", "sha256", "size", "storage_key", "width", "height", "duration_ms", "metadata")
	provenance := obj(domain.Row{"kind": constant("long-video-fixed-package"), "invocationId": UUIDSchema(), "manifestSHA256": sha}, "kind", "invocationId", "manifestSHA256")
	take := obj(domain.Row{"id": UUIDSchema(), "entity_id": UUIDSchema(), "asset_id": UUIDSchema(), "label": StringSchema(), "selected": constant(false), "provenance": provenance}, "id", "entity_id", "asset_id", "label", "selected", "provenance")
	cp["payload"] = obj(domain.Row{"asset": asset, "take": take}, "asset", "take")
	schemas["LongVideoPackageCommandV1"] = private
	props("LongVideoPackagePlanV1")["command"] = ref("LongVideoPackageCommandV1")
	const base = "/projects/{projectID}/long-video-methods/invocations/{invocationID}"
	for _, v := range []struct{ path, method, in, out string }{{base + "/package-preview", "post", "LongVideoPackageRequestV1", "LongVideoPackagePlanV1"}, {base + "/packages", "post", "LongVideoPackagePublishHTTPV1", "LongVideoPackageReceiptV1"}, {base + "/packages/{operationID}", "get", "", "LongVideoPackageReceiptV1"}} {
		op := domain.Row{"responses": domain.Row{"200": domain.Row{"description": "Original fixed package proof; every selected ratio has actual final video, subtitles, independently reviewed cover and complete original source ZIP. Maximum complete ZIP 100 MiB.", "content": domain.Row{"application/json": domain.Row{"schema": ref(v.out)}}}, "409": domain.Row{"description": "Current source, review, output, protected context or fixed package differs"}}}
		if v.method == "get" {
			op["parameters"] = []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}
		} else {
			op["requestBody"] = domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref(v.in)}}}
		}
		paths[v.path] = domain.Row{v.method: op}
	}
	paths[base+"/packages/{operationID}/download"] = domain.Row{"get": domain.Row{"parameters": []domain.Row{{"in": "query", "name": "branchId", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Actual fixed archive after current per-delivery use admission and complete byte verification", "content": domain.Row{"application/zip": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}}}}
}
