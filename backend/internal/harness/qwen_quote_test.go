package harness

import (
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
	"testing"
)

func TestQwenQuoteUsesActualConfiguredModel(t *testing.T) {
	for _, model := range []string{"qwen3.8-max", "qwen3.8-flash", "qwen3.7-max", "qwen3.7-plus", "qwen3.6-flash"} {
		g := &gateway.Gateway{Text: gateway.Channel{Model: model}}
		q, err := QuoteProvider(g, gateway.Request{Modality: "text", MaxOutputTokens: 100, Messages: []gateway.Message{{Role: "user", Content: "真实输入"}}})
		if err != nil || q.Version != pricelist.QwenTextVersion || q.Model != model || q.Credits < 1 {
			t.Fatalf("%s: %+v %v", model, q, err)
		}
	}
}
