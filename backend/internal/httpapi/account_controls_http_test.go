package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func controlsHTTPSession(t *testing.T) (*Server, *data.Store, data.Session, *http.Cookie) {
	t.Helper()
	s, store := testAPI(t)
	ss, err := store.Setup(context.Background(), "controls-owner", "controls-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	return s, store, ss, &http.Cookie{Name: "orafo_session", Value: ss.Token}
}

func controlsReadToken(t *testing.T, store *data.Store, p data.Principal) string {
	t.Helper()
	token := "controls-isolated-read-token"
	if _, err := store.Pool.Exec(context.Background(), `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,'controls fixture',$4,'read',now()+interval '1 day')`, domain.ID(), p.UserID, p.WorkspaceID, data.Hash(token)); err != nil {
		t.Fatal(err)
	}
	return token
}

func TestAccountControlsHTTPPGAuthorizationCSRFAndRecovery(t *testing.T) {
	s, store, ss, cookie := controlsHTTPSession(t)
	ctx := context.Background()
	t.Setenv("ORAFO_REDEEM_CODES", "WELCOME=1500:30")
	asRow(t, request(s, "POST", "/api/v1/billing/redemptions", domain.Row{"code": "WELCOME"}, cookie, ""), 403)
	first := asRow(t, request(s, "POST", "/api/v1/billing/redemptions", domain.Row{"code": " welcome "}, cookie, ss.CSRFToken), 200)
	if first["credits"] != float64(1500) || first["alreadyRedeemed"] != false {
		t.Fatal("redemption did not grant the configured original amount")
	}
	digest := sha256.Sum256([]byte("WELCOME"))
	path := "/api/v1/billing/redemptions/" + hex.EncodeToString(digest[:])
	t.Setenv("ORAFO_REDEEM_CODES", "")
	receipt := asRow(t, request(s, "GET", path, nil, cookie, ""), 200)
	if receipt["credits"] != first["credits"] || receipt["expiresAt"] != first["expiresAt"] || receipt["alreadyRedeemed"] != true {
		t.Fatalf("GET did not recover the original receipt: first=%v read=%v", first, receipt)
	}
	asRow(t, request(s, "POST", "/api/v1/billing/redemptions", domain.Row{"code": "WELCOME"}, cookie, ss.CSRFToken), 200)
	asRow(t, request(s, "GET", "/api/v1/billing/redemptions/"+strings.Repeat("0", 64), nil, cookie, ""), 404)
	asRow(t, request(s, "POST", "/api/v1/billing/redemptions", domain.Row{"code": "NEW-CODE"}, cookie, ss.CSRFToken), 503)
	other, err := store.Register(ctx, "controls-other", "controls-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	asRow(t, request(s, "GET", path, nil, &http.Cookie{Name: "orafo_session", Value: other.Token}, ""), 404)
	if _, err = store.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'editor')`, domain.ID(), other.Principal.UserID, ss.Principal.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	editor, err := store.LoginWorkspace(ctx, "controls-other", "controls-fixture-password", ss.Principal.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	editorCookie := &http.Cookie{Name: "orafo_session", Value: editor.Token}
	asRow(t, request(s, "GET", path, nil, editorCookie, ""), 403)
	asRow(t, request(s, "POST", "/api/v1/billing/redemptions", domain.Row{"code": "WELCOME"}, editorCookie, editor.CSRFToken), 403)
	readToken := controlsReadToken(t, store, ss.Principal)
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+readToken)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	asRow(t, w, 403)
	for _, body := range []string{`{"code":"WELCOME","extra":true}`, `{"code":"WELCOME"} {"code":"WELCOME"}`} {
		req := httptest.NewRequest("POST", "/api/v1/billing/redemptions", strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", ss.CSRFToken)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		asRow(t, w, 400)
	}
	var grants, receipts int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM billing_grants WHERE workspace_id=$1 AND source='redemption'),(SELECT count(*) FROM billing_redemptions WHERE workspace_id=$1)`, ss.Principal.WorkspaceID).Scan(&grants, &receipts); err != nil || grants != 1 || receipts != 1 {
		t.Fatal("recovery/forbidden request issued another grant", grants, receipts, err)
	}
}

