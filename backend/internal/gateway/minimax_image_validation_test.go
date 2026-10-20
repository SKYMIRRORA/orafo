package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMiniMaxPromptExactUnicodeLimitPlainAndReference(t *testing.T) {
	var pngBytes bytes.Buffer
	_ = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	for _, reference := range []bool{false, true} {
		for _, length := range []int{1500, 1501} {
			name := "plain"
			if reference {
				name = "reference"
			}
			if length == 1500 {
				name += "_1500"
			} else {
				name += "_1501"
			}
			t.Run(name, func(t *testing.T) {
				calls := 0
				original := strings.Repeat("😀", length)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls++
					var body map[string]any
					_ = json.NewDecoder(r.Body).Decode(&body)
					if body["prompt"] != original {
						t.Error("original Unicode prompt was changed")
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-receipt", "base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}})
				}))
				defer server.Close()
				g := &Gateway{Image: Channel{server.URL, "image-01", "synthetic-key", true}, ImageProtocol: "minimax", Client: server.Client()}
				req := Request{Modality: "image", Count: 1, MaxOutputTokens: 1000, Messages: []Message{{Role: "user", Content: original}}}
				if reference {
					req.Reference = &ReferenceImage{Role: "identity", MIME: "image/png", Data: pngBytes.Bytes()}
				}
				_, err := g.Generate(context.Background(), req)
				if length == 1500 {
					if err != nil || calls != 1 {
						t.Fatal(err, calls)
					}
				} else {
					var problem *Error
					if !errors.As(err, &problem) || problem.Code != "IMAGE_PROMPT_TOO_LONG" || problem.Certainty != "not_dispatched" || problem.Retryable || calls != 0 || !strings.Contains(problem.Message, "1501") {
						t.Fatal(err, calls)
					}
				}
				if req.Messages[0].Content != original {
					t.Fatal("input mutated")
				}
			})
		}
	}
}

func TestMiniMaxPromptIncludesSeparatorsAndLeavesOtherProtocolsUnchanged(t *testing.T) {
	g := &Gateway{Image: Channel{"https://example.invalid/images", "image-01", "synthetic-key", false}, ImageProtocol: "minimax"}
	req := Request{Modality: "image", Count: 1, MaxOutputTokens: 1000, Messages: []Message{{Content: strings.Repeat("中", 1499)}, {Content: ""}}}
	var problem *Error
	if err := g.Validate(req); !errors.As(err, &problem) || problem.Code != "IMAGE_PROMPT_TOO_LONG" {
		t.Fatal(err)
	}
	g.ImageProtocol = ""
	if err := g.Validate(req); err != nil {
		t.Fatal("applied MiniMax limit to another protocol", err)
	}
	req.Size = "1536x864"
	if err := g.Validate(req); err == nil {
		t.Fatal("unsupported provider gained 16:9 size")
	}
	g.ImageProtocol = "minimax"
	req.Messages = nil
	if err := g.Validate(req); err != nil {
		t.Fatal(err)
	}
}

func TestMiniMaxFailureRetainsSanitizedBoundedProviderDetailAndFailedOutcome(t *testing.T) {
	key := "synthetic-secret-with-unusual-characters-☃"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "original-2013", "base_resp": map[string]any{"status_code": 2013, "status_msg": "invalid params: prompt too long; API_KEY=" + key + " Authorization: Bearer abcdefghijk https://bad.invalid/?token=bad " + strings.Repeat("诊断", 200)}})
	}))
	defer server.Close()
	g := &Gateway{Image: Channel{server.URL, "image-01", key, true}, ImageProtocol: "minimax", Client: server.Client()}
	result, err := g.Generate(context.Background(), Request{Modality: "image", Count: 1, MaxOutputTokens: 1000, Messages: []Message{{Content: "original prompt"}}})
	var problem *Error
	if !errors.As(err, &problem) || problem.Code != "MINIMAX_STATUS_2013" || problem.Certainty != "confirmed_failed" || problem.Retryable || result.Outcome != "confirmed_failed" || result.UsageCertainty != "unreported" || result.ProviderRequestID != "original-2013" || calls != 1 {
		t.Fatal(result, err, calls)
	}
	for _, secret := range []string{key, "abcdefghijk", "bad.invalid", "token=bad"} {
		if strings.Contains(problem.Message, secret) {
			t.Fatal("provider diagnostics leaked credential/link")
		}
	}
	if !strings.Contains(problem.Message, "invalid params: prompt too long") || utf8.RuneCountInString(problem.Message) > 360 {
		t.Fatal("safe bounded provider detail missing")
	}
}

func TestMiniMaxImageDecodeFailureKeepsReceiptAndNeverClaimsSuccess(t *testing.T) {
	for _, payload := range []string{"%%%invalid-base64", base64.StdEncoding.EncodeToString([]byte("not an image"))} {
		t.Run(payload, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "original-invalid-image", "base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"image_base64": []string{payload}}})
			}))
			defer server.Close()
			g := &Gateway{Image: Channel{server.URL, "image-01", "synthetic-only", true}, ImageProtocol: "minimax", Client: server.Client()}
			result, e := g.Generate(context.Background(), Request{Modality: "image", Count: 1, MaxOutputTokens: 1000, Messages: []Message{{Content: "original prompt"}}})
			var problem *Error
			if !errors.As(e, &problem) || problem.Certainty != "confirmed_failed" || problem.Retryable || result.ProviderRequestID != "original-invalid-image" || result.Outcome != "confirmed_failed" || result.UsageCertainty != "unreported" || len(result.Artifacts) != 0 || calls != 1 {
				t.Fatal(result, e, calls)
			}
		})
	}
}
