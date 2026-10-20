package data

import (
	"orafo/internal/domain"
	"testing"
)

func TestBriefAcceptsWidescreenRatio(t *testing.T) {
	if e := validateBrief(&domain.BriefDocument{SchemaVersion: 1, AspectRatio: "2.35:1"}); e != nil {
		t.Fatalf("2.35:1 rejected: %v", e)
	}
}

func TestBriefStillRejectsUnknownRatio(t *testing.T) {
	if e := validateBrief(&domain.BriefDocument{SchemaVersion: 1, AspectRatio: "5:7"}); e == nil {
		t.Fatal("unknown ratio accepted")
	}
}
