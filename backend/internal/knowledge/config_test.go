package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKnowledgeDevTunnelSettingIsExplicitAndProfileBound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knowledge-runtime.json")
	write := func(raw string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if tunnelDNSSetting("dev", "", path) {
		t.Fatal("missing configuration opted in")
	}
	write(`{"allowTunnelDNS":true}`)
	if !tunnelDNSSetting("dev", "", path) {
		t.Fatal("explicit local dev consent was ignored")
	}
	for _, profile := range []string{"", "production", "test"} {
		if tunnelDNSSetting(profile, "", path) {
			t.Fatal("local config leaked into another profile", profile)
		}
	}
	for _, explicit := range []string{"0", "false", "unexpected"} {
		if tunnelDNSSetting("dev", explicit, path) {
			t.Fatal("local consent overrode explicit environment refusal", explicit)
		}
	}
	if !tunnelDNSSetting("production", "1", path) {
		t.Fatal("existing explicit environment opt-in regressed")
	}
	for _, raw := range []string{`{}`, `{"allowTunnelDNS":false}`, `{"allowTunnelDNS":null}`, `{"allowTunnelDNS":"true"}`, `{"allowTunnelDNS":true,"extra":1}`, `{"allowTunnelDNS":true} {}`, strings.Repeat(" ", 1025) + `{"allowTunnelDNS":true}`, `{"allowTunnelDNS":true}` + strings.Repeat(" ", 1025)} {
		write(raw)
		if tunnelDNSSetting("dev", "", path) {
			t.Fatal("invalid local config opted in", raw)
		}
	}
}
