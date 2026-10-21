package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOriginalVideoFailureRetainsSafeReasonWithOneGETAndNoPOST(t *testing.T) {
	const key = "synthetic-video-secret-☃"
	for _, item := range []struct {
		name, reason, want string
		code               any
	}{
		{"actual-moderation-response", "content blocked by moderation", "1026: content blocked by moderation", "1026"},
		{"numeric-code", "task failed", "1026: task failed", 1026},
		{"bounded-private-detail", "content blocked; API_KEY=" + key + " Authorization: Bearer arbitrary-secret upstream " + `{"api_key":"short-private-key","password":"prefix'long-private-tail","secret":"prefix\"escaped-private-tail"} {'token':'prefix"single-private-tail'}` + " https://signed.invalid/result?token=private\n" + strings.Repeat("诊断", 1000), "1026: content blocked", "1026"},
	} {
		t.Run(item.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodGet || r.URL.Path != "/v2/query/video_generation/original-ticket" || r.URL.RawQuery != "" || r.ContentLength > 0 || r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("X-Client-Request-Id") != "original-operation" {
					t.Error("Original receipt query method/path/auth/operation changed")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "original-ticket", "status": "failed", "error": map[string]any{"code": item.code, "message": item.reason}, "private_unused_field": "never retain raw body"}})
			}))
			defer server.Close()
			g := &Gateway{Video: Channel{server.URL + "/v1", "MiniMax-H3", key, true}, VideoProtocol: "minimax", Client: server.Client()}
			job := ProviderJob{Kind: "minimax-video-v2", ID: "original-ticket", ConfigurationID: channelFingerprint(g.Video)}
			result, err := g.ResumeProvider(context.Background(), Request{OperationID: "original-operation", Modality: "video"}, job)
			var problem *Error
			if !errors.As(err, &problem) || problem.Code != "PROVIDER_VIDEO_FAILED" || problem.Certainty != "confirmed_failed" || problem.Retryable || result.Outcome != "confirmed_failed" || result.UsageCertainty != "unreported" || result.ProviderRequestID != job.ID || result.ProviderJob == nil || result.ProviderJob.ID != job.ID || len(result.Artifacts) != 0 || calls != 1 {
				t.Fatal("Original failure identity/outcome/retryability changed", result, err, calls)
			}
			if !strings.Contains(problem.Message, item.want) || utf8.RuneCountInString(problem.Message) > 340 {
				t.Fatal("Bounded terminal reason missing")
			}
			for _, private := range []string{key, "arbitrary-secret", "short-private-key", "long-private-tail", "escaped-private-tail", "single-private-tail", "signed.invalid", "token=private", "private_unused_field", "never retain raw body", "\n"} {
				if strings.Contains(problem.Message, private) {
					t.Fatal("Private provider response detail escaped redaction")
				}
			}
		})
	}
}

func TestOriginalVideoSuccessIgnoresUnrelatedErrorShapeAndKeepsOneGETDownload(t *testing.T) {
	queries, downloads, posts := 0, 0, 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			posts++
			t.Error("Receipt retrieval must never POST")
		}
		if r.URL.Path == "/v2/query/video_generation/original-ticket" {
			queries++
			_ = json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "original-ticket", "status": "succeeded", "error": []any{"unknown shape must not affect success"}, "content": map[string]any{"url": server.URL + "/original.mp4"}, "usage": map[string]any{"output_seconds": 5}}})
			return
		}
		if r.URL.Path != "/original.mp4" {
			t.Error("Wrong original download")
		}
		downloads++
		_, _ = w.Write(fixtureMP4())
	}))
	defer server.Close()
	g := &Gateway{Video: Channel{server.URL, "MiniMax-H3", "fixture-key", true}, VideoProtocol: "minimax", Client: server.Client(), DownloadClient: server.Client()}
	job := ProviderJob{Kind: "minimax-video-v2", ID: "original-ticket", ConfigurationID: channelFingerprint(g.Video)}
	result, err := g.ResumeProvider(context.Background(), Request{OperationID: "original-operation", Modality: "video"}, job)
	if err != nil || result.Outcome != "confirmed_succeeded" || len(result.Artifacts) != 1 || result.ProviderJob == nil || result.ProviderJob.OutputSeconds != 5 || queries != 1 || downloads != 1 || posts != 0 {
		t.Fatal("Successful original retrieval changed", result, err, queries, downloads, posts)
	}
}

func TestVideoFailureUnknownErrorShapeKeepsGenericConfirmedFailure(t *testing.T) {
	for _, raw := range []string{`null`, `"unexpected"`, `{"code":[],"message":{}}`} {
		if detail := safeVideoFailureDetail(json.RawMessage(raw), "fixture-secret"); detail != "" {
			t.Fatal("Unsupported shape was retained", detail)
		}
	}
}
