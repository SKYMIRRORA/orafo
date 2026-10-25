package assets

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageKeySeparatorsReadSameOriginalFile(t *testing.T) {
	root := t.TempDir()
	service := &Service{Root: root}
	original := []byte("original asset bytes must survive cross-platform reads\x00\xff")
	digest := fmt.Sprintf("%x", sha256.Sum256(original))
	expected := filepath.Join(root, digest[:2], digest)
	if err := os.MkdirAll(filepath.Dir(expected), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(expected, original, 0600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{digest[:2] + "/" + digest, digest[:2] + "\\" + digest} {
		t.Run(key[:3], func(t *testing.T) {
			resolved, err := service.Path(key)
			if err != nil || resolved != expected {
				t.Fatalf("original file did not resolve: path=%q err=%v", resolved, err)
			}
			actual, err := os.ReadFile(resolved)
			if err != nil || !bytes.Equal(actual, original) || fmt.Sprintf("%x", sha256.Sum256(actual)) != digest {
				t.Fatalf("original bytes changed or could not be read: %v", err)
			}
		})
	}
}

func TestStorageKeyRejectsAbsoluteAndTraversal(t *testing.T) {
	service := &Service{Root: t.TempDir()}
	for _, key := range []string{
		"", "../outside", `..\outside`, "inside/../../outside", `inside\..\..\outside`,
		"/etc/passwd", `C:\Windows\system.ini`, "C:/Windows/system.ini", "C:relative",
		`\\server\share\asset`, "//server/share/asset", "asset\x00name",
	} {
		t.Run(fmt.Sprintf("%q", key), func(t *testing.T) {
			if resolved, err := service.Path(key); err == nil || resolved != "" {
				t.Fatalf("unsafe key was accepted: key=%q path=%q err=%v", key, resolved, err)
			}
		})
	}
}
