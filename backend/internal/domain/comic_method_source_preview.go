package domain

// Select the current saved source without trusting caller text or JSON hashes.
// The returned selector pins the actual revision and the server's typed bytes.
type ComicMethodSourcePreviewRequestV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	BranchID      string `json:"branchId"`
	Kind          string `json:"kind"`
	EntityID      string `json:"entityId"`
	ResourceID    string `json:"resourceId"`
}

func (v ComicMethodSourcePreviewRequestV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidProjectRecipeID(v.BranchID) || !ValidProjectRecipeID(v.EntityID) || !ValidProjectRecipeID(v.ResourceID) || (v.Kind != "entity-content" && v.Kind != "script-document") || (v.Kind == "entity-content" && v.EntityID != v.ResourceID) {
		return E("comic_source_invalid", "需要明确当前分支中的原文稿或原剧本文档身份")
	}
	return nil
}

func (v *ComicMethodSourcePreviewRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ComicMethodSourcePreviewRequestV1
	return StrictFilmJSON(raw, (*plain)(v), []string{"schemaVersion", "branchId", "kind", "entityId", "resourceId"})
}
