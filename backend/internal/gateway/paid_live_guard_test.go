package gateway

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const paidMiniMaxImageEndpoint = "https://api.minimaxi.com/v1/image_generation"
const paidSeedreamImageEndpoint = "https://ark.cn-beijing.volces.com/api/v3/images/generations"

// These guards exist only in the opt-in test binary. No receipt is an approval
// or a successful dispatch: it permanently fences a possible paid request.
type paidImageGuard struct {
	directory string
	base      http.RoundTripper
}

func validatePaidImageConfiguration(g *Gateway) error {
	if g == nil || g.Client == nil || g.Image.Model != "image-01" || g.ImageProtocol != "minimax" || g.Image.Endpoint != paidMiniMaxImageEndpoint || g.ImageEditModel != SeedreamEditModel || g.ImageEditProtocol != SeedreamEditProtocol || g.ImageEditEndpoint != paidSeedreamImageEndpoint {
		return fmt.Errorf("paid image test requires its exact MiniMax/Seedream models, protocols and official endpoints")
	}
	return nil
}

func newPaidImageGuard(directory string, base http.RoundTripper) (*paidImageGuard, error) {
	if !filepath.IsAbs(directory) {
		return nil, fmt.Errorf("paid image evidence directory must be an absolute new path")
	}
	if err := os.MkdirAll(filepath.Dir(directory), 0700); err != nil {
		return nil, err
	}
	// Existing directories, including incomplete/failed previous runs, are never
	// reopened. The caller must reconcile their original receipts first.
	if err := os.Mkdir(directory, 0700); err != nil {
		return nil, fmt.Errorf("paid image evidence directory must not exist: %w", err)
	}
	if base == nil {
		base = http.DefaultTransport
	}
	return &paidImageGuard{directory: directory, base: base}, nil
}

func (g *paidImageGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return g.base.RoundTrip(r)
	}
	if r.Method != http.MethodPost || r.URL == nil || r.Body == nil {
		return nil, fmt.Errorf("unapproved paid image request")
	}
	var name, model, size string
	var references int
	switch r.URL.String() {
	case paidMiniMaxImageEndpoint:
		name, model, size = "minimax", "image-01", "864x1536"
	case paidSeedreamImageEndpoint:
		name, model, size, references = "seedream", SeedreamEditModel, "1536x656", 1
	default:
		return nil, fmt.Errorf("unapproved paid image POST destination")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, (2<<20)+1))
	_ = r.Body.Close()
	if err != nil || len(raw) > 2<<20 {
		return nil, fmt.Errorf("paid image request exceeds the reviewed body limit")
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil || body["model"] != model {
		return nil, fmt.Errorf("paid image model differs from the reviewed scope")
	}
	if name == "minimax" {
		if len(body) != 7 || body["n"] != float64(1) || body["width"] != float64(864) || body["height"] != float64(1536) || body["response_format"] != "base64" || body["prompt_optimizer"] != false || body["prompt"] != "竖构图的雨夜空街道，一盏暖色路灯，没有人物和文字。" {
			return nil, fmt.Errorf("paid MiniMax image size, count or controls differ from the reviewed scope")
		}
	} else {
		images, ok := body["image"].([]any)
		if len(body) != 7 || body["size"] != size || body["output_format"] != "png" || body["response_format"] != "b64_json" || body["watermark"] != false || body["prompt"] != "宽银幕的雨夜空街道，色调靠近参考图，没有人物和文字。" || !ok || len(images) != 1 {
			return nil, fmt.Errorf("paid Seedream image size, single output or reference count differs from the reviewed scope")
		}
		if reference, ok := images[0].(string); !ok || !strings.HasPrefix(reference, "data:image/png;base64,") || len(reference) <= len("data:image/png;base64,") {
			return nil, fmt.Errorf("paid Seedream requires the single embedded synthetic PNG reference")
		}
	}
	intent := map[string]any{"schemaVersion": 1, "recordedAt": time.Now().UTC(), "test": "TestLiveImage", "provider": name, "model": model, "size": size, "outputs": 1, "references": references, "bodySHA256": fmt.Sprintf("%x", sha256.Sum256(raw)), "outcome": "dispatch_intent_only_reconcile_without_resend"}
	file, err := os.OpenFile(filepath.Join(g.directory, "paid-"+name+"-dispatch-intent.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("paid image intent already exists or cannot be created; no resend: %w", err)
	}
	writeErr := json.NewEncoder(file).Encode(intent)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return nil, fmt.Errorf("paid image intent was not durably recorded; no dispatch")
	}
	return g.base.RoundTrip(r)
}

type paidImageRoundTripFunc func(*http.Request) (*http.Response, error)

