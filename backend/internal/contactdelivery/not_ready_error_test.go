package contactdelivery

import (
	"context"
	"errors"
	"testing"
)

func TestNotReadyErrorExposesMisconfigReason(t *testing.T) {
	s := newService(func(string) string { return "" })
	err := s.Send(context.Background(), "email", "a@b.com", "123456", "login")
	var nr *NotReadyError
	if !errors.As(err, &nr) || !errors.Is(err, ErrNotReady) {
		t.Fatalf("want NotReadyError wrapping ErrNotReady, got %v", err)
	}
	if nr.Reason == "" {
		t.Fatal("reason must be observable")
	}
}
