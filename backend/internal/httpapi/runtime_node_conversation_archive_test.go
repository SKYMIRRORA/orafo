package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func TestRuntimeNodeConversationArchiveCookieCSRFAndOriginalMetadata(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	ss, err := store.Setup(ctx, "archive-http-owner", "archive-http-test-password")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	project, err := store.CreateProject(ctx, ss.Principal, "archive HTTP", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	target := uuid.NewString()
	raw, _ := json.Marshal(domain.Row{"id": target, "type": "note", "title": "PRIVATE_TITLE", "content": "PRIVATE_BODY"})
	_, err = store.Execute(ctx, ss.Principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: ss.Principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: ss.Principal.UserID}, Payload: raw})
	if err != nil {
		t.Fatal(err)
	}
	svc := harness.NewService(store.Pool, nil, nil)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "login required")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	svc.SetProjectAccess(func(ctx context.Context, ws, actor, project string) error {
		return store.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	})
	api.Runtime = svc.Handler()
	root := "/api/v1/runtime/node-conversations"
	topic := asRow(t, request(api, "POST", root, harness.CreateNodeConversationRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target}, cookie, ss.CSRFToken), 201)
	c := domain.DecodeRow(topic["conversation"])
	thread := domain.String(c, "id")
	input := harness.NodeConversationArchiveRequest{OperationID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, ExpectedMetadataRevision: "1", Archived: true}
	path := root + "/" + thread + "/archive-operations"
	asRow(t, request(api, "POST", path, input, nil, ""), 401)
	asRow(t, request(api, "POST", path, input, cookie, ""), 403)
	asRow(t, request(api, "POST", path, input, cookie, "incorrect-CSRF"), 403)
	// An invalid bearer takes the outer authentication path and remains rejected,
	// even alongside a valid cookie (the harness independently rejects any bearer).
	r := httptest.NewRequest("GET", path+"/"+input.OperationID, nil)
	r.AddCookie(cookie)
	r.Header.Set("Authorization", "Bearer fixture")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal(w.Code, w.Body.String())
	}
	posted := request(api, "POST", path, input, cookie, ss.CSRFToken)
	receipt := asRow(t, posted, 200)
	if receipt["state"] != "applied" || receipt["metadataRevision"] != "2" || !strings.Contains(posted.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(receipt, posted.Header())
	}
	asRow(t, request(api, "GET", path+"/"+input.OperationID, nil, nil, ""), 401)
	// Discard the original successful response, then query only its original ID.
	query := request(api, "GET", path+"/"+input.OperationID, nil, cookie, "")
	again := asRow(t, query, 200)
	if !reflect.DeepEqual(receipt, again) || len(again) != 10 || strings.Contains(query.Body.String(), "PRIVATE_") {
		t.Fatal(query.Body.String())
	}
	other, err := store.Register(ctx, "archive-http-other", "archive-http-test-password")
	if err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "GET", path+"/"+input.OperationID, nil, &http.Cookie{Name: "orafo_session", Value: other.Token}, ""), 404)
	var before, after string
	digest := `SELECT md5(COALESCE(jsonb_agg(to_jsonb(x) ORDER BY x.id)::text,'')) FROM node_conversations x`
	if err = store.Pool.QueryRow(ctx, digest).Scan(&before); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "GET", path+"/"+input.OperationID, nil, cookie, ""), 200)
	if err = store.Pool.QueryRow(ctx, digest).Scan(&after); err != nil || before != after {
		t.Fatal(before, after, err)
	}
	// Current membership is rechecked before the runtime handler; pre-revoked sessions are 401.
	if _, err = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "GET", path+"/"+input.OperationID, nil, cookie, ""), 401)
	var counts [4]int
	for i, table := range []string{"runtime_runs", "runtime_attempts", "billing_holds", "provider_usage"} {
		if err = store.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&counts[i]); err != nil {
			t.Fatal(err)
		}
	}
	if counts != [4]int{} {
		t.Fatal("metadata protocol dispatched runtime or charges", counts)
	}
	t.Log("real cookie/CSRF; original metadata only; current membership revoked; zero Run/attempt/hold/provider_usage; GET may renew the existing auth session")
}

func TestRuntimeNodeConversationArchiveOpenAPIExactMetadata(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerRuntimeNodeConversationOpenAPI(paths, schemas)
	for name, value := range map[string]any{"RuntimeNodeConversationArchiveRequest": harness.NodeConversationArchiveRequest{}, "RuntimeNodeConversationArchiveReceipt": harness.NodeConversationArchiveReceipt{}} {
		assertSupplementalJSONFields(t, name, schemas[name].(domain.Row), reflect.TypeOf(value))
	}
	for _, path := range []string{"/runtime/node-conversations/{threadID}/archive-operations", "/runtime/node-conversations/{threadID}/archive-operations/{operationID}"} {
		for _, raw := range paths[path].(domain.Row) {
			op := raw.(domain.Row)
			security := op["security"].([]domain.Row)
			if len(security) != 1 || security[0]["sessionCookie"] == nil || len(security[0]) != 1 || op["responses"].(domain.Row)["503"] == nil {
				t.Fatal(path, op)
			}
		}
	}
	fields := schemas["RuntimeNodeConversationArchiveReceipt"].(domain.Row)["properties"].(domain.Row)
	if len(fields) != 10 {
		t.Fatal(fields)
	}
	for _, key := range []string{"title", "instruction", "prompt", "draft", "run", "result", "messages"} {
		if fields[key] != nil {
			t.Fatal(key)
		}
	}
}
