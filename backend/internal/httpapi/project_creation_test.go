package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func creationRequest(api *Server, ss data.Session, method, path, key string, raw []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	r.AddCookie(&http.Cookie{Name: "orafo_session", Value: ss.Token})
	r.Header.Set("X-CSRF-Token", ss.CSRFToken)
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	return w
}

type lostCreationResponse struct {
	header http.Header
	status int
}

func (w *lostCreationResponse) Header() http.Header    { return w.header }
func (w *lostCreationResponse) WriteHeader(status int) { w.status = status }
func (w *lostCreationResponse) Write(b []byte) (int, error) {
	return 0, errors.New("test transport discarded successful response")
}

func TestProjectCreationHTTPRecoverLostResponseAndImmutableReceipt(t *testing.T) {
	api, s := testAPI(t)
	ctx := context.Background()
	ss, e := s.Setup(ctx, "creator", "project-create-test-password")
	if e != nil {
		t.Fatal(e)
	}
	op := domain.ID()
	body, _ := json.Marshal(domain.Row{"name": "  需要恢复  ", "kind": "audio", "description": "真实说明", "actorId": ss.Principal.UserID, "workspaceId": ss.Principal.WorkspaceID})
	r := httptest.NewRequest("POST", "/api/v1/projects", bytes.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "orafo_session", Value: ss.Token})
	r.Header.Set("X-CSRF-Token", ss.CSRFToken)
	r.Header.Set("Idempotency-Key", op)
	lost := &lostCreationResponse{header: http.Header{}}
	api.ServeHTTP(lost, r)
	if lost.status != 201 {
		t.Fatal("commit didn't complete before response loss", lost.status)
	}
	get := func() *httptest.ResponseRecorder {
		return creationRequest(api, ss, "GET", "/api/v1/project-creation-requests/"+op, "", nil)
	}
	w := get()
	receipt := asRow(t, w, 200)
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("receipt cached")
	}
	if receipt["operationId"] != op || receipt["actorId"] != ss.Principal.UserID || receipt["workspaceId"] != ss.Principal.WorkspaceID || receipt["type"] != "project.create" || len(receipt) != 9 {
		t.Fatal(receipt)
	}
	original := domain.DecodeRow(receipt["project"])
	if original["name"] != "需要恢复" || original["revision"] != float64(1) {
		t.Fatal(original)
	}
	replay := asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", op, body), 201)
	if !reflect.DeepEqual(replay, original) {
		t.Fatal("retry changed original", replay, original)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE projects SET name='later',status='archived',revision=2 WHERE id=$1`, receipt["projectId"]); e != nil {
		t.Fatal(e)
	}
	if got := asRow(t, get(), 200); !reflect.DeepEqual(got, receipt) {
		t.Fatal("GET now returned current project")
	}
	if got := asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", op, body), 201); !reflect.DeepEqual(got, original) {
		t.Fatal("POST replay returned current project")
	}
	var n int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM projects`).Scan(&n); e != nil || n != 1 {
		t.Fatal("duplicate projects", n, e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, get(), 200)
	asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", op, body), 403)
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, get(), 401)
}

