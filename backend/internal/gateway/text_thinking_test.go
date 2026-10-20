package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Every endpoint and credential here is an explicit local test fixture.
func thinkingTestGateway(t *testing.T, endpoint, model, mode, tokenParameter string) *Gateway {
	t.Helper()
	t.Setenv("ORAFO_TEXT_ENDPOINT", endpoint)
	t.Setenv("ORAFO_TEXT_MODEL", model)
	t.Setenv("ORAFO_TEXT_API_KEY", "explicit-local-test-only")
	t.Setenv("ORAFO_TEXT_THINKING", mode)
	t.Setenv("ORAFO_TEXT_TOKEN_PARAMETER", tokenParameter)
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	return FromEnv()
}

func thinkingWire(t *testing.T, name string, raw []byte) {
	t.Helper()
	dir := os.Getenv("ORAFO_THINKING_WIRE_DIR")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	f, e := os.OpenFile(filepath.Join(dir, name+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.Write(raw); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
}

func thinkingRequest() Request {
	return Request{OperationID: "thinking-local-operation", Modality: "text", Count: 1, MaxOutputTokens: 4096, Messages: []Message{{Role: "user", Content: "中文 <>&\nexplicit mock"}}}
}

func TestTextThinkingRequestWire(t *testing.T) {
	for _, token := range []string{"", "max_tokens", "max_completion_tokens"} {
		for _, mode := range []string{"", "adaptive", "disabled"} {
			name := token + "_" + mode
			t.Run(name, func(t *testing.T) {
				var calls atomic.Int32
				var actual []byte
				s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					actual, _ = io.ReadAll(r.Body)
					if r.Method != "POST" || r.Header.Get("X-Client-Request-Id") != "thinking-local-operation" {
						t.Error("original operation/method changed")
					}
					fmt.Fprint(w, `{"id":"mock-receipt","choices":[{"message":{"content":"MOCK COMPLETE"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":7}}`)
				}))
				defer s.Close()
				g := thinkingTestGateway(t, s.URL, "MiniMax-M3", mode, token)
				result, e := g.Generate(context.Background(), thinkingRequest())
				if e != nil || calls.Load() != 1 || result.Text != "MOCK COMPLETE" || result.ProviderRequestID != "mock-receipt" || result.FinishReason != "stop" || result.InputTokens != 11 || result.OutputTokens != 7 || result.Outcome != "confirmed_succeeded" || result.UsageCertainty != "reported" {
					t.Fatalf("receipt changed: %+v %v calls=%d", result, e, calls.Load())
				}
				thinkingWire(t, "request"+name, actual)
				// Frozen BE764 raw wire, plus ONLY the explicitly configured field.
				key := "max_completion_tokens"
				if token == "max_tokens" {
					key = "max_tokens"
				}
				expected := `{"` + key + `":4096,"messages":[{"role":"user","content":"中文 \u003c\u003e\u0026\nexplicit mock"}],"model":"MiniMax-M3","stream":false`
				if mode != "" {
					expected += `,"thinking":{"type":"` + mode + `"}`
				}
				expected += `}`
				if string(actual) != expected {
					t.Fatalf("wire differs\n got %s\nwant %s", actual, expected)
				}
			})
		}
	}
}

func TestTextThinkingInvalidConfigurationNeverDispatches(t *testing.T) {
	for _, tc := range []struct{ model, mode string }{
		{"MiniMax-M3", "enabled"}, {"MiniMax-M3", "DISABLED"}, {"MiniMax-M3", " disabled"}, {"MiniMax-M3", " "},
		{"MiniMax-M3.1-Flash-Preview", "disabled"}, {"MiniMax-M3.1-Flash-Preview", "adaptive"},
		{"MiniMax-M2.7", "disabled"}, {"MiniMax-M2.7", "adaptive"}, {"minimax-m3", "disabled"}, {"MiniMax-M3 ", "disabled"}, {"other", "adaptive"},
	} {
		t.Run(tc.model+"/"+tc.mode, func(t *testing.T) {
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				fmt.Fprint(w, `{"choices":[{"message":{"content":"MOCK"},"finish_reason":"stop"}]}`)
			}))
			defer s.Close()
			g := thinkingTestGateway(t, s.URL, tc.model, tc.mode, "")
			_, e := g.Generate(context.Background(), thinkingRequest())
			var pe *Error
			if !errors.As(e, &pe) || pe.Code != "TEXT_THINKING_INVALID" || pe.Certainty != "not_dispatched" || pe.Retryable || calls.Load() != 0 {
				t.Fatalf("invalid config reached provider: %v calls=%d", e, calls.Load())
			}
			cap, digest, e := g.MethodConfiguration("text.generate")
			if e == nil || cap.Available || digest != "" || !strings.Contains(cap.Reason, "MiniMax-M3") {
				t.Fatal("invalid dependency advertised as ready", cap, digest, e)
			}
		})
	}
}

