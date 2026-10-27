package assets

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestVerifiedUploadRechecksStagedBytesBeforePublication(t *testing.T) {
	service := archiveStagingService(t, nil)
	original := archiveStagingPNG(t)
	sum := archiveStagingHash(original)
	temp := filepath.Join(service.Root, "private-staging")
	if err := os.WriteFile(temp, append(append([]byte(nil), original...), 1), 0600); err != nil {
		t.Fatal(err)
	}
	key := sum[:2] + "/" + sum
	err := service.publishVerifiedUpload(context.Background(), archiveStagingPrincipal, temp, key, sum, int64(len(original)), "image/png", "original.png")
	var failure *domain.Error
	if !errors.As(err, &failure) || failure.Code != "checksum_mismatch" {
		t.Fatal("modified staging bytes reached immutable publication", err)
	}
	dest, err := service.Path(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed staging validation published CAS bytes", err)
	}
}

func TestArchivePublishCancellationWhileWaitingForCASDoesNotPublish(t *testing.T) {
	service := archiveStagingService(t, nil)
	content := archiveStagingPNG(t)
	stage, err := service.StageArchive(context.Background(), archiveStagingPrincipal, "original.png", archiveStagingHash(content), int64(len(content)), bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	defer stage.Discard()
	entry, _ := service.cacheLocks.LoadOrStore(stage.key, &sync.Mutex{})
	cache := entry.(*sync.Mutex)
	cache.Lock()
	var once sync.Once
	unlock := func() { once.Do(cache.Unlock) }
	defer unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- stage.Publish(ctx) }()
	deadline := time.Now().Add(time.Second)
	for stage.mu.TryLock() {
		stage.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("publisher did not enter its owned stage")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err = <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("cancelled publisher did not stop", err)
		}
	case <-time.After(time.Second):
		unlock()
		<-done
		t.Fatal("cancelled publisher kept waiting for CAS and could publish later")
	}
	dest, err := service.Path(stage.key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancelled publisher wrote immutable bytes", err)
	}
}
