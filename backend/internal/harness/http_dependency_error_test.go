package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.temporal.io/api/serviceerror"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRuntimeDependencyFailuresNeverClaimDefiniteClientRejection(t *testing.T) {
	for name, err := range map[string]error{
		"deadline":                  context.DeadlineExceeded,
		"wrapped-cancel":            fmt.Errorf("commit outcome: %w", context.Canceled),
		"commit-closed":             pgx.ErrTxClosed,
		"connection-closed":         pgconn.ErrConnClosed,
		"wrapped-connection-closed": fmt.Errorf("commit transport: %w", pgconn.ErrConnClosed),
		"commit-rollback":           pgx.ErrTxCommitRollback,
		"commit-eof":                io.EOF,
		"partial-commit-response":   io.ErrUnexpectedEOF,
		"database":                  &pgconn.PgError{Code: "08006", Message: "SECRET_DATABASE_DETAILS"},
		"connection":                &net.OpError{Op: "write", Net: "tcp", Err: errors.New("SECRET_CONNECTION_DETAILS")},
		"workflow-unavailable":      status.Error(codes.Unavailable, "SECRET_WORKFLOW_DETAILS"),
		"workflow-deadline":         status.Error(codes.DeadlineExceeded, "SECRET_WORKFLOW_DETAILS"),
		"temporal-unavailable":      serviceerror.NewUnavailable("SECRET_TEMPORAL_DETAILS"),
		"temporal-deadline":         serviceerror.NewDeadlineExceeded("SECRET_TEMPORAL_DETAILS"),
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeError(w, err)
			var body struct {
				Error struct{ Code, Message string }
			}
			if e := json.Unmarshal(w.Body.Bytes(), &body); e != nil {
				t.Fatal(e)
			}
			if w.Code != 503 || body.Error.Code != "RUNTIME_UNAVAILABLE" {
				t.Fatalf("uncertain dependency failure became %d %s", w.Code, w.Body.String())
			}
			if body.Error.Message == err.Error() || body.Error.Message == "" {
				t.Fatal("raw dependency details escaped", body.Error.Message)
			}
		})
	}
}

func TestRuntimeDependencyMappingPreservesExistingBusinessRefusals(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{&RuntimeError{"INVALID_JSON", "invalid input"}, 400, "INVALID_JSON"},
		{&RuntimeError{"IDEMPOTENCY_CONFLICT", "original body differs"}, 409, "IDEMPOTENCY_CONFLICT"},
		{&RuntimeError{"AUTH_REVOKED", "access removed"}, 403, "AUTH_REVOKED"},
		{&RuntimeError{"UNAUTHORIZED", "session required"}, 401, "UNAUTHORIZED"},
		{pgx.ErrNoRows, 404, "NOT_FOUND"},
		{errors.New("legacy untyped input validation"), 400, "RUNTIME_ERROR"},
	} {
		w := httptest.NewRecorder()
		writeError(w, tc.err)
		var body struct {
			Error struct{ Code, Message string }
		}
		if e := json.Unmarshal(w.Body.Bytes(), &body); e != nil {
			t.Fatal(e)
		}
		if w.Code != tc.status || body.Error.Code != tc.code {
			t.Fatalf("business contract changed: %d %s", w.Code, w.Body.String())
		}
	}
}
