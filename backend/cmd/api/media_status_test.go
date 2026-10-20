package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/httpapi"
)

// Exercise the real API error envelope: the film client only treats a typed
// not_found response as absence, so temporary read failures must stay distinct.
func TestRenderStatusReadFailureIsNotVerifiedAbsence(t *testing.T) {
	for _, c := range []struct {
		name   string
		cause  error
		status int
		code   string
	}{
		{"empty", pgx.ErrNoRows, 404, "not_found"},
		{"wrapped-empty", fmt.Errorf("lookup: %w", pgx.ErrNoRows), 404, "not_found"},
		{"timeout", context.DeadlineExceeded, 503, "render_plan_unavailable"},
		{"cancelled", context.Canceled, 503, "render_plan_unavailable"},
		{"connection", errors.New("synthetic-private-connection-detail"), 503, "render_plan_unavailable"},
		{"postgres", &pgconn.PgError{Code: "08006", Message: "synthetic-private-database-detail"}, 503, "render_plan_unavailable"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/api/v1/projects/project/render/original-id", nil)
			httpapi.Fail(w, r, renderStatusQueryError(c.cause))
			var body struct {
				Code      string `json:"code"`
				Message   string `json:"message"`
				Retryable bool   `json:"retryable"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != c.status || body.Code != c.code {
				t.Fatal(w.Code, w.Body.String(), err)
			}
			if strings.Contains(w.Body.String(), "synthetic-private") {
				t.Fatal("database diagnostic leaked into public response")
			}
			if c.status == 404 && body.Retryable {
				t.Fatal("empty lookup changed the existing not_found envelope")
			}
		})
	}
}
