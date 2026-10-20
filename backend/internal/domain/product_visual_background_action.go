package domain

type ProductVisualBackgroundActionV1 struct {
	Action    ProductVisualActionV1    `json:"action"`
	Kind      string                   `json:"kind"`
	Candidate ProductVisualCandidateV1 `json:"candidate"`
	Reason    string                   `json:"reason"`
}

func (v ProductVisualBackgroundActionV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if e := v.Candidate.Validate(); e != nil {
		return e
	}
	if (v.Kind != "background.select" && v.Kind != "background.reject") || !productVisualText(v.Reason, 1, 400) {
		return E("product_visual_background_invalid", "请明确选择或否决原背景，并记录具体理由")
	}
	return nil
}
func (v *ProductVisualBackgroundActionV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualBackgroundActionV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"action", "kind", "candidate", "reason"}); e != nil {
		return e
	}
	*v = ProductVisualBackgroundActionV1(p)
	return nil
}
