package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/httpapi"
)

func TestRuntimeWiringMakesTheSameProviderConfigurationAvailableToQuotes(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer provider.Close()
	for key, value := range map[string]string{
		"ORAFO_IMAGE_ENDPOINT": provider.URL, "ORAFO_IMAGE_MODEL": "image-01", "ORAFO_IMAGE_API_KEY": "test-only",
		"ORAFO_IMAGE_EDIT_ENDPOINT": provider.URL, "ORAFO_IMAGE_EDIT_MODEL": gateway.SeedreamEditModel, "ORAFO_IMAGE_EDIT_API_KEY": "test-only", "ORAFO_IMAGE_EDIT_PROTOCOL": gateway.SeedreamEditProtocol,
		"ORAFO_VIDEO_ENDPOINT": provider.URL, "ORAFO_VIDEO_MODEL": "MiniMax-H3", "ORAFO_VIDEO_API_KEY": "test-only", "ORAFO_VIDEO_PROTOCOL": "minimax",
		"ORAFO_TTS_ENDPOINT": provider.URL, "ORAFO_TTS_MODEL": "qwen3-tts-flash", "ORAFO_TTS_API_KEY": "test-only",
		"ORAFO_PRODUCT_VISUAL_RENDERER_DIR": "", "ORAFO_PRODUCT_VISUAL_RENDERER_PROFILE_DIGEST": "",
		"ORAFO_COMIC_RENDERER_DIR": "", "ORAFO_COMIC_RENDERER_PROFILE_DIGEST": "", "ORAFO_DEV_CAP_IMAGES": "0",
		"ORAFO_ALLOW_HTTP_PROVIDER": "true",
	} {
		t.Setenv(key, value)
	}
	pool, err := pgxpool.New(context.Background(), "postgres://test-only@127.0.0.1:1/test-only?sslmode=disable&pool_min_conns=0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := &data.Store{Pool: pool}
	files := &assets.Service{Store: store, Root: t.TempDir()}
	api := httpapi.New(store, files)
	t.Cleanup(api.Media.Close)
	// Already cancelled: exercise production wiring without dispatching an outbox
	// or connecting to a database, Temporal, or a provider.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := configureRuntime(ctx, api, store, files); err != nil {
		t.Fatal(err)
	}
	for name, items := range map[string][]harness.QuoteItem{
		"three references": {{Modality: "image", Calls: 3, Size: "1536x864"}},
		"three explicit Seedream zero-reference images": {{Modality: "image", Calls: 3, Size: "1536x864", Model: gateway.SeedreamEditModel}},
		"referenced first frame":                        {{Modality: "image", Calls: 1, Size: "1536x864", ReferenceImages: 3}},
		"first frame video":                             {{Modality: "video", Calls: 1, DurationSeconds: 5, Resolution: "768P", FirstFrame: true}},
		"speech":                                        {{Modality: "speech", Calls: 1, Characters: 40}},
	} {
		t.Run(name, func(t *testing.T) {
			want, err := harness.QuotePreview(api.DomainMethods.Gateway, items)
			if err != nil {
				t.Fatal(err)
			}
			got, err := harness.QuotePreview(api.Gateway, items)
			if err != nil || got.Credits != want.Credits || got.Version != want.Version || len(got.Lines) != 1 || got.Lines[0] != want.Lines[0] {
				t.Fatalf("API quote does not match runtime quote: got=%+v error=%v want=%+v", got, err, want)
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatalf("a quote dispatched %d provider requests", calls.Load())
	}
}
