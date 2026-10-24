package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

const developerTestUserID = "11111111-1111-4111-8111-111111111111"

func TestDeveloperAccessAllowlistDefaultsAndCanonicalIDs(t *testing.T) {
	for _, value := range []string{"", " , ", "owner,developer,*,00000000-0000-0000-0000-000000000000"} {
		if ids := parseDeveloperUserIDs(value); len(ids) != 0 {
			t.Fatalf("invalid or empty configuration granted access: %#v", ids)
		}
	}
	ids := parseDeveloperUserIDs(" " + developerTestUserID + ",not-a-user,AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA," + developerTestUserID)
	if len(ids) != 2 || !ids[developerTestUserID] || !ids["aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"] {
		t.Fatalf("allowlist did not preserve exact canonical user IDs: %#v", ids)
	}
}

func TestDeveloperAccessSessionUsesAuthenticatedUser(t *testing.T) {
	server := &Server{developerUserIDs: parseDeveloperUserIDs(developerTestUserID)}
	for _, tc := range []struct {
		name      string
		principal data.Principal
		user      domain.Row
		bearer    bool
		want      bool
	}{
		{"owner without grant", data.Principal{UserID: domain.ID(), Role: "owner"}, nil, false, false},
		{"browser claim is not identity", data.Principal{UserID: domain.ID(), Role: "owner"}, domain.Row{"id": developerTestUserID, "developer": true, "source": "developer"}, false, false},
		{"empty principal", data.Principal{}, domain.Row{"id": developerTestUserID}, false, false},
		{"allowlisted owner", data.Principal{UserID: developerTestUserID, Role: "owner"}, nil, false, true},
		{"allowlisted editor remains editor", data.Principal{UserID: developerTestUserID, Role: "editor", WorkspaceID: domain.ID()}, nil, false, true},
		{"allowlisted user in another workspace", data.Principal{UserID: developerTestUserID, Role: "viewer", WorkspaceID: domain.ID()}, nil, false, true},
		{"read bearer cannot use developer center", data.Principal{UserID: developerTestUserID, Role: "owner", TokenScope: "read"}, nil, true, false},
		{"write bearer cannot use developer center", data.Principal{UserID: developerTestUserID, Role: "owner", TokenScope: "write"}, nil, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := data.Session{Principal: tc.principal, Role: tc.principal.Role, User: tc.user, Developer: !tc.want}
			projected := server.projectSession(original, tc.bearer)
			if projected.Developer != tc.want || projected.Principal != original.Principal || projected.Role != original.Role {
				t.Fatalf("unexpected projected session: %+v", projected)
			}
			body, err := json.Marshal(projected)
			if err != nil {
				t.Fatal(err)
			}
			var public map[string]any
			if err = json.Unmarshal(body, &public); err != nil || public["developer"] != tc.want {
				t.Fatalf("developer flag missing from public session: %s, %v", body, err)
			}
		})
	}
	if (&Server{}).projectSession(data.Session{Principal: data.Principal{UserID: developerTestUserID}, Developer: true}, false).Developer {
		t.Fatal("unconfigured server retained a stale developer grant")
	}
}

func TestDeveloperAccessCouncilHTTPBoundary(t *testing.T) {
	server := &Server{developerUserIDs: parseDeveloperUserIDs(developerTestUserID)}
	paths := []string{
		"/api/v1/council", "/api/v1/council/", "/api/v1/council/config",
		"/api/v1/council/signals", "/api/v1/council/reports", "/api/v1/council/reports/report-id",
		"/api/v1/council/reports/report-id/actions/action-id", "/api/v1/council/reports/report-id/repair",
		"/api/v1/council/future-subroute", "/api/v1/%63ouncil?developer=true",
		"/api/v1/developer/creative-team", "/api/v1/developer/creative-team/catalog",
		"/api/v1/developer/creative-team/documents/definition/episode_writer/actions",
		"/api/v1/developer/creative-team/traces", "/api/v1/developer/creative-team/evaluations",
	}
	for _, path := range paths {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete} {
			for _, developer := range []bool{false, true} {
				t.Run(method+" "+path+map[bool]string{false: " ordinary-owner", true: " developer"}[developer], func(t *testing.T) {
					id := domain.ID()
					if developer {
						id = developerTestUserID
					}
					ss := server.projectSession(data.Session{Principal: data.Principal{UserID: id, Role: "owner"}}, false)
					req := httptest.NewRequest(method, path, nil)
					req.Header.Set("X-Developer", "true")
					req = req.WithContext(context.WithValue(req.Context(), sessionKey, ss))
					rec := httptest.NewRecorder()
					called := false
					server.developerOnlyRoutes(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
						called = true
						w.WriteHeader(http.StatusNoContent)
					})).ServeHTTP(rec, req)
					if developer {
						if !called || rec.Code != http.StatusNoContent {
							t.Fatalf("allowlisted browser blocked: %d %s", rec.Code, rec.Body.String())
						}
					} else if called || rec.Code != http.StatusForbidden || rec.Header().Get("Cache-Control") != "no-store" {
						t.Fatalf("ordinary owner reached developer handler: %d %s", rec.Code, rec.Body.String())
					}
				})
			}
		}
	}
	for _, bearer := range []bool{false, true} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/council", nil)
		if bearer {
			ss := server.projectSession(data.Session{Principal: data.Principal{UserID: developerTestUserID, TokenScope: "write"}}, true)
			req = req.WithContext(context.WithValue(req.Context(), sessionKey, ss))
		}
		rec := httptest.NewRecorder()
		server.developerOnlyRoutes(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("missing session or bearer reached council handler")
		})).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
}

func TestDeveloperAccessDoesNotRestrictCreatorAPIs(t *testing.T) {
	server := &Server{}
	for _, path := range []string{
		"/api/v1/auth/session", "/api/v1/projects", "/api/v1/runtime/runs/run-id", "/api/v1/uploads",
		"/api/v1/workspace/audit", "/health/live", "/health/ready", "/health/version", "/api/v1/council-other",
	} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			server.developerOnlyRoutes(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusNoContent {
				t.Fatalf("creator API was restricted: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
