package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"orafo/internal/domain"
)

func TestKnowledgePermissionUnavailableHTTPStatus(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/retrieve", nil)
	fail(w, r, domain.E("knowledge_permission_unavailable", "matched entries lack current model_input permission; body not returned and not fake-sent"))
	if w.Code != http.StatusForbidden {
		t.Fatalf("HTTP status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "knowledge_permission_unavailable" {
		t.Fatalf("code=%q", body.Code)
	}
}

func TestKnowledgeRetrieveInvalidArgumentStaysBadRequest(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/retrieve", nil)
	fail(w, r, domain.E("invalid_argument", "retrieve query must not be empty"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("HTTP status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
}

func TestKnowledgeUnavailableStaysBadRequest(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/retrieve", nil)
	fail(w, r, domain.E("knowledge_unavailable", "matched allowed entries failed chunk/index build; no fake hits"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("HTTP status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
}

func TestKnowledgeNotImplementedHTTPStatus(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/upload", nil)
	fail(w, r, domain.E("not_implemented", "dedicated knowledge document upload is not implemented"))
	if w.Code != http.StatusNotFound {
		t.Fatalf("HTTP status = %d, want 404; body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "not_implemented" {
		t.Fatalf("code=%q", body.Code)
	}
}
