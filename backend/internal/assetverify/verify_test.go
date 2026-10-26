package assetverify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testLink(t *testing.T, target, link string, directory bool) {
	t.Helper()
	err := os.Symlink(target, link)
	if err == nil {
		return
	}
	if runtime.GOOS == "windows" && directory {
		cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "New-Item -ItemType Junction -Path $env:ORAFO_TEST_LINK -Target $env:ORAFO_TEST_TARGET | Out-Null")
		cmd.Env = append(os.Environ(), "ORAFO_TEST_LINK="+link, "ORAFO_TEST_TARGET="+target)
		if err := cmd.Run(); err != nil {
			t.Fatal("actual junction fixture unavailable", err)
		}
		return
	}
	if runtime.GOOS == "windows" {
		t.Skip("Windows denies file-symlink creation; run this same source in the Linux verifier suite")
	}
	t.Fatal("actual symlink fixture unavailable", err)
}

func sample(t *testing.T) (string, []byte, string, Index) {
	t.Helper()
	ws := uuid.NewString()
	body := []byte("synthetic original bytes")
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	root := t.TempDir()
	raw, _ := json.Marshal([]map[string]any{{"id": uuid.NewString(), "workspace_id": ws, "storage_key": hash[:2] + "/" + hash, "sha256": hash, "size": len(body), "name": "PRIVATE_NAME", "mime_type": "text/plain"}})
	idx, err := Parse(raw, ws)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ws, hash[:2], hash)
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	return root, raw, path, idx
}
func TestAssetVerificationStrictProvidedIndex(t *testing.T) {
	_, raw, _, idx := sample(t)
	ws := idx.Entries[0].WorkspaceID
	var original []map[string]any
	_ = json.Unmarshal(raw, &original)
	original[0]["name"] = "中文😀�\\ud800"
	unicodeIndex, _ := json.Marshal(original)
	if _, err := Parse(unicodeIndex, ws); err != nil {
		t.Fatal("valid Unicode or literal escape rejected", err)
	}
	for _, kind := range []string{"unknown", "case", "null", "duplicate-key", "duplicate-id", "foreign-workspace", "traversal", "float", "unsafe-size", "invalid-utf8", "trailing", "nested", "surrogate", "empty", "bytes-limit"} {
		t.Run(kind, func(t *testing.T) {
			var entries []map[string]any
			_ = json.Unmarshal(raw, &entries)
			var in []byte
			switch kind {
			case "unknown":
				entries[0]["verified"] = true
			case "case":
				entries[0]["ID"] = entries[0]["id"]
				delete(entries[0], "id")
			case "null":
				entries[0]["name"] = nil
			case "duplicate-key":
				in = []byte(strings.Replace(string(raw), `"size":`, `"size":1,"size":`, 1))
			case "duplicate-id":
				entries = append(entries, entries[0])
			case "foreign-workspace":
				entries[0]["workspace_id"] = uuid.NewString()
			case "traversal":
				entries[0]["storage_key"] = "../private"
			case "float":
				entries[0]["size"] = 1.5
			case "unsafe-size":
				entries[0]["size"] = float64(MaxObjectBytes + 1)
			case "invalid-utf8":
				in = append(append([]byte{}, raw...), 0xff)
			case "trailing":
				in = append(append([]byte{}, raw...), []byte(`[]`)...)
			case "nested":
				entries[0]["name"] = map[string]any{"private": "content"}
			case "surrogate":
				in = []byte(strings.Replace(string(raw), `PRIVATE_NAME`, `\ud800`, 1))
			case "empty":
				in = []byte(`[]`)
			case "bytes-limit":
				in = []byte(strings.Repeat(" ", MaxIndexBytes+1))
			}
			if in == nil {
				in, _ = json.Marshal(entries)
			}
			if _, err := Parse(in, ws); err == nil {
				t.Fatal("invalid index accepted", kind)
			}
		})
	}
	shared := original[0]
	shared["id"] = uuid.NewString()
	both, _ := json.Marshal([]map[string]any{original[0], shared})
	// Construct independent records; duplicate asset identity itself is forbidden.
	var first map[string]any
	_ = json.Unmarshal(raw[1:len(raw)-1], &first)
	both, _ = json.Marshal([]map[string]any{first, shared})
	good, err := Parse(both, ws)
	if err != nil || len(good.Entries) != 2 || good.ObjectCount != 1 || good.TotalBytes != idx.TotalBytes {
		t.Fatal(good, err)
	}
}
func TestAssetVerificationBytesAndFilesystemBoundary(t *testing.T) {
	for _, kind := range []string{"original", "hash", "size", "missing", "directory", "file-symlink", "parent-symlink", "root-symlink", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			root, _, path, idx := sample(t)
			ctx := context.Background()
			switch kind {
			case "hash":
				info, _ := os.Stat(path)
				_ = os.WriteFile(path, []byte(strings.Repeat("x", int(info.Size()))), 0600)
			case "size":
				_ = os.WriteFile(path, []byte("short"), 0600)
			case "missing":
				_ = os.Remove(path)
			case "directory":
				_ = os.Remove(path)
				_ = os.Mkdir(path, 0700)
			case "file-symlink":
				outside := filepath.Join(t.TempDir(), "private")
				_ = os.WriteFile(outside, []byte("PRIVATE"), 0600)
				_ = os.Remove(path)
				testLink(t, outside, path, false)
			case "parent-symlink":
				parent := filepath.Dir(path)
				moved := parent + "-original"
				if err := os.Rename(parent, moved); err != nil {
					t.Fatal(err)
				}
				testLink(t, moved, parent, true)
			case "root-symlink":
				link := filepath.Join(t.TempDir(), "root-link")
				testLink(t, root, link, true)
				root = link
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			err := Verify(ctx, root, idx)
			if kind == "original" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil {
				t.Fatal("boundary accepted", kind)
			} else if kind == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestAssetVerificationIndexRecordAndTotalByteLimits(t *testing.T) {
	_, raw, _, idx := sample(t)
	var one []map[string]any
	_ = json.Unmarshal(raw, &one)
	entries := make([]map[string]any, MaxRecords)
	for i := range entries {
		entries[i] = map[string]any{}
		for key, value := range one[0] {
			entries[i][key] = value
		}
		entries[i]["id"] = uuid.NewString()
	}
	maximum, _ := json.Marshal(entries)
	good, err := Parse(maximum, idx.Entries[0].WorkspaceID)
	if err != nil || len(good.Entries) != MaxRecords || good.ObjectCount != 1 {
		t.Fatal("maximum provided-index records rejected", err)
	}
	extra := map[string]any{}
	for key, value := range one[0] {
		extra[key] = value
	}
	extra["id"] = uuid.NewString()
	tooMany, _ := json.Marshal(append(entries, extra))
	if _, err = Parse(tooMany, idx.Entries[0].WorkspaceID); err == nil {
		t.Fatal("record limit bypassed")
	}
	one[0]["size"] = MaxObjectBytes
	extra["size"] = int64(1)
	extra["sha256"] = strings.Repeat("0", 64)
	extra["storage_key"] = "00/" + strings.Repeat("0", 64)
	tooLarge, _ := json.Marshal([]map[string]any{one[0], extra})
	if _, err = Parse(tooLarge, idx.Entries[0].WorkspaceID); err == nil {
		t.Fatal("aggregate byte limit bypassed")
	}
}

func TestAssetVerificationRootHandleSurvivesDirectoryReplacement(t *testing.T) {
	root, _, path, _ := sample(t)
	relative, err := filepath.Rel(root, path)
	if err != nil {
		t.Fatal(err)
	}
	anchored, err := openVerificationRoot(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer anchored.Close()
	oldBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(t.TempDir(), "original-pinned-directory")
	if err = os.Rename(root, moved); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		t.Log("Windows keeps the opened original directory pinned against replacement")
	} else {
		outside := t.TempDir()
		other := filepath.Join(outside, relative)
		_ = os.MkdirAll(filepath.Dir(other), 0700)
		_ = os.WriteFile(other, []byte("PRIVATE_OUTSIDE"), 0600)
		testLink(t, outside, root, true)
	}
	f, err := anchored.Open(relative)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	actual, err := io.ReadAll(f)
	if err != nil || string(actual) != string(oldBytes) {
		t.Fatal("an anchored root followed its replacement", string(actual), err)
	}
}
