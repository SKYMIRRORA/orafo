package data

import (
	"context"
	"errors"
	"testing"

	"orafo/internal/domain"
)

func TestInterviewPackageRejectionDoesNotFinalizeCanceledOutcome(t *testing.T) {
	changed := domain.E("interview_package_changed", "original preview changed")
	if interviewPackageRejectionCause(changed) == nil {
		t.Fatal("a verified editorial change must remain recoverable as a rejection")
	}
	for _, cause := range []error{
		context.Canceled,
		context.DeadlineExceeded,
		errors.Join(changed, context.Canceled),
		errors.Join(context.DeadlineExceeded, changed),
		errors.Join(changed, errors.New("storage acknowledgement unavailable")),
	} {
		if interviewPackageRejectionCause(cause) != nil {
			t.Fatalf("uncertain canceled outcome must preserve the original operation: %v", cause)
		}
	}
}
