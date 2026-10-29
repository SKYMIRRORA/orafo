package pricelist

import "testing"

func TestQwenTextPublishedQuoteTiers(t *testing.T) {
	for _, tc := range []struct {
		model   string
		in, out int
		credits int64
	}{
		{"qwen3.8-max", 1000000, 1000000, 48000},
		{"qwen3.7-max", 1000000, 1000000, 48000},
		{"qwen3.8-flash", 1000000, 1000000, 3500},
		{"qwen3.7-plus", 256000, 1000000, 8512},
		{"qwen3.7-plus", 256001, 1000000, 25536},
		{"qwen3.6-flash", 256000, 1000000, 7507},
		{"qwen3.6-flash", 256001, 1000000, 30029},
	} {
		q, err := QuoteCall(Call{Modality: "text", Model: tc.model, InputTokens: tc.in, OutputTokens: tc.out})
		if err != nil || q.Version != QwenTextVersion || q.Credits != tc.credits {
			t.Fatalf("%+v -> %+v %v", tc, q, err)
		}
	}
	for _, c := range []Call{{Modality: "text", Model: "qwen3.8-max", InputTokens: -1, OutputTokens: 10}, {Modality: "text", Model: "qwen3.8-max", InputTokens: 1000001}, {Modality: "text", Model: "qwen3.8-max"}, {Modality: "text", Model: "qwen3.8-max-unlisted", InputTokens: 10}} {
		if _, err := QuoteCall(c); err == nil {
			t.Fatalf("unregistered usage quoted: %+v", c)
		}
	}
}
