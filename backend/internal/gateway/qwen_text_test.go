package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestQwenTextCatalogAndActualChatWire(t *testing.T) {
	for _, model := range []string{"qwen3.8-max", "qwen3.8-flash", "qwen3.7-max", "qwen3.7-plus", "qwen3.6-flash"} {
		t.Run(model, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if body["model"] != model || body["max_tokens"] != float64(128) || body["enable_thinking"] != false || body["max_completion_tokens"] != nil || body["thinking"] != nil || r.Header.Get("Authorization") != "Bearer sk-qwen-test" || r.Header.Get("X-Client-Request-Id") != "original-qwen-op" {
					t.Errorf("wrong DashScope wire: %+v", body)
				}
				fmt.Fprint(w, `{"id":"qwen-original-receipt","choices":[{"message":{"role":"assistant","content":"完整正文"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":7}}`)
			}))
			defer server.Close()
			g := &Gateway{Text: Channel{Endpoint: server.URL, Model: model, APIKey: "sk-qwen-test", AllowHTTP: true}}
			found := false
			for _, row := range g.ModelDesk().Models {
				if row.ID == model {
					found = row.Ready && len(row.Endpoints) == 1
				}
			}
			if !found {
				t.Fatal("configured Qwen text did not bind to chat adapter")
			}
			result, err := g.Generate(context.Background(), Request{OperationID: "original-qwen-op", Modality: "text", Count: 1, MaxOutputTokens: 128, Messages: []Message{{Role: "user", Content: "请写正文"}}})
			if err != nil || calls != 1 || result.Text != "完整正文" || result.ProviderRequestID != "qwen-original-receipt" || result.InputTokens != 10 || result.OutputTokens != 7 || result.UsageCertainty != "reported" {
				t.Fatalf("result=%+v err=%v calls=%d", result, err, calls)
			}
		})
	}
}

func TestQwenTextMissingConfigStaysUnavailable(t *testing.T) {
	g := &Gateway{Text: Channel{Model: "qwen3.8-max"}}
	for _, row := range g.ModelDesk().Models {
		if row.ID == "qwen3.8-max" && row.Ready {
			t.Fatal("metadata enabled dispatch without credentials")
		}
	}
	if err := g.ValidateTextInput("text", &TextInput{Thinking: "adaptive"}); err == nil {
		t.Fatal("unsupported synchronous thinking enabled")
	}
	if err := g.ValidateTextInput("text", &TextInput{Thinking: "disabled"}); err != nil {
		t.Fatal(err)
	}
}
