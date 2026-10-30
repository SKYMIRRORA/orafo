package harness

import "net/http"

// authHTTPStatus maps fine-grained auth RuntimeError codes to HTTP status (DR-03).
// ok is false when the code is not an auth status code.
func authHTTPStatus(code string) (status int, ok bool) {
	switch code {
	case "UNAUTHORIZED", "MISSING_AUTH", "EXPIRED_CARD":
		return http.StatusUnauthorized, true
	case "NO_PERMISSION", "AUTH_REVOKED", "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED", "RUN_DIAGNOSTICS_DEVELOPER_REQUIRED":
		return http.StatusForbidden, true
	default:
		return 0, false
	}
}
