package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestSessionCookieSecureSetting(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"", false}, {"  ", false}, {"false", false}, {"FALSE", false}, {"0", false},
		{"true", true}, {"TRUE", true}, {"1", true}, {" true ", true},
	} {
		if got, err := sessionCookieSecureSetting(tc.value); err != nil || got != tc.want {
			t.Fatalf("setting %q: got=%v err=%v", tc.value, got, err)
		}
	}
	for _, value := range []string{"yes", "automatic", "SECRET-EXAMPLE", "true,false"} {
		if _, err := sessionCookieSecureSetting(value); err == nil || err.Error() != "ORAFO_COOKIE_SECURE must be a boolean" {
			t.Fatalf("invalid setting was accepted or leaked: %v", err)
		}
	}
}

func TestSessionCookieBadConfigurationFailsBeforeDatabase(t *testing.T) {
	const helper = "ORAFO_TEST_SESSION_COOKIE_STARTUP"
	if os.Getenv(helper) == "1" {
		main()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSessionCookieBadConfigurationFailsBeforeDatabase$")
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(key, helper) && !strings.EqualFold(key, "ORAFO_COOKIE_SECURE") && !strings.EqualFold(key, "DATABASE_URL") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	const marker = "invalid-cookie-setting-do-not-log"
	cmd.Env = append(cmd.Env, helper+"=1", "ORAFO_COOKIE_SECURE="+marker, "DATABASE_URL=")
	output, err := cmd.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		t.Fatalf("startup must stop with exit 1, got %v", err)
	}
	if !strings.Contains(string(output), "session cookie configuration invalid") || strings.Contains(string(output), marker) || strings.Contains(string(output), "DATABASE_URL") {
		t.Fatalf("cookie validation did not fail before database startup or leaked configuration: %s", output)
	}
}
