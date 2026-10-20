package domain

import "encoding/json"

// Reuse the audited scalar/duplicate-key decoder without changing old wire formats.
func recipeObject(b []byte, out any, required []string) error {
	if e := decodeTextRevisionObject(b, out, required, nil); e != nil {
		return E("invalid_argument", "配方 JSON 缺少字段、含未知字段或值无效")
	}
	return nil
}
func (v *ProjectRecipeIdentity) UnmarshalJSON(b []byte) error {
	type plain ProjectRecipeIdentity
	return recipeObject(b, (*plain)(v), []string{"id", "version", "digest"})
}
func (v *ProjectRecipeOutputIDs) UnmarshalJSON(b []byte) error {
	type plain ProjectRecipeOutputIDs
	return recipeObject(b, (*plain)(v), []string{"artboardId", "boardItemId", "imageLayerId", "titleLayerId"})
}
func (v *ProjectRecipeRequest) UnmarshalJSON(b []byte) error {
	type plain ProjectRecipeRequest
	return recipeObject(b, (*plain)(v), []string{"schemaVersion", "branchId", "recipe", "size", "assetId", "title", "outputIds"})
}
func (v *ProjectRecipeScope) UnmarshalJSON(b []byte) error {
	type plain ProjectRecipeScope
	return recipeObject(b, (*plain)(v), []string{"workspaceId", "projectId", "branchId", "actorId", "boardId", "projectRevision", "branchRevision"})
}
func (v *ProjectRecipeSource) UnmarshalJSON(b []byte) error {
	type plain ProjectRecipeSource
	return recipeObject(b, (*plain)(v), []string{"assetId", "sha256", "size", "mimeType", "width", "height", "displayWidth", "displayHeight", "orientation"})
}
func (v *ProjectRecipeOutput) UnmarshalJSON(b []byte) error {
	type plain ProjectRecipeOutput
	return recipeObject(b, (*plain)(v), []string{"mimeType", "width", "height"})
}
func (v *ProjectRecipeFocus) UnmarshalJSON(b []byte) error {
	type plain ProjectRecipeFocus
	return recipeObject(b, (*plain)(v), []string{"view", "entityId", "boardItemId"})
}
func (v *ProjectRecipePlan) UnmarshalJSON(b []byte) error {
	type plain ProjectRecipePlan
	return recipeObject(b, (*plain)(v), []string{"kind", "schemaVersion", "compilerVersion", "scope", "request", "source", "inputDigest", "design", "output", "defaultFocus", "diagnostics", "digest"})
}
func DecodeProjectRecipePayload(raw []byte) (ProjectRecipePlan, error) {
	var v struct {
		Plan ProjectRecipePlan `json:"plan"`
	}
	e := recipeObject(raw, &v, []string{"plan"})
	return v.Plan, e
}
func CanonicalProjectRecipePayload(raw []byte) (json.RawMessage, error) {
	p, e := DecodeProjectRecipePayload(raw)
	if e != nil {
		return nil, e
	}
	return json.Marshal(struct {
		Plan ProjectRecipePlan `json:"plan"`
	}{p})
}
