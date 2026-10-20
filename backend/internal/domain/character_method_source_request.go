package domain

type CharacterMethodReferenceSelectionV1 struct {
	BindingID        string `json:"bindingId"`
	ExpectedRevision int64  `json:"expectedRevision"`
}
type CharacterMethodSourceRequestV1 struct {
	SchemaVersion     int                                  `json:"schemaVersion"`
	BranchID          string                               `json:"branchId"`
	EntityID          string                               `json:"entityId"`
	ExpectedRevision  int64                                `json:"expectedRevision"`
	Description       string                               `json:"description"`
	SourceNature      string                               `json:"sourceNature"`
	IdentityVersionID string                               `json:"identityVersionId,omitempty"`
	Reference         *CharacterMethodReferenceSelectionV1 `json:"reference,omitempty"`
}

func (r CharacterMethodSourceRequestV1) Validate() error {
	if r.SchemaVersion != 1 || !ValidProjectRecipeID(r.BranchID) || !ValidProjectRecipeID(r.EntityID) || r.ExpectedRevision < 1 || !boundedCharacterText(r.Description, 4000) || (r.SourceNature != "recorded" && r.SourceNature != "creative" && r.SourceNature != "unspecified") {
		return E("character_method_source_invalid", "核对角色对象、方案、版本、原描述与来源性质")
	}
	if r.IdentityVersionID != "" && !ValidProjectRecipeID(r.IdentityVersionID) {
		return E("character_method_source_invalid", "固定身份版本无效")
	}
	if r.Reference != nil && (!ValidProjectRecipeID(r.Reference.BindingID) || r.Reference.ExpectedRevision < 1) {
		return E("character_method_source_invalid", "原参考绑定身份与版本不完整")
	}
	return nil
}
func (v *CharacterMethodSourceRequestV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodSourceRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "branchId", "entityId", "expectedRevision", "description", "sourceNature"}); e != nil {
		return e
	}
	*v = CharacterMethodSourceRequestV1(p)
	return v.Validate()
}

type CharacterMethodByteCheckV1 struct {
	AssetID  string `json:"assetId"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Evidence string `json:"evidence"`
}
type CharacterMethodSourcePreviewV1 struct {
	SchemaVersion     int                          `json:"schemaVersion"`
	Kind              string                       `json:"kind"`
	Source            CharacterMethodSourceV1      `json:"source"`
	SourceDigest      string                       `json:"sourceDigest"`
	ByteChecks        []CharacterMethodByteCheckV1 `json:"byteChecks"`
	IdentityConfirmed bool                         `json:"identityConfirmed"`
}
