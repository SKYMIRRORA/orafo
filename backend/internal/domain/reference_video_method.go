package domain

type ReferenceVideoSourceSelectionV1 struct {
	SchemaVersion  int                    `json:"schemaVersion"`
	BranchID       string                 `json:"branchId"`
	EntityID       string                 `json:"entityId"`
	EntityRevision int64                  `json:"entityRevision"`
	TakeID         string                 `json:"takeId"`
	TakeRevision   int64                  `json:"takeRevision"`
	Budget         ReferenceVideoBudgetV1 `json:"budget"`
}

func (v ReferenceVideoSourceSelectionV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidProjectRecipeID(v.BranchID) || !ValidProjectRecipeID(v.EntityID) || !ValidProjectRecipeID(v.TakeID) || v.EntityRevision < 1 || v.TakeRevision < 1 {
		return E("reference_video_invalid", "选择实际对象、Take与版本")
	}
	return v.Budget.Validate()
}
func (v *ReferenceVideoSourceSelectionV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoSourceSelectionV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"schemaVersion", "branchId", "entityId", "entityRevision", "takeId", "takeRevision", "budget"}); e != nil {
		return e
	}
	*v = ReferenceVideoSourceSelectionV1(p)
	return v.Validate()
}
