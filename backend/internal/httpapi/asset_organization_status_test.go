package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"orafo/internal/domain"
)

// These errors mean an otherwise valid, reviewed operation lost its version
// precondition. Clients must receive a conflict, with its original domain code
// and per-field details intact, rather than treating it as malformed input.
func TestAssetOrganizationConflictHTTPStatus(t *testing.T) {
	for _, code := range []string{"asset_metadata_preview_changed", "asset_metadata_undo_conflict"} {
		t.Run(code, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/api/v1/projects/test/commands", nil)
			fail(w, r, &domain.Error{Code: code, Message: "整批尚未应用", Details: []map[string]any{{"assetId": "asset-a", "field": "purpose", "reason": "later writer"}}})
			if w.Code != http.StatusConflict {
				t.Fatalf("HTTP status = %d, want 409; body=%s", w.Code, w.Body.String())
			}
			var body struct {
				Code      string           `json:"code"`
				Message   string           `json:"message"`
				Retryable bool             `json:"retryable"`
				Details   []map[string]any `json:"details"`
			}
			if e := json.Unmarshal(w.Body.Bytes(), &body); e != nil {
				t.Fatal(e)
			}
			if body.Code != code || body.Message != "整批尚未应用" || body.Retryable || len(body.Details) != 1 || body.Details[0]["field"] != "purpose" || body.Details[0]["assetId"] != "asset-a" {
				t.Fatalf("conflict identity/details were changed: %#v", body)
			}
		})
	}
}
