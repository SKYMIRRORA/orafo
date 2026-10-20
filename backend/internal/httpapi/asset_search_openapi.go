package httpapi

import (
	"orafo/internal/domain"
	"reflect"
)

func registerAssetSearchOpenAPI(paths, schemas domain.Row) {
	schemas["AssetSearchResult"] = briefTypeSchema(reflect.TypeOf(domain.AssetSearchResult{}))
	schemas["AssetSearchEvidence"] = briefTypeSchema(reflect.TypeOf(domain.AssetSearchEvidence{}))
	responses := func(name string) domain.Row {
		return domain.Row{
			"200": domain.Row{"description": "Current authenticated source evidence; partial coverage is explicit", "content": domain.Row{"application/json": domain.Row{"schema": ref(name)}}},
			"400": domain.Row{"description": "Invalid query, scope-bound cursor or evidence identifier"},
			"401": domain.Row{"description": "Authentication required"}, "403": domain.Row{"description": "Project access denied"},
			"404": domain.Row{"description": "Project, branch or source unavailable"},
			"409": domain.Row{"description": "search_cursor_stale or search_evidence_stale; explicitly search again"},
			"503": domain.Row{"description": "Source read unavailable or timed out; no new job dispatched"},
		}
	}
	branch := domain.Row{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}
	paths["/projects/{projectID}/asset-search"] = domain.Row{"get": domain.Row{
		"summary":     "Search saved asset metadata, UTF-8 originals and current branch transcript segments without creating jobs",
		"description": "Literal per-code-point Unicode simple lowercase matching. Cp ranges are half-open original Unicode scalar offsets; subtract excerpt.startCp for display. Counts represent matching source containers, not occurrences. Unsupported OCR, visual and semantic sources and all read limits are explicit. A cursor is bound to scope, query, revisions and full scanned-source digest.",
		"parameters": []domain.Row{branch,
			{"name": "q", "in": "query", "required": true, "schema": domain.Row{"type": "string", "minLength": 1, "maxLength": 120}},
			{"name": "media", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"all", "image", "video", "audio", "text", "other"}, "default": "all"}},
			{"name": "source", "in": "query", "schema": domain.Row{"type": "string", "enum": []string{"all", "metadata", "text", "transcript"}, "default": "all"}},
			{"name": "limit", "in": "query", "schema": domain.Row{"type": "integer", "minimum": 1, "maximum": 50, "default": 20}},
			{"name": "cursor", "in": "query", "schema": StringSchema()},
		}, "responses": responses("AssetSearchResult"),
	}}
	paths["/projects/{projectID}/asset-search/evidence/{evidenceKey}"] = domain.Row{"get": domain.Row{
		"summary":     "Revalidate a search hit against the actual current source and return a bounded original-text window",
		"description": "The key is opaque. The server rechecks scope, SHA, current revision, exact source position and fixed Take/asset/entity bindings. OriginalURL uses the existing authenticated asset route. Transcript ticks are original milliseconds (timebase 1000), never mapped clip time. No playback or mutation is initiated.",
		"parameters":  []domain.Row{branch, {"name": "evidenceKey", "in": "path", "required": true, "schema": domain.Row{"type": "string", "maxLength": 8192}}},
		"responses":   responses("AssetSearchEvidence"),
	}}
}
