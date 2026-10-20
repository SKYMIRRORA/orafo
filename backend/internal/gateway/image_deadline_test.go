package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type imageDeadlineTransport func(*http.Request) (*http.Response, error)

func (f imageDeadlineTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestImageDeadlineAllAdaptersUseIndependentBoundedClient(t *testing.T) {
	for _, kind := range []string{"plain", "minimax", "legacy-edit", "seedream-edit", "seedream-reference"} {
		t.Run(kind, func(t *testing.T) {
			calls := 0
			transport := imageDeadlineTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				deadline, ok := r.Context().Deadline()
				remaining := time.Until(deadline)
				if !ok || remaining < DefaultImageRequestTimeout-time.Second || remaining > DefaultImageRequestTimeout {
					t.Fatalf("image still has the old shared deadline: %v %s", ok, remaining)
				}
				if r.Method != "POST" || r.Header.Get("X-Client-Request-Id") == "" || r.Header.Get("Idempotency-Key") != "" {
					t.Fatal("request identity or unsupported idempotency changed")
				}
				return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("unconfirmed")), Request: r}, nil
			})
			shared := &http.Client{Timeout: 180 * time.Second, Transport: transport}
			g := &Gateway{Image: Channel{"http://127.0.0.1:1/images/generations", "fixture-image", "fixture-key", true}, Client: shared}
			r := Request{OperationID: "same-original-operation", Modality: "image", Count: 1, MaxOutputTokens: 128, Messages: []Message{{Role: "user", Content: "fixture"}}}
			switch kind {
			case "minimax":
				g.ImageProtocol = "minimax"
			case "legacy-edit":
				r = seedreamTestRequest(t, g, 32, 40)
			case "seedream-edit", "seedream-reference":
				g = seedreamTestGateway("http://127.0.0.1:1/images/generations")
				g.Client = shared
				if kind == "seedream-edit" {
					r = seedreamTestRequest(t, g, 1024, 1024)
				} else {
					r = referenceSeedreamRequest(t, g, 3)
				}
			}
			result, err := g.Generate(context.Background(), r)
			var providerError *Error
			if !errors.As(err, &providerError) || providerError.Certainty != "unknown_outcome" || providerError.Retryable || result.ProviderJob != nil || calls != 1 {
				t.Fatalf("unknown became a retry or invented ticket: calls=%d result=%+v error=%v", calls, result, err)
			}
			if shared.Timeout != 180*time.Second || g.Client != shared {
				t.Fatal("shared non-image timeout was mutated")
			}
		})
	}
}

func TestImageDeadlineConfigurationBoundAndOtherModalities(t *testing.T) {
	for _, raw := range []string{"", "1", "600", "0", "601", "-1", "overflow", "999999999999999999999999"} {
		t.Run("env="+raw, func(t *testing.T) {
			t.Setenv("ORAFO_IMAGE_REQUEST_TIMEOUT_SECONDS", raw)
			g := FromEnv()
			imageClient, err := g.requestClient("image")
			valid := raw == "" || raw == "1" || raw == "600"
			if (err == nil) != valid {
				t.Fatal("invalid image timeout was silently accepted", err)
			}
			if valid && (imageClient.Timeout <= 0 || imageClient.Timeout > MaxImageRequestTimeout || (raw == "" && imageClient.Timeout != DefaultImageRequestTimeout)) {
				t.Fatal("image deadline escaped the configured bound")
			}
			for _, modality := range []string{"text", "video", "speech"} {
				client, err := g.requestClient(modality)
				if err != nil || client != g.Client || client.Timeout != 180*time.Second {
					t.Fatal("non-image client changed", modality, err)
				}
			}
		})
	}
}

func TestImageDeadlineActualHTTPStopsOnEarlierParentOrImageLimitWithoutResend(t *testing.T) {
	for _, mode := range []string{"image-limit", "parent-deadline", "parent-cancel"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			started := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				close(started)
				_, _ = io.Copy(io.Discard, r.Body)
				<-r.Context().Done()
			}))
			defer server.Close()
			g := &Gateway{Image: Channel{server.URL, "fixture-image", "fixture-key", true}, Client: server.Client()}
			ctx := context.Background()
			cancel := func() {}
			if mode == "image-limit" {
				g.ImageRequestTimeout = 50 * time.Millisecond
			} else if mode == "parent-deadline" {
				ctx, cancel = context.WithTimeout(ctx, 50*time.Millisecond)
			} else {
				ctx, cancel = context.WithCancel(ctx)
				go func() { <-started; cancel() }()
			}
			defer cancel()
			begin := time.Now()
			result, err := g.Generate(ctx, Request{OperationID: "original-only", Modality: "image", Count: 1, MaxOutputTokens: 1})
			var providerError *Error
			if !errors.As(err, &providerError) || providerError.Code != "PROVIDER_OUTCOME_UNKNOWN" || providerError.Retryable || result.ProviderJob != nil || result.ProviderRequestID != "" || calls.Load() != 1 || time.Since(begin) > 2*time.Second {
				t.Fatalf("parent control, one POST or unknown semantics changed: %+v %v calls=%d", result, err, calls.Load())
			}
		})
	}
}
