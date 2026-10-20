package domain

// An action is one explicit author intent. Revision is the method record CAS,
// not a substitute for the source, saved design and actual output identities.
type ProductVisualActionV1 struct {
	InvocationID     string `json:"invocationId"`
	MessageID        string `json:"messageId"`
	BranchID         string `json:"branchId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	SourceDigest     string `json:"sourceDigest"`
	PlanDigest       string `json:"planDigest"`
}

func (v ProductVisualActionV1) Validate() error {
	for _, id := range []string{v.InvocationID, v.MessageID, v.BranchID} {
		if !ValidProjectRecipeID(id) {
			return E("product_visual_action_invalid", "原方法、动作与分支身份无效")
		}
	}
	if v.ExpectedRevision < 1 || !ValidSHA256(v.SourceDigest) || !ValidSHA256(v.PlanDigest) {
		return E("product_visual_action_invalid", "原方法修订与固定来源摘要不完整")
	}
	return nil
}

type ProductVisualReviewRequestV1 struct {
	Action ProductVisualActionV1 `json:"action"`
	Review ProductVisualReviewV1 `json:"review"`
}

func ProductVisualDerivedID(message, kind, slot string) string {
	return FilmDerivedID(message, "product-visual/"+kind, slot)
}
func (v *ProductVisualActionV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualActionV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"invocationId", "messageId", "branchId", "expectedRevision", "sourceDigest", "planDigest"}); e != nil {
		return e
	}
	*v = ProductVisualActionV1(p)
	return nil
}
func (v *ProductVisualReviewRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualReviewRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"action", "review"}); e != nil {
		return e
	}
	*v = ProductVisualReviewRequestV1(p)
	return nil
}