func TestAccountControlsHTTPPGPreferencesCASBodyAndScope(t *testing.T) {
	s, store, ss, cookie := controlsHTTPSession(t)
	path := "/api/v1/account/preferences"
	initial := asRow(t, request(s, "GET", path, nil, cookie, ""), 200)
	if initial["revision"] != float64(0) || initial["pluginsAllDisabled"] != false {
		t.Fatal("missing-row DTO is not revision zero")
	}
	prefs := domain.Row{"appearance": "light", "watermarkShow": true, "watermarkText": "原稿", "pluginIds": []string{"service-text"}, "pluginsAllDisabled": true, "budgetEnabled": true, "budgetThreshold": 2500, "generation": "automatic"}
	body := domain.Row{"expectedRevision": 0, "preferences": prefs}
	asRow(t, request(s, "PUT", path, body, cookie, ""), 403)
	saved := asRow(t, request(s, "PUT", path, body, cookie, ss.CSRFToken), 200)
	if saved["revision"] != float64(1) || saved["pluginsAllDisabled"] != true || len(saved["pluginIds"].([]any)) != 0 {
		t.Fatal("saved DTO disagrees with normalized values")
	}
	replayed := asRow(t, request(s, "PUT", path, body, cookie, ss.CSRFToken), 200)
	if replayed["revision"] != float64(1) {
		t.Fatal("lost ACK replay incremented revision")
	}
	prefs["watermarkText"] = "另一稿"
	conflict := asRow(t, request(s, "PUT", path, body, cookie, ss.CSRFToken), 409)
	if conflict["code"] != "revision_conflict" {
		t.Fatal("stale write lost conflict identity")
	}
	current := asRow(t, request(s, "GET", path, nil, cookie, ""), 200)
	if current["revision"] != float64(1) || current["watermarkText"] != "原稿" {
		t.Fatal("conflict overwrote original row")
	}
	asRow(t, request(s, "PUT", path, domain.Row{"preferences": prefs}, cookie, ss.CSRFToken), 400)
	prefs["revision"] = 1
	asRow(t, request(s, "PUT", path, domain.Row{"expectedRevision": 1, "preferences": prefs}, cookie, ss.CSRFToken), 400)
	delete(prefs, "revision")
	other, err := store.Register(context.Background(), "controls-other", "controls-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	otherCookie := &http.Cookie{Name: "orafo_session", Value: other.Token}
	otherValue := asRow(t, request(s, "GET", path, nil, otherCookie, ""), 200)
	if otherValue["revision"] != float64(0) || otherValue["appearance"] != "dark" {
		t.Fatal("preferences crossed identities")
	}
	readToken := controlsReadToken(t, store, ss.Principal)
	req := httptest.NewRequest("PUT", path, strings.NewReader(`{"expectedRevision":1,"preferences":{"budgetThreshold":1000}}`))
	req.Header.Set("Authorization", "Bearer "+readToken)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	asRow(t, w, 403)
}

func TestAccountControlsOpenAPIRecoveryAndCAS(t *testing.T) {
	paths, schemas := domain.Row{}, domain.Row{}
	registerSupplementalAPIOpenAPI(paths, schemas)
	response := schemas["AccountPreferences"].(domain.Row)["properties"].(domain.Row)
	values := schemas["AccountPreferenceValues"].(domain.Row)["properties"].(domain.Row)
	if response["revision"] == nil || values["revision"] != nil || values["pluginsAllDisabled"].(domain.Row)["default"] != false {
		t.Fatal("read version leaked into editable preference body")
	}
	put := paths["/account/preferences"].(domain.Row)["put"].(domain.Row)
	if put["responses"].(domain.Row)["409"] == nil {
		t.Fatal("CAS conflict is absent from contract")
	}
	receipt := paths["/billing/redemptions/{codeDigest}"].(domain.Row)["get"].(domain.Row)
	if !strings.Contains(receipt["description"].(string), "never authorizes automatic POST") || receipt["responses"].(domain.Row)["404"] == nil {
		t.Fatal("unknown recovery expanded dispatch authority")
	}
	for _, name := range []string{"BillingPlanIntentRequest", "BillingPlanIntentCancel"} {
		props := schemas[name].(domain.Row)["properties"].(domain.Row)
		if props["expectedRevision"] == nil {
			t.Fatal("intent CAS missing from contract", name)
		}
	}
	account := schemas["BillingAccount"].(domain.Row)
	if account["properties"].(domain.Row)["planIntentRevision"] == nil || schemas["BillingPlanIntent"].(domain.Row)["properties"].(domain.Row)["revision"] == nil {
		t.Fatal("tombstone/active revision missing")
	}
	for _, method := range []string{"put", "delete"} {
		op := paths["/billing/plan-intent"].(domain.Row)[method].(domain.Row)
		if op["requestBody"] == nil || op["responses"].(domain.Row)["409"] == nil {
			t.Fatal("intent mutation lacks CAS body/conflict", method)
		}
	}
}

func TestAccountControlsHTTPPGPlanIntentCASAndCancellationABA(t *testing.T) {
	s, store, ss, cookie := controlsHTTPSession(t)
	ctx := context.Background()
	path := "/api/v1/billing/plan-intent"
	ws := ss.Principal.WorkspaceID
	if _, err := store.Pool.Exec(ctx, `INSERT INTO billing_subscriptions(workspace_id,tier,cycle,monthly_credits,starts_at,ends_at,source) VALUES($1,'yishi','month',10000,now(),now()+interval '31 days','developer')`, ws); err != nil {
		t.Fatal(err)
	}
	initial := asRow(t, request(s, "GET", "/api/v1/billing", nil, cookie, ""), 200)
	if initial["planIntent"] != nil || initial["planIntentRevision"] != float64(0) {
		t.Fatal("missing intent does not report zero", initial)
	}
	body := domain.Row{"expectedRevision": 0, "tier": "chenghuai", "cycle": "year"}
	asRow(t, request(s, "PUT", path, body, cookie, ""), 403)
	asRow(t, request(s, "PUT", path, domain.Row{"tier": "chenghuai", "cycle": "year"}, cookie, ss.CSRFToken), 400)
	asRow(t, request(s, "DELETE", path, nil, cookie, ss.CSRFToken), 400)
	other, err := store.Register(ctx, "intent-other", "controls-fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `INSERT INTO memberships(id,user_id,workspace_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), other.Principal.UserID, ws); err != nil {
		t.Fatal(err)
	}
	second, err := store.LoginWorkspace(ctx, "intent-other", "controls-fixture-password", ws)
	if err != nil {
		t.Fatal(err)
	}
	secondCookie := &http.Cookie{Name: "orafo_session", Value: second.Token}
	type response struct {
		recorder *httptest.ResponseRecorder
		tier     string
	}
	results := make(chan response, 2)
	start := make(chan struct{})
	for _, caller := range []struct {
		cookie     *http.Cookie
		csrf, tier string
	}{{cookie, ss.CSRFToken, "chenghuai"}, {secondCookie, second.CSRFToken, "yufeng"}} {
		go func(c struct {
			cookie     *http.Cookie
			csrf, tier string
		}) {
			<-start
			results <- response{request(s, "PUT", path, domain.Row{"expectedRevision": 0, "tier": c.tier, "cycle": "year"}, c.cookie, c.csrf), c.tier}
		}(caller)
	}
	close(start)
	wins, conflicts := 0, 0
	winner := ""
	for i := 0; i < 2; i++ {
		got := <-results
		switch got.recorder.Code {
		case 200:
			row := asRow(t, got.recorder, 200)
			if row["revision"] != float64(1) {
				t.Fatal(row)
			}
			wins++
			winner = got.tier
		case 409:
			row := asRow(t, got.recorder, 409)
			if row["code"] != "revision_conflict" {
				t.Fatal(row)
			}
			conflicts++
		default:
			t.Fatal("unexpected concurrent reply", got.recorder.Code, got.recorder.Body.String())
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal("two owner writes lost CAS", wins, conflicts)
	}
	// GET only establishes current state, not a historical receipt. Matching
	// replay must not rewrite it or change revision.
	current := asRow(t, request(s, "GET", "/api/v1/billing", nil, cookie, ""), 200)
	intent := current["planIntent"].(map[string]any)
	if current["planIntentRevision"] != float64(1) || intent["tier"] != winner || intent["revision"] != float64(1) {
		t.Fatal(current)
	}
	var before, after string
	if err = store.Pool.QueryRow(ctx, `SELECT xmin::text FROM billing_plan_intents WHERE workspace_id=$1`, ws).Scan(&before); err != nil {
		t.Fatal(err)
	}
	replay := asRow(t, request(s, "PUT", path, domain.Row{"expectedRevision": 0, "tier": winner, "cycle": "year"}, cookie, ss.CSRFToken), 200)
	if replay["revision"] != float64(1) {
		t.Fatal("replay changed version", replay)
	}
	if err = store.Pool.QueryRow(ctx, `SELECT xmin::text FROM billing_plan_intents WHERE workspace_id=$1`, ws).Scan(&after); err != nil || before != after {
		t.Fatal("replay wrote row", err)
	}
	asRow(t, request(s, "PUT", path, domain.Row{"expectedRevision": 2, "tier": winner, "cycle": "year"}, cookie, ss.CSRFToken), 409)
	cleared := asRow(t, request(s, "DELETE", path, domain.Row{"expectedRevision": 1}, secondCookie, second.CSRFToken), 200)
	if cleared["planIntent"] != nil || cleared["planIntentRevision"] != float64(2) || cleared["ok"] != true {
		t.Fatal(cleared)
	}
	current = asRow(t, request(s, "GET", "/api/v1/billing", nil, cookie, ""), 200)
	if current["planIntent"] != nil || current["planIntentRevision"] != float64(2) {
		t.Fatal("clear lost tombstone", current)
	}
	asRow(t, request(s, "PUT", path, domain.Row{"expectedRevision": 0, "tier": winner, "cycle": "year"}, cookie, ss.CSRFToken), 409)
	recreated := asRow(t, request(s, "PUT", path, domain.Row{"expectedRevision": 2, "tier": winner, "cycle": "year"}, cookie, ss.CSRFToken), 200)
	if recreated["revision"] != float64(3) {
		t.Fatal(recreated)
	}
	asRow(t, request(s, "DELETE", path, domain.Row{"expectedRevision": 1}, secondCookie, second.CSRFToken), 409)
	// Deliberately drop a real successful mutation response before using GET.
	// This models an unknown acknowledgement, without inventing a request receipt.
	_ = request(s, "PUT", path, domain.Row{"expectedRevision": 3, "tier": "lingxu", "cycle": "month"}, cookie, ss.CSRFToken)
	current = asRow(t, request(s, "GET", "/api/v1/billing", nil, cookie, ""), 200)
	if current["planIntentRevision"] != float64(4) || current["planIntent"].(map[string]any)["tier"] != "lingxu" {
		t.Fatal("unknown acknowledgement could not be checked against current state", current)
	}
	// Current membership is yishi/month. Same tier with a different purchase
	// cycle is a future intent, while the identical active pair still conflicts.
	asRow(t, request(s, "PUT", path, domain.Row{"expectedRevision": 4, "tier": "yishi", "cycle": "month"}, cookie, ss.CSRFToken), 409)
	current = asRow(t, request(s, "GET", "/api/v1/billing", nil, cookie, ""), 200)
	if current["planIntentRevision"] != float64(4) {
		t.Fatal("same active pair changed intent", current)
	}
	cycleIntent := asRow(t, request(s, "PUT", path, domain.Row{"expectedRevision": 4, "tier": "yishi", "cycle": "year"}, cookie, ss.CSRFToken), 200)
	if cycleIntent["revision"] != float64(5) || cycleIntent["tier"] != "yishi" || cycleIntent["cycle"] != "year" {
		t.Fatal("same tier different cycle not scheduled", cycleIntent)
	}
	asRow(t, request(s, "DELETE", path, domain.Row{"expectedRevision": 4}, cookie, ss.CSRFToken), 409)
	readToken := controlsReadToken(t, store, ss.Principal)
	for _, method := range []string{"PUT", "DELETE"} {
		body := `{"expectedRevision":5}`
		if method == "PUT" {
			body = `{"expectedRevision":5,"tier":"lingxu","cycle":"year"}`
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+readToken)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		asRow(t, w, 403)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE memberships SET role='editor' WHERE workspace_id=$1 AND user_id=$2`, ws, second.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(s, "PUT", path, domain.Row{"expectedRevision": 5, "tier": "lingxu", "cycle": "year"}, secondCookie, second.CSRFToken), 403)
	asRow(t, request(s, "DELETE", path, domain.Row{"expectedRevision": 5}, secondCookie, second.CSRFToken), 403)
	var orders, holds int
	var tier string
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM billing_orders WHERE workspace_id=$1),(SELECT count(*) FROM billing_holds WHERE workspace_id=$1),(SELECT tier FROM billing_subscriptions WHERE workspace_id=$1)`, ws).Scan(&orders, &holds, &tier); err != nil || orders != 0 || holds != 0 || tier != "yishi" {
		t.Fatal("intent changed membership/charged", orders, holds, tier, err)
	}
}