func (f paidImageRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func paidImageRequest(t *testing.T, seedream bool, change func(map[string]any)) *http.Request {
	t.Helper()
	endpoint := paidMiniMaxImageEndpoint
	body := miniMaxImageBody("image-01", "竖构图的雨夜空街道，一盏暖色路灯，没有人物和文字。", "864x1536")
	if seedream {
		endpoint = paidSeedreamImageEndpoint
		body = map[string]any{"model": SeedreamEditModel, "prompt": "宽银幕的雨夜空街道，色调靠近参考图，没有人物和文字。", "size": "1536x656", "output_format": "png", "response_format": "b64_json", "watermark": false, "image": []string{"data:image/png;base64,c3ludGhldGlj"}}
	}
	if change != nil {
		change(body)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer synthetic-guard-sentinel")
	return r
}

func TestPaidImageGuardPersistsBeforeDispatchAndNeverResends(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		t.Run(fmt.Sprint(uncertain), func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "exclusive-paid-run")
			calls := 0
			base := paidImageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				name := "minimax"
				if r.URL.String() == paidSeedreamImageEndpoint {
					name = "seedream"
				}
				raw, err := os.ReadFile(filepath.Join(directory, "paid-"+name+"-dispatch-intent.json"))
				if err != nil || bytes.Contains(raw, []byte("synthetic-guard-sentinel")) {
					t.Fatal("intent absent before POST or contains authorization", err)
				}
				if uncertain {
					return nil, fmt.Errorf("synthetic response lost")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			})
			guard, err := newPaidImageGuard(directory, base)
			if err != nil {
				t.Fatal(err)
			}
			for _, seedream := range []bool{false, true} {
				_, err = guard.RoundTrip(paidImageRequest(t, seedream, nil))
				if (err != nil) != uncertain {
					t.Fatal(err)
				}
				if _, err = guard.RoundTrip(paidImageRequest(t, seedream, nil)); err == nil {
					t.Fatal("same paid operation resent")
				}
			}
			if calls != 2 {
				t.Fatal("paid POST count changed", calls)
			}
			if _, err = newPaidImageGuard(directory, base); err == nil {
				t.Fatal("a later process could reopen the same paid evidence directory")
			}
		})
	}
}

func TestPaidImageGuardRejectsScopeChangesBeforeIntent(t *testing.T) {
	tests := []struct {
		name     string
		seedream bool
		change   func(map[string]any)
	}{
		{"model", false, func(b map[string]any) { b["model"] = "different-model" }},
		{"count", false, func(b map[string]any) { b["n"] = 2 }},
		{"size", false, func(b map[string]any) { b["width"] = 1024 }},
		{"new-control", false, func(b map[string]any) { b["subject_reference"] = []any{} }},
		{"seedream-model", true, func(b map[string]any) { b["model"] = "other-seedream" }},
		{"seedream-size", true, func(b map[string]any) { b["size"] = "2048x2048" }},
		{"second-reference", true, func(b map[string]any) { b["image"] = []string{"one", "two"} }},
		{"multiple-outputs", true, func(b map[string]any) { b["sequential_image_generation"] = "auto" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "paid-run")
			guard, err := newPaidImageGuard(directory, paidImageRoundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("scope violation reached the transport")
				return nil, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = guard.RoundTrip(paidImageRequest(t, test.seedream, test.change)); err == nil {
				t.Fatal("changed paid scope accepted")
			}
			entries, err := os.ReadDir(directory)
			if err != nil || len(entries) != 0 {
				t.Fatal("invalid request created a dispatch intent", entries, err)
			}
		})
	}
}

func TestPaidImageGuardPinsConfigurationAndDestination(t *testing.T) {
	g := &Gateway{Client: &http.Client{}, Image: Channel{Model: "image-01", Endpoint: paidMiniMaxImageEndpoint}, ImageProtocol: "minimax", ImageEditModel: SeedreamEditModel, ImageEditProtocol: SeedreamEditProtocol, ImageEditEndpoint: paidSeedreamImageEndpoint}
	if err := validatePaidImageConfiguration(g); err != nil {
		t.Fatal(err)
	}
	g.Image.Model = "image-01-live"
	if validatePaidImageConfiguration(g) == nil {
		t.Fatal("unreviewed image model accepted")
	}
	if _, err := newPaidImageGuard("relative-evidence", nil); err == nil {
		t.Fatal("relative evidence path accepted")
	}
	guard, err := newPaidImageGuard(filepath.Join(t.TempDir(), "paid-run"), paidImageRoundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("unreviewed destination reached the transport")
		return nil, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	r := paidImageRequest(t, false, nil)
	r.URL.Host = "different.invalid"
	if _, err = guard.RoundTrip(r); err == nil {
		t.Fatal("unreviewed destination accepted")
	}
}
