package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerAssetUsageImpactOpenAPI(paths, schemas domain.Row) {
	schemas["AssetUsageImpactResult"] = briefTypeSchema(reflect.TypeOf(domain.AssetUsageImpactResult{}))
	paths["/assets/{assetID}/usage-impact"] = domain.Row{"get": domain.Row{
		"summary":     "Read current saved uses of an authorized asset and same-byte independent originals across the workspace",
		"description": "Read-only and no-store. Exact Asset identity and SHA256+size independent copies remain distinct; neither grants linked replacement, license inheritance or write authority. Current locations, fixed/current dependencies and inventory are counted separately. complete covers only declared current types; notScanned includes history and other unsupported references. Clip source endpoints are exact rational strings. Pagination is bound to the authorized anchor, workspace, page size, projection version and bounded raw-source digest. No provider, ASR, adoption, replacement or file rewrite is dispatched.",
		"parameters": []domain.Row{
			{"name": "scope", "in": "query", "required": true, "schema": domain.Row{"type": "string", "enum": []string{"workspace"}}},
			{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 100, "default": 50}},
			{"name": "cursor", "in": "query", "schema": domain.Row{"type": "string", "maxLength": 8192}},
		},
		"responses": domain.Row{
			"200": domain.Row{"description": "Current authorized usage projection with explicit coverage and unsupported reference types", "content": domain.Row{"application/json": domain.Row{"schema": ref("AssetUsageImpactResult")}}},
			"400": domain.Row{"description": "Invalid/unknown/duplicate parameters or malformed scope-bound cursor"},
			"401": domain.Row{"description": "Authentication required"},
			"403": domain.Row{"description": "Current access denied; old content must be cleared"},
			"404": domain.Row{"description": "Anchor unavailable or not visible"},
			"409": domain.Row{"description": "usage_impact_stale; explicitly reload the first page"},
			"503": domain.Row{"description": "usage_impact_unavailable; bounded read could not safely finish"},
		},
	}}
}
