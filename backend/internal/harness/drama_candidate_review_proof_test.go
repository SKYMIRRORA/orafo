package harness

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

func TestDramaCandidateReviewProofRefusalsDoNotHideAuthorityOrStorageErrors(t *testing.T) {
	for _, code := range []string{"drama_recheck_required", "drama_read_required", "drama_review_coverage_incomplete", "DRAMA_WRITING_PLAN_STALE", "drama_memory_invalidated", "revision_conflict", "knowledge_unavailable", "knowledge_permission_unavailable", "knowledge_reference_stale"} {
		t.Run(code, func(t *testing.T) {
			if !dramaCandidateReviewProofDenied(fmt.Errorf("original proof: %w", domain.E(code, "fixed proof refusal"))) {
				t.Fatal("explicit proof refusal was not projected")
			}
		})
	}
	for name, err := range map[string]error{
		"forbidden":              domain.E("forbidden", "revoked author"),
		"unauthorized":           domain.E("unauthorized", "missing identity"),
		"permission denied":      domain.E("permission_denied", "revoked authority"),
		"unknown domain failure": domain.E("internal", "storage failure"),
		"runtime authority":      invocationError("AUTH_REVOKED", "revoked authority"),
		"missing storage":        pgx.ErrNoRows,
		"SQL permission":         &pgconn.PgError{Code: "42501", Message: "permission denied"},
		"SQL connection":         &pgconn.PgError{Code: "08006", Message: "connection failure"},
		"SQL read only lock":     &pgconn.PgError{Code: "25006", Message: "read only transaction"},
		"transport timeout":      context.DeadlineExceeded,
		"unclassified error":     errors.New("unclassified storage failure"),
	} {
		t.Run(name, func(t *testing.T) {
			if dramaCandidateReviewProofDenied(fmt.Errorf("original failure: %w", err)) {
				t.Fatal("authorization, storage or transport failure was hidden as ineligible")
			}
		})
	}
}
