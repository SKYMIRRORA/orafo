package domain

type CharacterMethodActionV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	MessageID        string `json:"messageId"`
	BranchID         string `json:"branchId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	SourceDigest     string `json:"sourceDigest"`
}

func (a CharacterMethodActionV1) Validate() error {
	if a.SchemaVersion != 1 || !ValidProjectRecipeID(a.InvocationID) || !ValidProjectRecipeID(a.MessageID) || !ValidProjectRecipeID(a.BranchID) || a.ExpectedRevision < 1 || !ValidSHA256(a.SourceDigest) {
		return E("character_method_action_invalid", "原方法、操作、方案、版本与来源身份不完整")
	}
	return nil
}

type CharacterMethodIdentityRequestV1 struct {
	Action                   CharacterMethodActionV1 `json:"action"`
	Kind                     string                  `json:"kind"`
	DocumentID               string                  `json:"documentId"`
	ExpectedDocumentRevision int64                   `json:"expectedDocumentRevision"`
	Body                     *DetailBody             `json:"body,omitempty"`
	VersionID                string                  `json:"versionId,omitempty"`
	Reason                   string                  `json:"reason"`
}

func (v CharacterMethodIdentityRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.DocumentID) || v.ExpectedDocumentRevision < 0 || !boundedCharacterText(v.Reason, 1000) {
		return E("character_method_action_invalid", "需明确身份文档、当前版本及操作理由")
	}
	switch v.Kind {
	case "identity.save":
		if v.Body == nil || v.VersionID != "" {
			return E("character_method_action_invalid", "身份保存只接收明确三字段内容")
		}
		return ValidateDetailBody("character", "identity", *v.Body)
	case "identity.confirm":
		if v.Body != nil || !ValidProjectRecipeID(v.VersionID) || v.ExpectedDocumentRevision < 1 {
			return E("character_method_action_invalid", "身份确认需明确原已保存版本，不能夹带未保存修改")
		}
	default:
		return E("character_method_action_invalid", "未知身份动作")
	}
	return nil
}
func (v *CharacterMethodIdentityRequestV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodIdentityRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"action", "kind", "documentId", "expectedDocumentRevision", "reason"}); e != nil {
		return e
	}
	*v = CharacterMethodIdentityRequestV1(p)
	return v.Validate()
}
