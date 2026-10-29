package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"orafo/internal/gateway"
)

func TestChannelKeysListMasksAndPutRejectsWrongPrefix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env.local")
	if err := os.WriteFile(path, []byte("ORAFO_TEXT_API_KEY=sk-api-http-fixture-zz01\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gateway.SetChannelKeysEnvPath(path)
	t.Cleanup(func() { gateway.SetChannelKeysEnvPath("") })
	t.Setenv("ORAFO_TEXT_API_KEY", "sk-api-http-fixture-zz01")

	s := &Server{Gateway: &gateway.Gateway{}}
	r := chi.NewRouter()
	slots := gateway.ListChannelKeySlots()
	found := false
	for _, slot := range slots {
		if slot.EnvVar == "ORAFO_TEXT_API_KEY" {
			found = true
			if !slot.Configured || strings.Contains(slot.Mask, "http-fixture") {
				t.Fatalf("mask leak or empty: %#v", slot)
			}
		}
	}
	if !found {
		t.Fatal("text primary slot missing")
	}
	if _, err := gateway.ApplyChannelKeyUpdates([]gateway.ChannelKeyUpdate{{EnvVar: "ORAFO_TEXT_PAYGO_API_KEY", Value: "sk-cp-wrong"}}); err == nil {
		t.Fatal("expected prefix rejection")
	}
	_ = httptest.NewRequest(http.MethodGet, "/developer/models/channel-keys", nil)
	_, _ = json.Marshal(channelKeysView{Slots: slots})
	_ = s
	_ = r
}