func TestProjectCreationHTTPInputScopeAndAuthorization(t *testing.T) {
	api, s := testAPI(t)
	ctx := context.Background()
	ss, e := s.Setup(ctx, "creator", "project-create-test-password")
	if e != nil {
		t.Fatal(e)
	}
	valid := []byte(`{"name":"工程","kind":"blank","description":""}`)
	for name, raw := range map[string][]byte{
		"invalid UTF8": append([]byte(`{"name":"`), append([]byte{0xff}, []byte(`","kind":"blank"}`)...)...),
		"NUL":          []byte(`{"name":"bad\u0000","kind":"blank"}`), "unknown": []byte(`{"name":"x","kind":"blank","other":true}`),
		"non-object": []byte(`null`), "null description": []byte(`{"name":"x","kind":"blank","description":null}`),
		"null scope":    []byte(`{"name":"x","kind":"blank","actorId":null,"workspaceId":null}`),
		"partial scope": []byte(`{"name":"x","kind":"blank","actorId":"` + ss.Principal.UserID + `"}`),
		"two objects":   append(append([]byte{}, valid...), valid...), "raw limit": []byte(strings.Repeat(" ", 128*1024+1) + string(valid)),
		"name byte limit":        []byte(`{"name":"` + strings.Repeat("界", 101) + `","kind":"blank"}`),
		"description byte limit": []byte(`{"name":"x","kind":"blank","description":"` + strings.Repeat("a", 16001) + `"}`),
	} {
		t.Run(name, func(t *testing.T) {
			asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", domain.ID(), raw), 400)
		})
	}
	for _, key := range []string{"a/b", strings.Repeat("x", 129), " leading"} {
		asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", key, valid), 400)
	}
	for _, ids := range []domain.Row{{"actorId": domain.ID(), "workspaceId": ss.Principal.WorkspaceID}, {"actorId": ss.Principal.UserID, "workspaceId": domain.ID()}} {
		ids["name"] = "x"
		ids["kind"] = "blank"
		raw, _ := json.Marshal(ids)
		asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", domain.ID(), raw), 403)
	}
	r := httptest.NewRequest("POST", "/api/v1/projects", bytes.NewReader(valid))
	r.AddCookie(&http.Cookie{Name: "orafo_session", Value: ss.Token})
	r.Header.Set("X-CSRF-Token", ss.CSRFToken)
	r.Header.Add("Idempotency-Key", domain.ID())
	r.Header.Add("Idempotency-Key", domain.ID())
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	asRow(t, w, 400)
	if e := s.GrantTier(ctx, ss.Principal.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	for _, scope := range []string{"read", "write"} {
		token, e := s.IssueToken(ctx, ss.Principal, "token", scope)
		if e != nil {
			t.Fatal(e)
		}
		r = httptest.NewRequest("POST", "/api/v1/projects", bytes.NewReader(valid))
		r.Header.Set("Authorization", "Bearer "+domain.String(token, "token"))
		r.Header.Set("Idempotency-Key", domain.ID())
		w = httptest.NewRecorder()
		api.ServeHTTP(w, r)
		want := 201
		if scope == "read" {
			want = 403
		}
		asRow(t, w, want)
	}
	asRow(t, creationRequest(api, ss, "GET", "/api/v1/project-creation-requests/"+domain.ID(), "", nil), 404)
	asRow(t, creationRequest(api, ss, "GET", "/api/v1/project-creation-requests/"+domain.ID()+"?workspaceId="+ss.Principal.WorkspaceID, "", nil), 400)
	// Old clients remain accepted when no identity fields or key are supplied.
	asRow(t, creationRequest(api, ss, "POST", "/api/v1/projects", "", valid), 201)
	var n int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM projects`).Scan(&n); e != nil || n != 2 {
		t.Fatal("invalid request wrote", n, e)
	}
}

func TestProjectCreationOpenAPIContract(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	paths := doc["paths"].(domain.Row)
	receipt := schemas["ProjectCreationReceipt"].(domain.Row)
	if receipt["additionalProperties"] != false || len(receipt["required"].([]string)) != 9 {
		t.Fatal(receipt)
	}
	props := receipt["properties"].(domain.Row)
	if props["schemaVersion"].(domain.Row)["const"] != 1 || props["type"].(domain.Row)["const"] != "project.create" {
		t.Fatal(props)
	}
	if _, ok := paths["/project-creation-requests/{operationId}"].(domain.Row)["get"]; !ok {
		t.Fatal("missing receipt route")
	}
	post := paths["/projects"].(domain.Row)["post"].(domain.Row)
	if post["parameters"].([]domain.Row)[0]["name"] != "Idempotency-Key" {
		t.Fatal(post)
	}
}
