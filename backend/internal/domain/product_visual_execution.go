package domain

// Fixed domain profile declaration. Having this schema is not registration of
// a runnable builtin; runtime readiness is separately verified at admission.
type ProductVisualExecutionV1 struct {
	SchemaVersion         int      `json:"schemaVersion"`
	Kind                  string   `json:"kind"`
	Adapter               string   `json:"adapter"`
	Compiler              string   `json:"compiler"`
	MaxDirections         int      `json:"maxDirections"`
	MaxRedoImages         int      `json:"maxRedoImages"`
	ImageSize             string   `json:"imageSize"`
	OutputSizes           []string `json:"outputSizes"`
	RendererProfileDigest string   `json:"rendererProfileDigest"`
}

func (v ProductVisualExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "product-visual" || v.Adapter != ProductVisualMethodProfileV1 || v.Compiler != ProductVisualCompilerV1 || v.MaxDirections != 4 || v.MaxRedoImages != 4 || v.ImageSize != "1024x1024" || !ValidSHA256(v.RendererProfileDigest) || len(v.OutputSizes) != 3 || v.OutputSizes[0] != "square" || v.OutputSizes[1] != "portrait" || v.OutputSizes[2] != "landscape" {
		return E("product_visual_execution_invalid", "商品方法执行合同不属于已实现的固定版本")
	}
	return nil
}
func (v *ProductVisualExecutionV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualExecutionV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "kind", "adapter", "compiler", "maxDirections", "maxRedoImages", "imageSize", "outputSizes", "rendererProfileDigest"}); e != nil {
		return e
	}
	*v = ProductVisualExecutionV1(p)
	return v.Validate()
}
