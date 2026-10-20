package httpapi

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestDeliveryReceiptHTTPReadsForViewerWithoutExecuting(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "receipt-owner", "password": "local-test-password"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(ss, "csrfToken")
	user := domain.String(domain.DecodeRow(ss["user"]), "id")
	workspace := domain.String(domain.DecodeRow(ss["workspace"]), "id")
	pr := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "receipt-http", "kind": "blank"}, cookie, csrf), 201)
	project, branch := domain.String(pr, "id"), domain.String(pr, "branchId")
	snap := asRow(t, request(api, "GET", "/api/v1/projects/"+project, nil, cookie, ""), 200)
	brief := domain.DecodeRow(snap["brief"])
	payload, _ := json.Marshal(domain.Row{"id": domain.ID(), "briefId": brief["id"], "bindings": []domain.DeliveryBinding{}})
	c := domain.Command{CommandID: domain.ID(), Type: "delivery.saveDraft", SchemaVersion: 1, WorkspaceID: workspace, ProjectID: project, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: user}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{domain.String(brief, "id"): 1}, Payload: payload, CorrelationID: domain.ID()}
	cp := "/api/v1/projects/" + project + "/commands"
	posted := asRow(t, request(api, "POST", cp, c, cookie, csrf), 200)
	if _, e := store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, workspace, user); e != nil {
		t.Fatal(e)
	}
	path := "/api/v1/projects/" + project + "/delivery/commands/"
	var before, after int
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, project).Scan(&before)
	known := asRow(t, request(api, "GET", path+c.CommandID+"?branchId="+branch, nil, cookie, ""), 200)
	if known["commandId"] != c.CommandID || known["actorId"] != user || known["type"] != c.Type {
		t.Fatal("receipt identity differs")
	}
	canonical, _ := json.Marshal(c)
	if known["state"] != "accepted" || known["canonicalRequest"] != string(canonical) || known["requestHash"] != data.Hash(string(canonical)) || domain.String(domain.DecodeRow(known["request"]), "correlationId") != c.CorrelationID {
		t.Fatal("receipt did not preserve complete original request")
	}
	// JSONB normalizes payload order/spacing; the exact original bytes live in a
	// separate text field and must never be reconstructed from current state.
	if _, e := store.Pool.Exec(ctx, `UPDATE commands SET delivery_request_json=NULL WHERE id=$1`, c.CommandID); e != nil {
		t.Fatal(e)
	}
	legacy := asRow(t, request(api, "GET", path+c.CommandID+"?branchId="+branch, nil, cookie, ""), 200)
	if legacy["state"] != "legacy_unverifiable" || legacy["request"] != nil || legacy["canonicalRequest"] != nil || legacy["commandId"] != c.CommandID {
		t.Fatal("legacy thin receipt claimed complete semantic verification")
	}
	// Optional evidence contains only synthetic command/result data, never the
	// setup response, credentials, session cookie or CSRF token.
	if dir := os.Getenv("ORAFO_DELIVERY_WIRE_DIR"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, v := range map[string]any{"save-draft.request.json": c, "save-draft.post-result.json": posted, "save-draft.accepted-get.json": known, "save-draft.legacy-get.json": legacy} {
			b, e := json.MarshalIndent(v, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, name), append(b, '\n'), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE commands SET delivery_request_json=$2 WHERE id=$1`, c.CommandID, string(canonical)); e != nil {
		t.Fatal(e)
	}
	altered := c
	altered.CorrelationID = domain.ID()
	bad, _ := json.Marshal(altered)
	if _, e := store.Pool.Exec(ctx, `UPDATE commands SET delivery_request_json=$2 WHERE id=$1`, c.CommandID, string(bad)); e != nil {
		t.Fatal(e)
	}
	corrupt := request(api, "GET", path+c.CommandID+"?branchId="+branch, nil, cookie, "")
	if corrupt.Code != 503 {
		t.Fatalf("corrupt original should retain unknown, HTTP %d", corrupt.Code)
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE commands SET delivery_request_json=$2 WHERE id=$1`, c.CommandID, string(canonical)); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", path+domain.ID()+"?branchId="+branch, nil, cookie, ""), 404)
	asRow(t, request(api, "GET", path+c.CommandID+"?branchId="+domain.ID(), nil, cookie, ""), 404)
	asRow(t, request(api, "POST", cp, c, cookie, csrf), 403)
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, project).Scan(&after)
	if before != after {
		t.Fatal("receipt read executed command")
	}
	store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, workspace, user)
	revoked := request(api, "GET", path+c.CommandID+"?branchId="+branch, nil, cookie, "")
	if revoked.Code != 401 && revoked.Code != 403 && revoked.Code != 404 {
		t.Fatalf("disabled member read receipt: %d", revoked.Code)
	}
	t.Logf("viewer receipt200 and missing404 are read-only; POST403 retained; disabled membership denied HTTP%d", revoked.Code)
}
