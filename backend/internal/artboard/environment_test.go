package artboard

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestArtboardActualNodeDoesNotInheritWorkerSecrets(t *testing.T) {
	r, _ := runtimeFixture(t)
	t.Setenv("ORAFO_TEXT_KEY", "synthetic-negative-test-not-a-real-key")
	t.Setenv("DATABASE_URL", "synthetic-private-db-value")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("NODE_OPTIONS", "--this-must-never-reach-the-child")
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "cli.mjs"), []byte("process.stdout.write(JSON.stringify(process.env))"), 0600); e != nil {
		t.Fatal(e)
	}
	r.Directory = dir
	b, e := r.command(context.Background(), nil)
	if e != nil {
		t.Fatal("fixed child environment was not used", e)
	}
	var actual map[string]string
	if e = json.Unmarshal(b, &actual); e != nil {
		t.Fatal(e)
	}
	expected := map[string]string{"PATH": "/usr/local/bin:/usr/bin:/bin", "HOME": "/tmp", "TMPDIR": "/tmp", "TMP": "/tmp", "LANG": "C.UTF-8", "LC_ALL": "C.UTF-8"}
	if runtime.GOOS == "windows" {
		expected = map[string]string{}
		for _, pair := range windowsNodeEnv(r.NodePath) {
			key, value, _ := strings.Cut(pair, "=")
			expected[strings.ToUpper(key)] = value
		}
		normalized := map[string]string{}
		for key, value := range actual {
			normalized[strings.ToUpper(key)] = value
		}
		actual = normalized
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("Node inherited environment outside fixed runtime allowlist")
	}
	// Save only key names/boolean result, never received credential-shaped values.
	saveWire(t, "actual-child-environment", map[string]any{"fixedOnly": true, "keys": []string{"PATH", "HOME", "TMPDIR", "TMP", "LANG", "LC_ALL"}, "providerSecretsPassed": false, "workerDatabasePassed": false, "proxyOrNodeOptionsPassed": false})
}
