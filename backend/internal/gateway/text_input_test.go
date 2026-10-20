package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestPerRunTextThinkingOverridesOnlyItsM3Wire(t *testing.T) {
	for _, inherited := range []string{"", "adaptive", "disabled"} {
		t.Run("env_"+inherited, func(t *testing.T) {
			var bodies []map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				bodies = append(bodies, body)
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "MOCK complete"}, "finish_reason": "stop"}}})
			}))
			defer server.Close()
			g := thinkingTestGateway(t, server.URL, "MiniMax-M3", inherited, "")
			r := thinkingRequest()
			r.Text, r.MaxOutputTokens = &TextInput{Thinking: "disabled"}, 16384
			if _, err := g.Generate(context.Background(), r); err != nil {
				t.Fatal(err)
			}
			if bodies[0]["thinking"].(map[string]any)["type"] != "disabled" || bodies[0]["max_completion_tokens"] != float64(16384) || g.TextThinking != inherited {
				t.Fatal("per-Run override changed default or failed wire", bodies)
			}
			r.Text = nil
			if _, err := g.Generate(context.Background(), r); err != nil {
				t.Fatal(err)
			}
			if inherited == "" {
				if _, exists := bodies[1]["thinking"]; exists {
					t.Fatal("omitted legacy control changed wire")
				}
			} else if bodies[1]["thinking"].(map[string]any)["type"] != inherited {
				t.Fatal("omitted control lost environment default")
			}
			cap := g.Capabilities()[0]
			if !reflect.DeepEqual(cap.Parameters["thinking"].Options, []string{"disabled"}) {
				t.Fatal("supported request control not advertised")
			}
		})
	}
}

func TestPerRunTextThinkingRejectsUnsupportedControlBeforeDispatch(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer server.Close()
	for _, row := range []struct{ model, modality, mode string }{
		{"MiniMax-M3", "text", ""}, {"MiniMax-M3", "text", "adaptive"}, {"MiniMax-M3", "text", "enabled"},
		{"MiniMax-M3-fast", "text", "disabled"}, {"legacy-model", "text", "disabled"},
		{"MiniMax-M3", "image", "disabled"}, {"MiniMax-M3", "speech", "disabled"}, {"MiniMax-M3", "video", "disabled"},
	} {
		g := thinkingTestGateway(t, server.URL, row.model, "", "")
		r := thinkingRequest()
		r.Modality, r.Text = row.modality, &TextInput{Thinking: row.mode}
		if _, err := g.Generate(context.Background(), r); err == nil {
			t.Fatalf("unsupported control accepted: %+v", row)
		}
		// Reference adapters must not bypass the same request-level modality gate.
		r.ImageReferencePlan = &ImageReferenceProviderPlanV1{}
		if _, err := g.Generate(context.Background(), r); err == nil {
			t.Fatal("reference adapter bypassed text-control gate")
		}
	}
	if calls != 0 {
		t.Fatal("invalid request reached provider", calls)
	}
}
