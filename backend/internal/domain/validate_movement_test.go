package domain

import (
	"errors"
	"strings"
	"testing"
)

func movementErrorCode(t *testing.T, e error) string {
	t.Helper()
	var de *Error
	if !errors.As(e, &de) {
		t.Fatalf("expected domain error, got %v", e)
	}
	return de.Code
}

func TestShotAcceptsMovement(t *testing.T) {
	if e := ValidateEntityProperties("shot", map[string]any{"movement": "推镜", "durationSeconds": 4.0}); e != nil {
		t.Fatalf("shot movement rejected: %v", e)
	}
}

func TestOnlyShotAcceptsMovement(t *testing.T) {
	e := ValidateEntityProperties("character", map[string]any{"movement": "推镜"})
	if code := movementErrorCode(t, e); code != "invalid_argument" {
		t.Fatalf("character movement code = %q", code)
	}
}

func TestMovementLength(t *testing.T) {
	e := ValidateEntityProperties("shot", map[string]any{"movement": strings.Repeat("推", 41)})
	if code := movementErrorCode(t, e); code != "invalid_argument" {
		t.Fatalf("long movement code = %q", code)
	}
	e = ValidateEntityProperties("shot", map[string]any{"movement": ""})
	if code := movementErrorCode(t, e); code != "invalid_argument" {
		t.Fatalf("empty movement code = %q", code)
	}
	e = ValidateEntityProperties("shot", map[string]any{"movement": 3})
	if code := movementErrorCode(t, e); code != "invalid_argument" {
		t.Fatalf("numeric movement code = %q", code)
	}
}
