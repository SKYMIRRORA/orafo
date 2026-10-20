package data

import (
	"context"
	"errors"
	"orafo/internal/domain"
	"testing"
)

func TestLongVideoPackageRejectionOnlyConfirmedEditorialChanges(t *testing.T) {
	for _, cause := range []error{domain.E("long_video_package_changed", "changed"), domain.E("delivery_review_required", "changed"), domain.E("long_video_source_changed", "changed")} {
		if longVideoPackageRejectionCause(cause) == nil {
			t.Fatal("confirmed change omitted", cause)
		}
	}
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded, errors.New("pg unavailable"), errors.Join(domain.E("long_video_package_changed", "changed"), errors.New("storage failed")), domain.E("forbidden", "no"), domain.E("long_video_record_unverifiable", "bad"), domain.E("long_video_package_invalid", "bad input"), errors.Join(domain.E("long_video_package_changed", "change"), context.DeadlineExceeded), errors.Join(domain.E("revision_conflict", "change"), context.Canceled)} {
		if longVideoPackageRejectionCause(cause) != nil {
			t.Fatal("unknown failure became rejection", cause)
		}
	}
}
