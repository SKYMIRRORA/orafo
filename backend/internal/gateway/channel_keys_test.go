package gateway

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaskAPIKeyNeverEchoesRawSecret(t *testing.T) {
	secret := "sk-api-super-secret-fixture-abcd"
	mask := MaskAPIKey(secret)
	if mask == "" || strings.Contains(mask, "super-secret") || strings.Contains(mask, secret) {
		t.Fatalf("mask leaked raw key: %q", mask)
	}
	if !strings.HasPrefix(mask, "sk-api-") || !strings.HasSuffix(mask, "abcd") {
		t.Fatalf("unexpected mask shape: %q", mask)
	}
	if MaskAPIKey("") != "" {
		t.Fatal("empty key should mask to empty")
	}
}

func TestListChannelKeySlotsMasksConfiguredKeys(t *testing.T) {
	t.Setenv("ORAFO_TEXT_API_KEY", "sk-api-list-fixture-wxyz")
	t.Setenv("ORAFO_TEXT_PAYGO_API_KEY", "")
	t.Setenv("ORAFO_TEXT_SUBSCRIPTION_API_KEY", "sk-cp-list-fixture-sub1")
	t.Setenv("ORAFO_DASHSCOPE_TOKEN_PLAN_API_KEY", "sk-sp-list-fixture-tok1")
	slots := ListChannelKeySlots()
	byID := map[string]ChannelKeySlot{}
	for _, slot := range slots {
		byID[slot.ID] = slot
		if slot.Configured && (slot.Mask == "" || strings.Contains(slot.Mask, "list-fixture")) {
			t.Fatalf("slot %s leaked or empty mask: %#v", slot.ID, slot)
		}
	}
	if !byID["text-primary"].Configured || byID["text-primary"].BillingMode != "paygo" {
		t.Fatalf("text-primary: %#v", byID["text-primary"])
	}
	if byID["text-paygo"].Configured {
		t.Fatal("empty paygo should be unconfigured")
	}
	if byID["text-subscription"].BillingMode != "subscription" {
		t.Fatalf("subscription mode: %#v", byID["text-subscription"])
	}
	if byID["dashscope-token-plan"].BillingMode != "subscription" {
		t.Fatalf("token plan: %#v", byID["dashscope-token-plan"])
	}
}

func TestApplyChannelKeyUpdatesWritesEnvAndProcess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env.local")
	if err := os.WriteFile(path, []byte("ORAFO_TEXT_API_KEY=old-value\nORAFO_KEEP=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	SetChannelKeysEnvPath(path)
	t.Cleanup(func() { SetChannelKeysEnvPath("") })

	slots, err := ApplyChannelKeyUpdates([]ChannelKeyUpdate{
		{EnvVar: "ORAFO_TEXT_API_KEY", Value: "sk-api-apply-fixture-zz99"},
		{EnvVar: "ORAFO_TEXT_SUBSCRIPTION_API_KEY", Value: "sk-cp-apply-fixture-aa11"},
		{EnvVar: "ORAFO_IMAGE_PAYGO_API_KEY", Value: ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "old-value") || !strings.Contains(text, "ORAFO_TEXT_API_KEY=sk-api-apply-fixture-zz99") {
		t.Fatalf("env file not updated: %s", text)
	}
	if !strings.Contains(text, "ORAFO_KEEP=1") {
		t.Fatal("unrelated keys must stay")
	}
	if os.Getenv("ORAFO_TEXT_API_KEY") != "sk-api-apply-fixture-zz99" {
		t.Fatal("process env not set")
	}
	for _, slot := range slots {
		if slot.EnvVar == "ORAFO_TEXT_API_KEY" {
			if !slot.Configured || strings.Contains(slot.Mask, "apply-fixture") {
				t.Fatalf("bad slot projection: %#v", slot)
			}
		}
	}
}

func TestApplyChannelKeyUpdatesRejectsWrongPrefixAndUnknownEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env.local")
	_ = os.WriteFile(path, []byte("ORAFO_TEXT_API_KEY=\n"), 0o600)
	SetChannelKeysEnvPath(path)
	t.Cleanup(func() { SetChannelKeysEnvPath("") })

	if _, err := ApplyChannelKeyUpdates([]ChannelKeyUpdate{{EnvVar: "ORAFO_TEXT_PAYGO_API_KEY", Value: "sk-cp-wrong-side"}}); err == nil {
		t.Fatal("expected paygo prefix rejection")
	}
	if _, err := ApplyChannelKeyUpdates([]ChannelKeyUpdate{{EnvVar: "ORAFO_DATABASE_URL", Value: "postgres://x"}}); err == nil {
		t.Fatal("expected unknown env rejection")
	}
}

func TestReloadChannelKeysFromEnv(t *testing.T) {
	t.Setenv("ORAFO_TEXT_API_KEY", "sk-api-reload-fixture")
	t.Setenv("ORAFO_IMAGE_API_KEY", "sk-cp-reload-fixture")
	g := &Gateway{}
	g.ReloadChannelKeysFromEnv()
	if g.Text.APIKey != "sk-api-reload-fixture" || g.Image.APIKey != "sk-cp-reload-fixture" {
		t.Fatalf("reload failed: text=%q image=%q", g.Text.APIKey, g.Image.APIKey)
	}
}
