package harness

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Other professional roles still fail at the fresh developer gate before
// touching repository state. A project owner and an old client pin do not grant
// access to professional sources, preview creation or original preview recovery.
func TestProfessionalContextHTTPRequiresCurrentDeveloperBeforeStorage(t *testing.T) {
	const scope = "projectId=11111111-1111-4111-8111-111111111111&branchId=22222222-2222-4222-8222-222222222222&targetObjectId=33333333-3333-4333-8333-333333333333&taskType=professional.colorist"
	const body = `{"id":"44444444-4444-4444-8444-444444444444","projectId":"11111111-1111-4111-8111-111111111111","branchId":"22222222-2222-4222-8222-222222222222","targetObjectId":"33333333-3333-4333-8333-333333333333","taskType":"professional.colorist","goal":"本轮固定要求"}`
	cases := []struct {
		name, method, query, body string
		handler                   func(*Service, http.ResponseWriter, *http.Request)
	}{
		{"knowledge-sources", "GET", scope + "&query=", "", (*Service).dramaKnowledgeSourcesHTTP},
		{"knowledge-preview", "POST", "", strings.TrimSuffix(body, "}") + `,"entries":[]}`, (*Service).dramaKnowledgePreviewHTTP},
		{"knowledge-preview-recovery", "GET", scope + "&queryDigest=" + strings.Repeat("a", 64), "", (*Service).dramaKnowledgePreviewGetHTTP},
		{"memory-preview", "POST", "", body, (*Service).dramaMemoryPreviewHTTP},
		{"memory-preview-recovery", "GET", scope + "&queryDigest=" + strings.Repeat("a", 64), "", (*Service).dramaMemoryPreviewGetHTTP},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := NewService(nil, nil, nil)
			for _, configured := range []bool{false, true} {
				calls := 0
				if configured {
					service.SetDramaDeveloperAuthorize(func(*http.Request) error {
						calls++
						return invocationError("AUTH_REVOKED", "当前开发者授权已失效")
					})
				}
				r := httptest.NewRequest(tc.method, "/?"+tc.query, strings.NewReader(tc.body))
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				tc.handler(service, w, r)
				if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED") || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("fresh developer gate: status=%d body=%s headers=%v", w.Code, w.Body.String(), w.Header())
				}
				if configured && calls != 1 {
					t.Fatalf("expected one current authorization, got %d", calls)
				}
			}
		})
	}
}
