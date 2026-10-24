package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestCreativeTeamAdministrationRejectsMissingDeveloperOrBearerBeforeStore(t *testing.T) {
	s := &Server{}
	r := chi.NewRouter()
	s.registerCreativeTeamAdministration(r)
	for _, path := range []string{"/catalog", "/documents?kind=definition&key=episode_writer", "/commands/" + domain.ID(), "/documents", "/documents/definition/episode_writer/actions", "/preview"} {
		method := "GET"
		if path == "/documents" || strings.HasSuffix(path, "/actions") || path == "/preview" {
			method = "POST"
		}
		for _, ss := range []data.Session{{}, {Principal: data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), Role: "owner"}}, {Principal: data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), TokenScope: "write"}, Developer: true}} {
			req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
			req = req.WithContext(context.WithValue(req.Context(), sessionKey, ss))
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("exposed maintenance: %s %d %s", path, rec.Code, rec.Body.String())
			}
		}
	}
}
func TestCreativeTeamAdministrationStrictDecodeRejectsDuplicateUnknownAndQuery(t *testing.T) {
	for _, body := range []string{`{"commandId":"a","commandId":"b"}`, `{"commandId":"a","url":"https://provider.invalid"}`, `{} {}`, `null`} {
		req := httptest.NewRequest("POST", "/documents", strings.NewReader(body))
		rec := httptest.NewRecorder()
		var in creativeteam.SaveInput
		err := decodeCreativeTeam(rec, req, &in)
		if err == nil {
			t.Fatal("accepted", body)
		}
	}
	for _, query := range []string{"?kind=definition&kind=recipe", "?unknown=true", "?key=%zz"} {
		req := httptest.NewRequest("GET", "/documents"+query, nil)
		if _, err := creativeTeamQuery(req, "kind", "key"); err == nil {
			t.Fatal("query accepted", query)
		}
	}
}
