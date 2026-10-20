package objectstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestHashFileContextPreservesFullOriginalDigestAndSize(t *testing.T) {
	for _, body := range [][]byte{{}, bytes.Repeat([]byte("immutable 原件 😀\x00\r\n"), 20000)} {
		filename := filepath.Join(t.TempDir(), "original.bin")
		if e := os.WriteFile(filename, body, 0600); e != nil {
			t.Fatal(e)
		}
		expected := sha256.Sum256(body)
		for _, hash := range []func(string) (string, int64, error){HashFile, func(p string) (string, int64, error) { return HashFileContext(context.Background(), p) }} {
			digest, size, e := hash(filename)
			if e != nil || digest != hex.EncodeToString(expected[:]) || size != int64(len(body)) {
				t.Fatalf("full original hash changed: %s %d %v", digest, size, e)
			}
		}
	}
}

type cancellingHashReader struct {
	cancel context.CancelFunc
	reads  int
}

func (r *cancellingHashReader) Read(p []byte) (int, error) {
	r.reads++
	copy(p, "partial immutable file")
	r.cancel()
	return len("partial immutable file"), nil
}

func TestContextHashNeverPublishesPartialDigestAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := &cancellingHashReader{cancel: cancel}
	digest, size, e := hashReaderContext(ctx, reader)
	if !errors.Is(e, context.Canceled) || digest != "" || size != 0 || reader.reads != 1 {
		t.Fatalf("partial hash escaped after cancelled read: %q %d %v reads=%d", digest, size, e, reader.reads)
	}
}

func TestHashFileContextRejectsCancelledReadBeforeOpening(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	digest, size, e := HashFileContext(ctx, filepath.Join(t.TempDir(), "missing.bin"))
	if !errors.Is(e, context.Canceled) || digest != "" || size != 0 {
		t.Fatalf("cancellation was replaced with a storage error: %q %d %v", digest, size, e)
	}
}

type brokenHashReader struct{ read bool }

func (r *brokenHashReader) Read(p []byte) (int, error) {
	if r.read {
		return 0, io.ErrUnexpectedEOF
	}
	r.read = true
	return copy(p, "valid prefix"), nil
}

func TestContextHashRejectsIncompleteOriginalRead(t *testing.T) {
	digest, size, e := hashReaderContext(context.Background(), &brokenHashReader{})
	if !errors.Is(e, io.ErrUnexpectedEOF) || digest != "" || size != 0 {
		t.Fatalf("incomplete original returned a usable digest: %q %d %v", digest, size, e)
	}
}

func TestPutFileCancellationDoesNotBecomeChecksumMismatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := &S3{}
	e := store.PutFile(ctx, "workspace/original", "unread-path", "text/plain", "original.txt", "wrong-checksum")
	if !errors.Is(e, context.Canceled) {
		t.Fatalf("cancelled PutFile became another failure: %v", e)
	}
}
