package httpapi

import (
	"net/http"
	"orafo/internal/domain"
	"testing"
	"time"
)

func TestWorkspaceCompletionHTTP(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "workspace-owner", "workspace-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	p := ss.Principal
	csrf := ss.CSRFToken
	for _, path := range []string{"/support/contact", "/billing/orders", "/billing/change-schedule", "/uploads/history"} {
		asRow(t, request(api, "GET", "/api/v1"+path, nil, nil, ""), 401)
	}
	channels := domain.Row{"email": "support@example.test", "businessEmail": "business@example.test", "revision": 0}
	asRow(t, request(api, "PATCH", "/api/v1/support/contact", channels, cookie, ""), 403)
	saved := asRow(t, request(api, "PATCH", "/api/v1/support/contact", channels, cookie, csrf), 200)
	if domain.Number(saved, "revision") != 1 {
		t.Fatal(saved)
	}
	asRow(t, request(api, "PATCH", "/api/v1/support/contact", channels, cookie, csrf), 409)
	body := domain.Row{"requestId": domain.ID(), "category": "bug", "title": "原反馈", "body": "原正文"}
	receipt := asRow(t, request(api, "POST", "/api/v1/support/feedback", body, cookie, csrf), 201)
	feedback := domain.String(domain.DecodeRow(receipt["item"]), "id")
	processing := domain.Row{"operationId": domain.ID(), "feedbackId": feedback, "expectedRevision": 0, "state": "needs_information", "reply": "请补充原文件名与复现步骤"}
	asRow(t, request(api, "POST", "/api/v1/support/feedback/processing", processing, cookie, ""), 403)
	asRow(t, request(api, "POST", "/api/v1/support/feedback/processing", processing, cookie, csrf), 200)
	asRow(t, request(api, "GET", "/api/v1/support/feedback/processing/"+domain.String(processing, "operationId"), nil, cookie, ""), 200)
	followup := domain.Row{"operationId": domain.ID(), "feedbackId": feedback, "body": "原文件：story.txt。第二步发生。"}
	asRow(t, request(api, "POST", "/api/v1/support/feedback/"+feedback+"/followups", followup, cookie, csrf), 200)
	thread := asRow(t, request(api, "GET", "/api/v1/support/feedback/"+feedback+"/followups?operationId="+domain.String(followup, "operationId"), nil, cookie, ""), 200)
	if len(thread["items"].([]any)) != 1 {
		t.Fatal(thread)
	}
	project, e := store.CreateProject(t.Context(), p, "传输原工程", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	branch := domain.ID()
	if _, e = store.Pool.Exec(t.Context(), `INSERT INTO branches(id,project_id,workspace_id,name,board_id,timeline_id) SELECT $1,$2,$3,'旧方案',board_id,timeline_id FROM branches WHERE id=$4`, branch, project.ID, p.WorkspaceID, project.BranchID); e != nil {
		t.Fatal(e)
	}
	_, e = store.Pool.Exec(t.Context(), `INSERT INTO upload_sessions(id,workspace_id,user_id,project_id,branch_id,name,kind,mime_type,size,sha256,chunk_size,expires_at,created_at) SELECT gen_random_uuid(),$1,$2,$3,$4,'原件-'||n||'.txt','text','text/plain',1,repeat('a',64),8388608,now()+interval '1 day',now()-n*interval '1 minute' FROM generate_series(1,51)n`, p.WorkspaceID, p.UserID, project.ID, branch)
	if e != nil {
		t.Fatal(e)
	}
	history := asRow(t, request(api, "GET", "/api/v1/uploads/history?scope=all", nil, cookie, ""), 200)
	if len(history["items"].([]any)) != 50 || domain.String(history, "nextCursor") == "" {
		t.Fatal(history)
	}
	next := asRow(t, request(api, "GET", "/api/v1/uploads/history?scope=all&before="+domain.String(history, "nextCursor"), nil, cookie, ""), 200)
	if len(next["items"].([]any)) != 1 {
		t.Fatal(next)
	}
	if _, e = store.Pool.Exec(t.Context(), `UPDATE projects SET status='archived' WHERE id=$1`, project.ID); e != nil {
		t.Fatal(e)
	}
	archived := asRow(t, request(api, "GET", "/api/v1/uploads/history?scope=archived&q=原件-51", nil, cookie, ""), 200)
	if len(archived["items"].([]any)) != 1 {
		t.Fatal("archived old branch history", archived)
	}
	end := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Microsecond)
	if _, e = store.Pool.Exec(t.Context(), `INSERT INTO billing_subscriptions(workspace_id,tier,cycle,monthly_credits,starts_at,ends_at) VALUES($1,'chenghuai','month',100000,now(),$2)`, p.WorkspaceID, end); e != nil {
		t.Fatal(e)
	}
	plan := domain.Row{"expectedSubscriptionEndsAt": end.Format(time.RFC3339Nano), "targetTier": "yufeng", "targetCycle": "year", "revision": 0}
	asRow(t, request(api, "POST", "/api/v1/billing/change-schedule", plan, cookie, csrf), 200)
	asRow(t, request(api, "GET", "/api/v1/billing/change-schedule", nil, cookie, ""), 200)
	asRow(t, request(api, "POST", "/api/v1/billing/change-schedule/cancel", domain.Row{"revision": 1}, cookie, csrf), 200)
	var orders int
	if e = store.Pool.QueryRow(t.Context(), `SELECT count(*) FROM billing_orders WHERE workspace_id=$1`, p.WorkspaceID).Scan(&orders); e != nil || orders != 0 {
		t.Fatal("schedule created order", orders, e)
	}
	if _, e = store.Pool.Exec(t.Context(), `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "PATCH", "/api/v1/support/contact", domain.Row{"email": "x@example.test", "businessEmail": "", "revision": 1}, cookie, csrf), 403)
	asRow(t, request(api, "GET", "/api/v1/support/feedback/manage", nil, cookie, ""), 403)
}

func TestWorkspaceCompletionMessageRecoveryHTTP(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "message-owner", "message-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	requestID := domain.ID()
	original := asRow(t, request(api, "POST", "/api/v1/messages", domain.Row{"clientRequestId": requestID, "kind": "notice", "title": "Original draft", "summary": "Original summary", "body": "Original body", "publish": false}, cookie, ss.CSRFToken), 201)
	id := domain.String(original, "id")
	if !domain.ValidID(id) {
		t.Fatal(original)
	}
	for _, path := range []string{"/api/v1/messages/requests/" + requestID, "/api/v1/messages/" + id + "/recovery"} {
		asRow(t, request(api, "GET", path, nil, nil, ""), 401)
		recovered := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
		if domain.String(recovered, "id") != id || domain.String(recovered, "status") != "draft" {
			t.Fatal(recovered)
		}
	}
	asRow(t, request(api, "GET", "/api/v1/messages/requests/"+domain.ID(), nil, cookie, ""), 404)
}

func TestWorkspaceCompletionAssetStatusBatchHTTP(t *testing.T) {
	api, s := testAPI(t)
	ss, e := s.Setup(t.Context(), "batch-owner", "batch-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	p := ss.Principal
	project, e := s.CreateProject(t.Context(), p, "Batch originals", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	if _, e = s.Pool.Exec(t.Context(), `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'Original','image/png',32,repeat('a',64),'original-key')`, id, p.WorkspaceID, project.ID); e != nil {
		t.Fatal(e)
	}
	path := "/api/v1/assets/trash/status?ids=" + id
	asRow(t, request(api, "GET", path, nil, nil, ""), 401)
	out := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
	states := out["states"].([]any)
	if len(states) != 1 || domain.DecodeRow(states[0])["trashed"] != false || domain.String(out, "workspaceId") != p.WorkspaceID {
		t.Fatal(out)
	}
	asRow(t, request(api, "GET", path+","+id, nil, cookie, ""), 400)
	asRow(t, request(api, "GET", path+","+domain.ID(), nil, cookie, ""), 404)
	if _, e = s.Pool.Exec(t.Context(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	status := request(api, "GET", path, nil, cookie, "").Code
	if status != 401 && status != 403 && status != 404 {
		t.Fatalf("revoked membership could read %d", status)
	}
}
