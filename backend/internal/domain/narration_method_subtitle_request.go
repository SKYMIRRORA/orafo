package domain

type NarrationSubtitleRequestV1 struct {
	SchemaVersion    int                          `json:"schemaVersion"`
	InvocationID     string                       `json:"invocationId"`
	BranchID         string                       `json:"branchId"`
	ExpectedRevision int64                        `json:"expectedRevision"`
	SourceDigest     string                       `json:"sourceDigest"`
	Selection        NarrationSubtitleSelectionV1 `json:"selection"`
}

func (v NarrationSubtitleRequestV1) Validate() error {
	if e := (NarrationPackageRequestV1{v.SchemaVersion, v.InvocationID, v.BranchID, v.ExpectedRevision, v.SourceDigest}).Validate(); e != nil {
		return e
	}
	return v.Selection.Style.Validate()
}
func (v *NarrationSubtitleRequestV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationSubtitleRequestV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"schemaVersion", "invocationId", "branchId", "expectedRevision", "sourceDigest", "selection"}, nil); e != nil {
		return e
	}
	*v = NarrationSubtitleRequestV1(p)
	return v.Validate()
}
