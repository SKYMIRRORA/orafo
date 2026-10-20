package domain

import (
	"reflect"
	"strings"
)

// Local strict decoder: no changes to legacy wire or output-only records.
func productVisualObject(raw []byte, out any) error {
	typ := reflect.TypeOf(out).Elem()
	required, optional := []string{}, []string{}
	for i := 0; i < typ.NumField(); i++ {
		tag := typ.Field(i).Tag.Get("json")
		parts := strings.Split(tag, ",")
		if len(parts) > 1 && parts[1] == "omitempty" {
			optional = append(optional, parts[0])
		} else {
			required = append(required, parts[0])
		}
	}
	if e := decodeTextRevisionObject(raw, out, required, optional); e != nil {
		return E("product_visual_invalid", "商品视觉JSON缺少字段、含未知/重复/null字段或值类型无效")
	}
	return nil
}
func (v *ProductVisualSourceSelectionV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualSourceSelectionV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualEntityV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualEntityV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualDetailV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualDetailV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualOriginalV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualOriginalV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualBriefV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualBriefV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualBrandV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualBrandV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualInputV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualInputV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualDirectionV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualDirectionV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualPlacementV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualPlacementV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualCopyV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualCopyV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualBrandUseV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualBrandUseV1
	return productVisualObject(b, (*plain)(v))
}
func (v *ProductVisualBudgetV1) UnmarshalJSON(b []byte) error {
	type plain ProductVisualBudgetV1
	return productVisualObject(b, (*plain)(v))
}
