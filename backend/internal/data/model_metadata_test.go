package data

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func TestModelMetadataPGCASStatusOnlyAndOriginalCommandReceipt(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	original := domain.ModelMetadata{ID: "image-01", Name: "人工名称", Summary: "必须保留说明", Tags: "人物,插画", Modality: "image", Vendor: "minimax", Status: 1}
	save := SaveModelMetadataInput{CommandID: domain.ID(), Metadata: original}
	first, err := s.SaveModelMetadata(ctx, p, save, original)
	if err != nil || first.Revision != 1 {
		t.Fatal(first, err)
	}
	replay, err := s.SaveModelMetadata(ctx, p, save, original)
	if err != nil || !reflect.DeepEqual(first, replay) {
		t.Fatal("same original command was not recovered", replay, err)
	}
	stopped := SaveModelMetadataInput{CommandID: domain.ID(), ExpectedRevision: 1, StatusOnly: true, Metadata: domain.ModelMetadata{ID: original.ID, Revision: 1, Status: 0}}
	second, err := s.SaveModelMetadata(ctx, p, stopped, original)
	if err != nil || second.Status != 0 || second.Revision != 2 || second.Summary != original.Summary || second.Tags != original.Tags || second.Name != original.Name {
		t.Fatal("status-only write cleared metadata", second, err)
	}
	originalReceipt, err := s.ModelMetadataCommand(ctx, p, save.CommandID)
	if err != nil || !reflect.DeepEqual(first, originalReceipt) {
		t.Fatal("later stop rewrote original receipt", originalReceipt, err)
	}
	if _, err = s.SaveModelMetadata(ctx, p, SaveModelMetadataInput{CommandID: domain.ID(), ExpectedRevision: 1, Metadata: first}, first); err == nil {
		t.Fatal("stale revision overwrote latest status")
	}
	altered := save
	altered.Metadata.Summary = "different payload"
	if _, err = s.SaveModelMetadata(ctx, p, altered, altered.Metadata); err == nil {
		t.Fatal("same command accepted another payload")
	}
	foreign := p
	foreign.UserID = domain.ID()
	if _, err = s.ModelMetadataCommand(ctx, foreign, save.CommandID); err == nil {
		t.Fatal("another actor read private command receipt")
	}
	rows, err := s.ModelMetadata(ctx)
	if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0], second) {
		t.Fatal("persisted read differs", rows, err)
	}
}

func TestModelMetadataPGConcurrentCASCommitsExactlyOneChange(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	row := domain.ModelMetadata{ID: "image-01", Name: "名称", Modality: "image", Vendor: "minimax", Status: 1}
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.SaveModelMetadata(ctx, p, SaveModelMetadataInput{CommandID: domain.ID(), Metadata: row}, row)
			errors <- err
		}()
	}
	wg.Wait()
	close(errors)
	successes := 0
	for err := range errors {
		if err == nil {
			successes++
		}
	}
	var documents, commands int
	err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM model_metadata),(SELECT count(*) FROM model_metadata_commands)`).Scan(&documents, &commands)
	if err != nil || successes != 1 || documents != 1 || commands != 1 {
		t.Fatal("raced CAS left duplicate writes", successes, documents, commands, err)
	}
}
