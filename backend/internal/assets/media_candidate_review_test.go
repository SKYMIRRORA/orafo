package assets

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestMediaCandidateReviewVerifiesActualOriginalBytesWithoutDatabase(t *testing.T) {
	root := t.TempDir()
	body := []byte("immutable original media bytes")
	sum := data.Hash(string(body))
	key := sum[:2] + "/" + sum
	path := filepath.Join(root, filepath.FromSlash(key))
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, body, 0600); e != nil {
		t.Fatal(e)
	}
	s := &Service{Root: root}
	row := domain.Row{"storage_key": key, "sha256": sum, "size": len(body)}
	if e := s.VerifyMediaCandidateBytes(context.Background(), row); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte("changed original media bytes!"), 0600); e != nil {
		t.Fatal(e)
	}
	if s.VerifyMediaCandidateBytes(context.Background(), row) == nil {
		t.Fatal("changed file passed DB-only pin")
	}
	if e := os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if s.VerifyMediaCandidateBytes(context.Background(), row) == nil {
		t.Fatal("missing file passed")
	}
}
