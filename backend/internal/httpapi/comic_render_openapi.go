package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerComicRenderOpenAPI(paths, schemas domain.Row) {
	for name, value := range map[string]any{
		"ComicRenderScopeV1": domain.ComicRenderScopeV1{}, "ComicRenderDocumentV1": domain.ComicRenderDocumentV1{}, "ComicRenderDependencyV1": domain.ComicRenderDependencyV1{}, "ComicRenderAssetV1": domain.ComicRenderAssetV1{}, "ComicRenderSourceV1": domain.ComicRenderSourceV1{}, "ComicRenderOutputV1": domain.ComicRenderOutputV1{}, "ComicRenderResultV1": domain.ComicRenderResultV1{}, "ComicRenderSourceRequestV1": domain.ComicRenderSourceRequestV1{}, "ComicRenderPackageRequestV1": domain.ComicRenderPackageRequestV1{}, "ComicRenderBudgetV1": domain.ComicRenderBudgetV1{}, "ComicRenderAvailabilityV1": domain.ComicRenderAvailabilityV1{}, "ComicRenderSourceReplyV1": domain.ComicRenderSourceReplyV1{}, "ComicPackageFile": ComicPackageFile{}, "ComicPackageManifest": ComicPackageManifest{},
	} {
		schemas[name] = comicNonNullSchema(briefTypeSchema(reflect.TypeOf(value)))
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	for _, name := range []string{"ComicRenderSourceV1", "ComicRenderResultV1", "ComicRenderSourceRequestV1", "ComicRenderPackageRequestV1", "ComicRenderSourceReplyV1", "ComicPackageManifest"} {
		props(name)["schemaVersion"] = domain.Row{"type": "integer", "const": 1}
	}
	schemas["ComicRenderAnchorV1"] = obj(domain.Row{"panelEntityId": UUIDSchema(), "anchorId": UUIDSchema(), "state": domain.Row{"type": "string", "enum": []string{"source_bound", "needs_alignment", "source_changed"}}, "reason": StringSchema()}, "panelEntityId", "anchorId", "state", "reason")
	props("ComicRenderDocumentV1")["properties"] = ref("ComicPropertiesV1")
	source := props("ComicRenderSourceV1")
	source["kind"] = domain.Row{"type": "string", "const": "comic-render-source"}
	source["scope"] = ref("ComicRenderScopeV1")
	source["book"] = ref("ComicRenderDocumentV1")
	source["page"] = ref("ComicRenderDocumentV1")
	source["panels"] = arr(ref("ComicRenderDocumentV1"))
	source["assets"] = arr(ref("ComicRenderAssetV1"))
	source["dependencies"] = arr(ref("ComicRenderDependencyV1"))
	source["anchorStates"] = arr(ref("ComicRenderAnchorV1"))
	props("ComicRenderOutputV1")["mode"] = domain.Row{"type": "string", "enum": []string{"composite", "artwork", "lettering"}}
	props("ComicRenderOutputV1")["mimeType"] = domain.Row{"type": "string", "const": "image/png"}
	props("ComicRenderResultV1")["kind"] = domain.Row{"type": "string", "const": "comic-render-result"}
	props("ComicRenderResultV1")["outputs"] = arr(ref("ComicRenderOutputV1"))
	props("ComicRenderResultV1")["blockedNetworkAttempts"] = domain.Row{"type": "integer", "const": 0}
	props("ComicRenderSourceReplyV1")["kind"] = domain.Row{"type": "string", "const": "comic-render-source-reply"}
	props("ComicRenderSourceReplyV1")["source"] = ref("ComicRenderSourceV1")
	props("ComicRenderSourceReplyV1")["budget"] = ref("ComicRenderBudgetV1")
	props("ComicRenderSourceReplyV1")["renderer"] = ref("ComicRenderAvailabilityV1")
	for k, v := range map[string]int64{"maxWallSeconds": 90, "maxTotalPixels": 128000000, "maxInputBytes": 100 << 20, "maxOutputBytes": 100 << 20, "maxPackageBytes": 256 << 20, "providerOperations": 0} {
		props("ComicRenderBudgetV1")[k] = domain.Row{"type": "integer", "const": v}
	}
	props("ComicPackageManifest")["kind"] = domain.Row{"type": "string", "const": "orafo-comic-editable-page-package"}
	props("ComicPackageManifest")["render"] = ref("ComicRenderResultV1")
	props("ComicPackageManifest")["files"] = arr(ref("ComicPackageFile"))
	for _, name := range []string{"ComicRenderSourceRequestV1", "ComicRenderPackageRequestV1"} {
		for _, k := range []string{"branchId", "pageId"} {
			props(name)[k] = UUIDSchema()
		}
	}
	props("ComicRenderPackageRequestV1")["renderId"] = domain.Row{"type": "string", "format": "uuid", "description": "Request correlation only; not a durable accepted or completed receipt."}
	for _, k := range []string{"sourceDigest", "snapshotSHA256", "profileDigest"} {
		props("ComicRenderPackageRequestV1")[k] = domain.Row{"type": "string", "pattern": "^[0-9a-f]{64}$"}
	}
	paths["/projects/{projectID}/comic/render-source"] = domain.Row{"post": domain.Row{"summary": "Read current authorized original Comic source, exact export snapshot pin and fixed renderer availability; no authoring write. Platform: local deterministic renderer expects Linux CI/profile (see docs/ops/linux-only-capability-matrix.md and docs/ops/renderer-ci-note.md); Windows hosts may report renderer unavailable.", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("ComicRenderSourceRequestV1")}}}, "responses": domain.Row{"200": domain.Row{"description": "Actual source and availability; ready does not imply human review or successful rendering", "content": domain.Row{"application/json": domain.Row{"schema": ref("ComicRenderSourceReplyV1")}}}, "400": domain.Row{"description": "Strict request rejected"}, "403": domain.Row{"description": "Current permission or CSRF denied"}, "404": domain.Row{"description": "Current source unavailable"}}}}
	paths["/projects/{projectID}/comic/render-package"] = domain.Row{"post": domain.Row{"summary": "Read-only deterministic local download of exact composite/artwork/transparent lettering PNGs and original editable project ZIP. No Take, publication or durable receipt is created. Platform: comic_render packaging is Linux/profile-bound (pinned renderer); non-Linux or missing profile returns 503/422 rather than a silent fallback.", "requestBody": domain.Row{"required": true, "content": domain.Row{"application/json": domain.Row{"schema": ref("ComicRenderPackageRequestV1")}}}, "responses": domain.Row{"200": domain.Row{"description": "Actual ZIP; manifest hashes its five content files. Re-download requires identical source/snapshot/profile pins and fresh authority.", "content": domain.Row{"application/zip": domain.Row{"schema": domain.Row{"type": "string", "format": "binary"}}}}, "400": domain.Row{"description": "Strict request rejected"}, "403": domain.Row{"description": "Current authority or CSRF denied"}, "409": domain.Row{"description": "Fixed source/profile changed; preserve editable draft"}, "408": domain.Row{"description": "Cancelled or local wall budget reached; no authoring write"}, "413": domain.Row{"description": "Fixed resource budget exceeded"}, "422": domain.Row{"description": "Unsupported source/font or actual local render failed"}, "429": domain.Row{"description": "One local render already running; no queued work"}, "503": domain.Row{"description": "Fixed renderer or source dependency unavailable"}}}}
}
