package harness

import (
	"net/http"
	"testing"
)

func TestAuthHTTPStatusDR03Map(t *testing.T) {
	cases := []struct {
		code string
		want int
		ok   bool
	}{
		{"MISSING_AUTH", http.StatusUnauthorized, true},
		{"EXPIRED_CARD", http.StatusUnauthorized, true},
		{"UNAUTHORIZED", http.StatusUnauthorized, true},
		{"NO_PERMISSION", http.StatusForbidden, true},
		{"AUTH_REVOKED", http.StatusForbidden, true},
		{"DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED", http.StatusForbidden, true},
		{"RUN_DIAGNOSTICS_DEVELOPER_REQUIRED", http.StatusForbidden, true},
		{"NOT_FOUND", 0, false},
		{"REVISION_CONFLICT", 0, false},
	}
	for _, tc := range cases {
		got, ok := authHTTPStatus(tc.code)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("%s: got status=%d ok=%v want status=%d ok=%v", tc.code, got, ok, tc.want, tc.ok)
		}
	}
}