func TestTextThinkingConfigurationPinAndCapabilities(t *testing.T) {
	endpoint := "https://example.invalid/v1/chat/completions?api-version=1"
	old := fmt.Sprintf("%x", sha256.Sum256([]byte("method-adapter-v1\x00"+endpoint+"\x00MiniMax-M3\x00chat-completions:")))
	seen := map[string]bool{}
	for _, mode := range []string{"", "adaptive", "disabled"} {
		g := thinkingTestGateway(t, endpoint, "MiniMax-M3", mode, "")
		cap, pin, e := g.MethodConfiguration("text.generate")
		if e != nil || !cap.Available || seen[pin] {
			t.Fatal("missing independent mode pin", mode, pin, e)
		}
		seen[pin] = true
		if mode == "" && pin != old {
			t.Fatal("empty mode changed legacy hash", pin, old)
		}
		if mode != "" && !strings.Contains(cap.Reason, mode) {
			t.Fatal("explicit server configuration invisible", cap)
		}
		raw, _ := json.Marshal(cap)
		thinkingWire(t, "capability-"+map[string]string{"": "omitted", "adaptive": "adaptive", "disabled": "disabled"}[mode], raw)
		if strings.Contains(string(raw), endpoint) || strings.Contains(string(raw), "explicit-local-test-only") {
			t.Fatal("capability disclosed secret/route")
		}
		g.Text.APIKey = "different-local-test-only"
		_, rotated, e := g.MethodConfiguration("text.generate")
		if e != nil || rotated != pin {
			t.Fatal("credential rotation changed mode pin")
		}
	}
	// Empty configuration remains valid for legacy/non-MiniMax text models.
	g := thinkingTestGateway(t, endpoint, "legacy-model", "", "")
	if e := g.Validate(thinkingRequest()); e != nil {
		t.Fatal(e)
	}
	// Text configuration has no effect on an image dependency or request.
	g.Image = Channel{Endpoint: endpoint, Model: "image-fixture", APIKey: "test-only"}
	_, before, e := g.MethodConfiguration("image.generate")
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("ORAFO_TEXT_THINKING", "invalid")
	g = FromEnv()
	g.Image = Channel{Endpoint: endpoint, Model: "image-fixture", APIKey: "test-only"}
	_, after, e := g.MethodConfiguration("image.generate")
	if e != nil || before != after {
		t.Fatal("text mode changed image pin", e)
	}
	if e := g.Validate(Request{Modality: "image", Count: 1, Size: "1024x1024", MaxOutputTokens: 100}); e != nil {
		t.Fatal("text config blocked image", e)
	}
}

func TestTextThinkingKeepsIncompleteAndUnknownReceipts(t *testing.T) {
	for _, mode := range []string{"adaptive", "disabled"} {
		for _, unknown := range []bool{false, true} {
			name := fmt.Sprintf("%s-unknown-%v", mode, unknown)
			t.Run(name, func(t *testing.T) {
				var calls atomic.Int32
				s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					if unknown {
						c, _, _ := w.(http.Hijacker).Hijack()
						c.Close()
						return
					}
					fmt.Fprint(w, `{"id":"mock-length-receipt","choices":[{"message":{"content":"partial text must not be adopted"},"finish_reason":"length"}],"usage":{"prompt_tokens":19,"completion_tokens":4096}}`)
				}))
				defer s.Close()
				g := thinkingTestGateway(t, s.URL, "MiniMax-M3", mode, "")
				r, e := g.Generate(context.Background(), thinkingRequest())
				var pe *Error
				if !errors.As(e, &pe) || pe.Retryable || calls.Load() != 1 {
					t.Fatal("failure retried or lost", e, calls.Load())
				}
				if unknown {
					if pe.Code != "PROVIDER_OUTCOME_UNKNOWN" || pe.Certainty != "unknown_outcome" {
						t.Fatal(e)
					}
				} else {
					if pe.Code != "OUTPUT_INCOMPLETE" || r.Outcome != "confirmed_incomplete" || r.FinishReason != "length" || r.ProviderRequestID != "mock-length-receipt" || r.InputTokens != 19 || r.OutputTokens != 4096 || r.UsageCertainty != "reported" || r.Text != "partial text must not be adopted" || r.Continuation != nil || len(r.Artifacts) != 0 || len(r.ArtifactRefs) != 0 {
						t.Fatalf("length falsely repaired: %+v %v", r, e)
					}
				}
			})
		}
	}
}
