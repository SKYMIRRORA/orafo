package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

func TestStoryMediaPromptHTTPNoAdmissionOrBudgetMutation(t *testing.T) {
	testStoryQualityRedoHTTP(t, false, true)
}
func assertStoryMediaPromptHTTP(t *testing.T, f assetSearchHTTPFixture, base string, in harness.StoryMethodMediaRequestV1, providerCalls *atomic.Int32) {
	t.Helper()
	snapshot := func() string {
		var raw []byte
		e := f.store.Pool.QueryRow(context.Background(), `SELECT jsonb_build_object('plans',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM production_plans t),'invocations',(SELECT jsonb_agg(to_jsonb(t) ORDER BY invocation_id) FROM story_method_invocations t),'items',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM story_method_items t),'runs',(SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM runtime_runs t),'media',(SELECT jsonb_agg(to_jsonb(t) ORDER BY message_id) FROM story_method_actions t),'budget',(SELECT jsonb_agg(to_jsonb(t) ORDER BY operation_id) FROM story_method_budget_allocations t),'attempts',(SELECT jsonb_agg(to_jsonb(t) ORDER BY operation_id) FROM runtime_attempts t))`).Scan(&raw)
		if e != nil {
			t.Fatal(e)
		}
		return string(raw)
	}
	before := snapshot()
	in.Generation.Prompt = strings.Repeat("😀", 1499)
	rr := request(f.api, "POST", base+"media-preview", in, f.cookie, f.csrf)
	var result struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		Retryable bool   `json:"retryable"`
		Certainty string `json:"certainty"`
	}
	if e := json.Unmarshal(rr.Body.Bytes(), &result); e != nil {
		t.Fatal(e)
	}
	if rr.Code != 400 || result.Code != "IMAGE_PROMPT_TOO_LONG" || result.Retryable || result.Certainty != "not_dispatched" || !strings.Contains(result.Message, "1500") {
		t.Fatalf("explicit local limit should be actionable: %d %s", rr.Code, rr.Body.String())
	}
	if snapshot() != before || providerCalls.Load() != 0 {
		t.Fatal("invalid read-only preview mutated records or dispatched provider")
	}
	in.Generation.Prompt = "保持作者确认的角色设定，纯净背景。"
	rr = request(f.api, "POST", base+"media-preview", in, f.cookie, f.csrf)
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body.String())
	}
	if snapshot() != before || providerCalls.Load() != 0 {
		t.Fatal("successful read-only preview mutated records or dispatched provider")
	}
}
func TestStoryMediaPromptActualPublicWire1663Characters(t *testing.T) {
	raw, e := os.ReadFile("testdata/story-preview-prompt/actual-render.json")
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		Messages                 []gateway.Message `json:"messages"`
		ActualProviderCharacters int               `json:"actualProviderCharacters"`
		AuthorCharacters         int               `json:"authorCharacters"`
	}
	if e = json.Unmarshal(raw, &f); e != nil {
		t.Fatal(e)
	}
	parts := []string{}
	for _, m := range f.Messages {
		parts = append(parts, m.Content)
	}
	if utf8.RuneCountInString(strings.Join(parts, "\n\n")) != 1663 || f.ActualProviderCharacters != 1663 || utf8.RuneCountInString(f.Messages[len(f.Messages)-1].Content) != 953 {
		t.Fatal("actual prior source/current author fixture changed")
	}
	g := gateway.Gateway{Image: gateway.Channel{Endpoint: "http://127.0.0.1:1/image", Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}, ImageProtocol: "minimax"}
	e = g.Validate(gateway.Request{Modality: "image", Count: 1, Size: "1536x1024", MaxOutputTokens: 4096, Messages: f.Messages})
	var ge *gateway.Error
	if !errors.As(e, &ge) || ge.Code != "IMAGE_PROMPT_TOO_LONG" || ge.Certainty != "not_dispatched" || !strings.Contains(ge.Message, "1663") {
		t.Fatal(e)
	}
	rr := httptest.NewRecorder()
	storyMethodHTTPError(rr, httptest.NewRequest("POST", "/", nil), fmt.Errorf("preview: %w", e))
	if rr.Code != 400 || !strings.Contains(rr.Body.String(), "1663") || !strings.Contains(rr.Body.String(), "IMAGE_PROMPT_TOO_LONG") {
		t.Fatal(rr.Code, rr.Body.String())
	}
}
func TestStoryGatewayHTTPErrorDoesNotInventNotDispatched(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		status    int
		code      string
		certainty string
	}{
		{"local-token", &gateway.Error{Code: "INVALID_TOKEN_LIMIT", Message: "Output limit must be between 1 and 16384 tokens.", Certainty: "not_dispatched"}, 400, "INVALID_TOKEN_LIMIT", "not_dispatched"},
		{"local-control", &gateway.Error{Code: "CONTROL_UNSUPPORTED", Message: "Unsupported image size.", Certainty: "not_dispatched"}, 400, "CONTROL_UNSUPPORTED", "not_dispatched"},
		{"local-config", &gateway.Error{Code: "PROVIDER_NOT_CONFIGURED", Message: "Set endpoint, model and key in backend environment settings.", Certainty: "not_dispatched"}, 503, "PROVIDER_NOT_CONFIGURED", "not_dispatched"},
		{"unknown", &gateway.Error{Code: "PROVIDER_OUTCOME_UNKNOWN", Message: "original unknown", Certainty: "unknown_outcome", Retryable: true}, 503, "PROVIDER_OUTCOME_UNKNOWN", "unknown_outcome"},
		{"contradictory", &gateway.Error{Code: "IMAGE_PROMPT_TOO_LONG", Message: "not a local validation", Certainty: "unknown_outcome", Retryable: true}, 503, "IMAGE_PROMPT_TOO_LONG", "unknown_outcome"},
		{"sql", errors.New("private database diagnostic"), 503, "STORY_METHOD_UNAVAILABLE", ""},
		{"domain", domain.E("scope_mismatch", "原范围不一致"), 403, "scope_mismatch", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			storyMethodHTTPError(rr, httptest.NewRequest("POST", "/", nil), c.err)
			var v struct {
				Code      string `json:"code"`
				Certainty string `json:"certainty"`
				Retryable bool   `json:"retryable"`
			}
			if e := json.Unmarshal(rr.Body.Bytes(), &v); e != nil {
				t.Fatal(e)
			}
			if rr.Code != c.status || v.Code != c.code || v.Certainty != c.certainty {
				t.Fatal(rr.Code, rr.Body.String())
			}
			if c.certainty != "" && v.Retryable {
				t.Fatal("gateway response must not authorize automatic dispatch retry")
			}
			if strings.Contains(rr.Body.String(), "private database diagnostic") {
				t.Fatal("raw SQL error leaked")
			}
		})
	}
}
