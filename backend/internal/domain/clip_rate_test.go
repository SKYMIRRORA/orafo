package domain

import "testing"

func TestClipRateStrictRationalEditingContract(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		want  ClipRate
		valid bool
	}{
		{"quarter", Row{"numerator": 1, "denominator": 4}, ClipRate{1, 4}, true},
		{"maximum", Row{"numerator": 400, "denominator": 100}, ClipRate{4, 1}, true},
		{"reduce", Row{"numerator": 125, "denominator": 100}, ClipRate{5, 4}, true},
		{"hundredth", Row{"numerator": 101, "denominator": 100}, ClipRate{101, 100}, true},
		{"null", nil, ClipRate{}, false}, {"missing", Row{"numerator": 1}, ClipRate{}, false},
		{"extra", Row{"numerator": 1, "denominator": 2, "x": 0}, ClipRate{}, false},
		{"string", Row{"numerator": "1", "denominator": 2}, ClipRate{}, false},
		{"fraction", Row{"numerator": 1.5, "denominator": 2}, ClipRate{}, false},
		{"zero", Row{"numerator": 0, "denominator": 1}, ClipRate{}, false},
		{"negative", Row{"numerator": -1, "denominator": 2}, ClipRate{}, false},
		{"third", Row{"numerator": 1, "denominator": 3}, ClipRate{}, false},
		{"below", Row{"numerator": 24, "denominator": 100}, ClipRate{}, false},
		{"above", Row{"numerator": 401, "denominator": 100}, ClipRate{}, false},
		{"too large", Row{"numerator": 1000001, "denominator": 1000001}, ClipRate{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, e := ClipRateFrom(tc.value)
			if (e == nil) != tc.valid || (tc.valid && got != tc.want) {
				t.Fatalf("got %+v %v", got, e)
			}
		})
	}
}
