package httpapi

import (
	"reflect"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func registerNovelEpisodePropsOpenAPI(paths, schemas domain.Row) {
	schemas["NovelEpisodePropsV1"] = briefTypeSchema(reflect.TypeOf(data.NovelEpisodePropsView{}))
	schemas["PropAssetOriginV1"] = briefTypeSchema(reflect.TypeOf(data.PropAssetOrigin{}))
	paths["/projects/{projectID}/novel-episode-props"] = domain.Row{"get": domain.Row{
		"summary":     "Read verified original novel prop sources for this episode production project",
		"description": "Read-only, no-store, current branch and workspace membership. Only original handoff, committed project creation and script initialization corroborated server links are exposed; an unlinked project returns empty links/props, never a workspace-wide parent search. Current child script may have been edited or structured. Props retain original parent identity and Asset IDs; fresh/reason report current source eligibility, not execution authority. Explicit novel.episode.prop.reuse creates an unselected child candidate, followed by separate human selection and the existing local shot reference binding. No copied canon, approval, Run, file upload or provider call.",
		"parameters":  []domain.Row{{"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}},
		"responses": domain.Row{
			"200":     domain.Row{"description": "Current verified episode origins and original prop candidates", "content": domain.Row{"application/json": domain.Row{"schema": ref("NovelEpisodePropsV1")}}},
			"400":     domain.Row{"description": "Invalid, duplicate or unknown query parameter"},
			"401":     domain.Row{"description": "Authentication required"},
			"403":     domain.Row{"description": "Current workspace membership or access denied"},
			"404":     domain.Row{"description": "Project or branch unavailable"},
			"default": domain.Row{"description": "Source projection unavailable; no partial authority is granted", "content": domain.Row{"application/json": domain.Row{"schema": ref("Error")}}},
		},
	}}
	props := schemas["Snapshot"].(domain.Row)["properties"].(domain.Row)
	props["novelEpisodeLinks"] = domain.Row{"type": "array", "items": domain.Row{"type": "object", "additionalProperties": true}, "description": "Read-only server verified parent handoff facts for this exact child branch. Imported or client supplied copies grant no access."}
	props["propAssetReferences"] = domain.Row{"type": "array", "items": domain.Row{"type": "object", "additionalProperties": true}, "description": "Read-only per-child-prop/Take original Asset grants, with frozen origin and current fresh/reason/currentDigest. Stale history stays visible. Runtime revalidates actual server facts; this DTO and Take provenance are not authorization."}
	props["assets"].(domain.Row)["description"] = "Original project assets plus exact parent originals referenced by server verified episode prop grants. Each row retains its owning projectId; no duplicate Asset or file is created. Parent use records remain parent-owned and are not editable via child scope."
}
