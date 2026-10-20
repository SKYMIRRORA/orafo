package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func referenceHTTPURL(project string) string {
	return "/api/v1/projects/" + project + "/asset-reference-scan"
}

func referenceForeignProject(t *testing.T, f assetSearchHTTPFixture) domain.Project {
	t.Helper()
	ctx := context.Background()
	workspace := domain.ID()
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'private other workspace')`, workspace); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), workspace, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	p := f.actor
	p.WorkspaceID = workspace
	project, e := f.store.CreateProject(ctx, p, "private foreign project", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	return project
}

func referenceForkProject(t *testing.T, f assetSearchHTTPFixture) string {
	t.Helper()
	snapshot, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	ids := []string{}
	for _, row := range snapshot.Entities {
		ids = append(ids, domain.String(row, "id"))
	}
	id := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": id, "name": "G1 historical branch"})
	cmd := domain.Command{CommandID: domain.ID(), Type: "branch.create", SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: ids}, ExpectedRevisions: map[string]int64{f.project.BranchID: snapshot.Project.BranchHeadRevision}, Payload: payload, CorrelationID: domain.ID()}
	leased := httpLeaseCommand(t, f.api, f.cookie, f.csrf, cmd)
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", leased, f.cookie, f.csrf), 200)
	return id
}

// Ordinary application snapshots intentionally reject >5000 assets. This test
// fingerprints the real tables directly so that it can exercise a larger G1
// diagnostic without weakening that unrelated application snapshot limit.
func referenceLargeState(t *testing.T, f assetSearchHTTPFixture) string {
	t.Helper()
	var assetsHash, projectHash, effects string
	err := f.store.Pool.QueryRow(context.Background(), `SELECT
 (SELECT md5(string_agg(to_jsonb(a)::text,'' ORDER BY a.id)) FROM assets a),
 (SELECT md5(string_agg(to_jsonb(p)::text,'' ORDER BY p.id)) FROM projects p),
 jsonb_build_array((SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events),(SELECT count(*) FROM outbox),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_outbox),(SELECT count(*) FROM transcription_jobs))::text`).Scan(&assetsHash, &projectHash, &effects)
	if err != nil {
		t.Fatal(err)
	}
	return assetsHash + "/" + projectHash + "/" + effects
}

func referenceHTTPResult(t *testing.T, w *httptest.ResponseRecorder) domain.AssetReferenceScanResult {
	t.Helper()
	asRow(t, w, 200)
	if w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("cached diagnostic", w.Header())
	}
	var v domain.AssetReferenceScanResult
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.Complete || v.ReclaimableOriginalBytes != nil || v.SchemaCoverage != "not-scanned" || v.PhysicalClosure != "not-authorized" || v.Reclaimability != "not-determined" {
		t.Fatal("diagnostic became deletion authority", v)
	}
	if !bytes.Contains(w.Body.Bytes(), []byte(`"reclaimableOriginalBytes":null`)) {
		t.Fatal("null omitted")
	}
	for _, a := range v.Assets {
		if a.State != "protected" {
			t.Fatal(a)
		}
	}
	return v
}

func referenceHTTPError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	v := asRow(t, w, status)
	if domain.String(v, "code") != code || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(w.Code, w.Body.String(), w.Header())
	}
	for _, k := range []string{"assets", "coverage", "asOfSnapshot", "reclaimableOriginalBytes"} {
		if _, found := v[k]; found {
			t.Fatal("partial report leaked on error", v)
		}
	}
}

func referenceEvidenceHas(v domain.AssetReferenceScanResult, asset, table, record, at string) bool {
	for _, a := range v.Assets {
		if a.AssetID == asset {
			for _, e := range a.Evidence {
				if e.Table == table && (record == "" || e.RecordID == record) && strings.Contains(e.Path, at) {
					return true
				}
			}
		}
	}
	return false
}

func referencePrivacyKeys(t *testing.T, value any) {
	t.Helper()
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			switch key {
			case "payload", "snapshot", "storage_key", "storageKey", "token", "password", "originalURL", "fileURL":
				t.Fatal("private field returned", key)
			}
			referencePrivacyKeys(t, child)
		}
	case []any:
		for _, child := range v {
			referencePrivacyKeys(t, child)
		}
	}
}

func TestAssetReferenceHTTPStrictBudgetCodec(t *testing.T) {
	for _, query := range []string{"x=1", "records=", "records=0", "records=-1", "records=%2B1", "records=1.5", "records=1e3", "records=20001", "bytes=33554433", "recordBytes=1048577", "references=20001", "records=1&records=2", "records=99999999999999999999999999", "Records=1", "records=%GG", "records=1;bytes=2", "records=%201"} {
		t.Run(query, func(t *testing.T) {
			if _, e := parseAssetReferenceScanQuery(query); e == nil {
				t.Fatal("accepted", query)
			}
		})
	}
	v, e := parseAssetReferenceScanQuery("records=1&bytes=3&recordBytes=2&references=4")
	if e != nil || v != (domain.AssetReferenceScanLimits{Records: 1, Bytes: 3, RecordBytes: 2, References: 4}) {
		t.Fatal(v, e)
	}
	v, e = parseAssetReferenceScanQuery("")
	if e != nil || v != domain.DefaultAssetReferenceScanLimits() {
		t.Fatal(v, e)
	}
}

func TestAssetReferenceMCPExactInputsAndCaps(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{"Records":1}`, `{"records":1,"Records":2}`, `{"recordBytes":null}`, `{"records":1,"records":2}`, `{"bytes":1.5}`, `{"bytes":1e3}`, `{"records":"1"}`, `{"records":0}`, `{"references":20001}`, `{"bytes":33554433}`, `{"unknown":1}`} {
		t.Run(raw, func(t *testing.T) {
			if _, e := parseMCPAssetReferenceLimits(json.RawMessage(raw)); e == nil {
				t.Fatal("accepted", raw)
			}
		})
	}
	for _, raw := range []string{`{"ProjectId":"x"}`, `{"projectId":"x","ProjectId":"y"}`, `{"projectId":"x","limits":null}`, `{"projectId":"x","limits":{"recordBytes":null}}`, `{"projectId":"x","Limits":{}}`, `{"projectId":"x","workspaceId":"y"}`, `{"projectId":"x","branchId":"y"}`} {
		if _, e := (&Server{}).mcpAssetReferenceScan(httptest.NewRequest("POST", "/", nil), json.RawMessage(raw)); e == nil {
			t.Fatal("accepted", raw)
		}
	}
	v, e := parseMCPAssetReferenceLimits(json.RawMessage(`{"records":7}`))
	if e != nil || v.Records != 7 || v.Bytes != 32<<20 {
		t.Fatal(v, e)
	}
	report := domain.AssetReferenceScanResult{Issues: []domain.AssetReferenceIssue{{Code: strings.Repeat("a", assetReferenceMCPReportBytes)}}}
	if b, e := marshalAssetReferenceReport(report, assetReferenceMCPReportBytes); e == nil || b != nil {
		t.Fatal("partial oversized MCP report", len(b), e)
	}
	report = domain.AssetReferenceScanResult{}
	b, e := marshalAssetReferenceReport(report, assetReferenceHTTPReportBytes)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = marshalAssetReferenceReport(report, len(b)); e != nil {
		t.Fatal("exact size rejected", e)
	}
	if b, e = marshalAssetReferenceReport(report, len(b)-1); e == nil || b != nil {
		t.Fatal("one byte over limit accepted")
	}
}

func TestAssetReferenceHTTPOpenAPIAndMCPCatalog(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	item := doc["paths"].(domain.Row)["/projects/{projectID}/asset-reference-scan"].(domain.Row)
	if item["post"] != nil || item["delete"] != nil || item["patch"] != nil {
		t.Fatal("write route advertised")
	}
	get := item["get"].(domain.Row)
	if get["requestBody"] != nil {
		t.Fatal("body advertised")
	}
	for _, status := range []string{"200", "400", "401", "403", "404", "413", "503"} {
		if get["responses"].(domain.Row)[status] == nil {
			t.Fatal(status)
		}
	}
	p := schemas["AssetReferenceScanResult"].(domain.Row)["properties"].(domain.Row)
	if p["complete"].(domain.Row)["const"] != false || p["reclaimableOriginalBytes"].(domain.Row)["type"] != "null" {
		t.Fatal("claim mismatch", p)
	}
	seen := map[string]bool{}
	for _, tool := range MCPReadTools() {
		name := domain.String(tool, "name")
		if seen[name] {
			t.Fatal("duplicate tool", name)
		}
		seen[name] = true
		if name == "asset.references.inspect" {
			a := tool["annotations"].(domain.Row)
			if a["readOnlyHint"] != true || a["idempotentHint"] != true || a["destructiveHint"] != false || a["openWorldHint"] != false {
				t.Fatal(a)
			}
		}
	}
	for _, name := range []string{"project.creation.inspect", "upload.inspect", "run.inspect", "export.inspect", "artifact.inspect", "asset.references.inspect"} {
		if !seen[name] {
			t.Fatal("lost tool", name)
		}
	}
}

func TestAssetReferenceHTTPMCPHistoryAndNoWrites(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	a := f.upload(t, "private-original.txt", "RAW PRIVATE ORIGINAL DO NOT RETURN")
	branch := referenceForkProject(t, f)
	snapshot, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(snapshot)
	if e != nil {
		t.Fatal(e)
	}
	checkpoint := domain.ID()
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO checkpoints(id,workspace_id,project_id,branch_id,name,project_revision,snapshot,created_by) VALUES($1,$2,$3,$4,'private snapshot',1,$5,$6)`, checkpoint, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, raw, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	legacyTake, legacyClip, command := domain.ID(), domain.ID(), domain.ID()
	changes, _ := json.Marshal([]domain.Change{{ResourceType: "take", ResourceID: legacyTake, Before: domain.Row{"id": legacyTake, "asset_id": a.ID}, After: nil}, {ResourceType: "clip", ResourceID: legacyClip, Before: domain.Row{"id": legacyClip, "kind": "media", "takeId": legacyTake}, After: nil}})
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO commands(id,workspace_id,project_id,branch_id,actor_id,type,request_hash,payload,result,changes,correlation_id) VALUES($1,$2,$3,$4,$5,'diagnostic.legacy',$6,'{"private":"RAW SECRET PAYLOAD"}','{}',$7,'history')`, command, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, f.actor.UserID, data.Hash(command), changes); e != nil {
		t.Fatal(e)
	}
	token := externalToken(t, f.store, f.actor, "read")
	before := f.state(t)
	w := request(f.api, "GET", referenceHTTPURL(f.project.ID), nil, f.cookie, "")
	v := referenceHTTPResult(t, w)
	for _, x := range []struct{ table, record, at string }{{"assets", a.ID, "project_id"}, {"branches", branch, ""}, {"checkpoints", checkpoint, "/snapshot/assets/"}, {"commands", command, "/before/asset_id"}, {"commands", command, "/before/takeId"}} {
		if !referenceEvidenceHas(v, a.ID, x.table, x.record, x.at) {
			t.Fatal("missing history", x, v)
		}
	}
	mcp := externalOK(t, externalRPC(t, f.api, token, "asset.references.inspect", domain.Row{"projectId": f.project.ID}))
	body, _ := json.Marshal(mcp)
	var got domain.AssetReferenceScanResult
	if e = json.Unmarshal(body, &got); e != nil {
		t.Fatal(e)
	}
	v.AsOfSnapshot = ""
	got.AsOfSnapshot = ""
	if !reflect.DeepEqual(v, got) {
		t.Fatal("HTTP/MCP data contract drift")
	}
	var tree any
	if e = json.Unmarshal(w.Body.Bytes(), &tree); e != nil {
		t.Fatal(e)
	}
	referencePrivacyKeys(t, tree)
	for _, secret := range []string{"RAW PRIVATE ORIGINAL", "RAW SECRET PAYLOAD", a.StorageKey} {
		if secret != "" && strings.Contains(w.Body.String(), secret) {
			t.Fatal("private content leaked", secret)
		}
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("diagnostic wrote business state or dispatched work")
	}
}

func TestAssetReferenceHTTPMCPStrictScopeViewerAndFailure(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	a := f.upload(t, "scope.txt", "PRIVATE SCOPE ORIGINAL")
	base := referenceHTTPURL(f.project.ID)
	for _, query := range []string{"?unknown=1", "?records=0", "?Records=1", "?records=1&records=2", "?workspaceId=" + domain.ID()} {
		referenceHTTPError(t, request(f.api, "GET", base+query, nil, f.cookie, ""), 400, "invalid_argument")
	}
	referenceHTTPError(t, request(f.api, "GET", base, domain.Row{}, f.cookie, ""), 400, "invalid_argument")
	referenceHTTPError(t, request(f.api, "GET", base, nil, nil, ""), 401, "unauthenticated")
	referenceHTTPError(t, request(f.api, "GET", referenceHTTPURL("bad"), nil, f.cookie, ""), 400, "invalid_argument")
	referenceHTTPError(t, request(f.api, "GET", referenceHTTPURL(domain.ID()), nil, f.cookie, ""), 404, "not_found")
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if w := request(f.api, method, base, nil, f.cookie, f.csrf); w.Code != 405 {
			t.Fatal("write route", method, w.Code)
		}
	}
	inv := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inv["token"], "name": "G1 viewer", "password": "reference-viewer-password-1234"}, nil, "")
	viewer := asRow(t, joined, 201)
	cookie := joined.Result().Cookies()[0]
	referenceHTTPResult(t, request(f.api, "GET", base, nil, cookie, ""))
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, domain.String(domain.DecodeRow(viewer["user"]), "id")); e != nil {
		t.Fatal(e)
	}
	referenceHTTPError(t, request(f.api, "GET", base, nil, cookie, ""), 401, "unauthenticated")
	token := externalToken(t, f.store, f.actor, "read")
	foreign := referenceForeignProject(t, f)
	referenceHTTPError(t, request(f.api, "GET", referenceHTTPURL(foreign.ID), nil, f.cookie, ""), 404, "not_found")
	externalError(t, externalRPC(t, f.api, token, "asset.references.inspect", domain.Row{"projectId": foreign.ID}), "not_found")
	visible := request(f.api, "GET", base, nil, f.cookie, "")
	referenceHTTPResult(t, visible)
	for _, hidden := range []string{foreign.ID, foreign.WorkspaceID, foreign.BranchID} {
		if strings.Contains(visible.Body.String(), hidden) {
			t.Fatal("cross-workspace identity leaked")
		}
	}
	for _, raw := range []string{fmt.Sprintf(`{"ProjectId":%q}`, f.project.ID), fmt.Sprintf(`{"projectId":%q,"ProjectId":%q}`, f.project.ID, domain.ID()), fmt.Sprintf(`{"projectId":%q,"limits":{"records":1,"Records":2}}`, f.project.ID), fmt.Sprintf(`{"projectId":%q,"limits":null}`, f.project.ID)} {
		externalError(t, externalRPC(t, f.api, token, "asset.references.inspect", json.RawMessage(raw)), "invalid_argument")
	}
	small := referenceHTTPResult(t, request(f.api, "GET", base+"?records=1", nil, f.cookie, ""))
	if len(small.Issues) == 0 {
		t.Fatal("budget hit silently complete")
	}
	if _, e := f.store.Pool.Exec(context.Background(), `ALTER TABLE clips RENAME TO unavailable_clips`); e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "GET", base, nil, f.cookie, "")
	referenceHTTPError(t, w, 503, "asset_reference_scan_unavailable")
	if strings.Contains(w.Body.String(), a.ID) || strings.Contains(w.Body.String(), a.SHA256) {
		t.Fatal("SQL failure leaked partial asset")
	}
	externalError(t, externalRPC(t, f.api, token, "asset.references.inspect", domain.Row{"projectId": f.project.ID}), "asset_reference_scan_unavailable")
}

func TestAssetReferenceMCPActualLargeReportFailsWithoutTruncation(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) SELECT gen_random_uuid(),$1,$2,'metadata fixture','text/plain',17,$3,'PRIVATE STORAGE LOCATOR' FROM generate_series(1,8000)`, f.actor.WorkspaceID, f.project.ID, data.Hash("large immutable fixture")); e != nil {
		t.Fatal(e)
	}
	token := externalToken(t, f.store, f.actor, "read")
	before := referenceLargeState(t, f)
	w := request(f.api, "GET", referenceHTTPURL(f.project.ID), nil, f.cookie, "")
	v := referenceHTTPResult(t, w)
	if w.Body.Len() <= assetReferenceMCPReportBytes || len(v.Assets) != 8000 {
		t.Fatal("large fixture did not reach boundary", w.Body.Len(), len(v.Assets))
	}
	r := externalRPC(t, f.api, token, "asset.references.inspect", domain.Row{"projectId": f.project.ID})
	externalError(t, r, "asset_reference_response_limit")
	if strings.Contains(fmt.Sprint(r), "PRIVATE STORAGE LOCATOR") || domain.DecodeRow(r["structuredContent"])["assets"] != nil {
		t.Fatal("oversize returned partial report")
	}
	small := externalOK(t, externalRPC(t, f.api, token, "asset.references.inspect", domain.Row{"projectId": f.project.ID, "limits": domain.Row{"records": 2, "references": 2}}))
	if small["complete"] != false || small["reclaimableOriginalBytes"] != nil {
		t.Fatal("limited result exaggerated", small)
	}
	if before != referenceLargeState(t, f) {
		t.Fatal("large read wrote state")
	}
}

func TestAssetReferenceHTTPMCPRevokedTokenDuringScan(t *testing.T) {
	for _, scenario := range []string{"http-token", "mcp-token", "http-workspace"} {
		t.Run(scenario, func(t *testing.T) {
			mcp := scenario == "mcp-token"
			f := newAssetSearchHTTPFixture(t)
			a := f.upload(t, "race.txt", "PRIVATE RACE ORIGINAL")
			ctx := context.Background()
			token := externalToken(t, f.store, f.actor, "read")
			var foreign domain.Project
			if scenario == "http-workspace" {
				foreign = referenceForeignProject(t, f)
			}
			cfg := f.store.Pool.Config()
			cfg.MaxConns = 1
			pool, e := pgxpool.NewWithConfig(ctx, cfg)
			if e != nil {
				t.Fatal(e)
			}
			defer pool.Close()
			readerStore := &data.Store{Pool: pool}
			api := New(readerStore, &assets.Service{Store: readerStore, Root: t.TempDir()})
			var pid int
			if e = pool.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
				t.Fatal(e)
			}
			tx, e := f.store.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			if _, e = tx.Exec(ctx, `LOCK TABLE clips IN ACCESS EXCLUSIVE MODE`); e != nil {
				t.Fatal(e)
			}
			var req *http.Request
			if mcp {
				body, _ := json.Marshal(domain.Row{"jsonrpc": "2.0", "id": "revoke", "method": "tools/call", "params": domain.Row{"name": "asset.references.inspect", "arguments": domain.Row{"projectId": f.project.ID}}})
				req = httptest.NewRequest("POST", "/api/v1/mcp", bytes.NewReader(body))
			} else {
				req = httptest.NewRequest("GET", referenceHTTPURL(f.project.ID), nil)
			}
			if scenario == "http-workspace" {
				req.AddCookie(f.cookie)
			} else {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { w := httptest.NewRecorder(); api.ServeHTTP(w, req); done <- w }()
			blocked := false
			until := time.Now().Add(3 * time.Second)
			for time.Now().Before(until) {
				if e = f.store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock' AND query LIKE '%FROM clips WHERE%')`, pid).Scan(&blocked); e != nil {
					t.Fatal(e)
				}
				if blocked {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if !blocked {
				t.Fatal("reader did not reach post-snapshot fence")
			}
			if scenario == "http-workspace" {
				_, e = f.store.Pool.Exec(ctx, `UPDATE auth_sessions SET workspace_id=$1 WHERE token_hash=$2`, foreign.WorkspaceID, data.Hash(f.cookie.Value))
			} else {
				_, e = f.store.Pool.Exec(ctx, `UPDATE access_tokens SET revoked_at=now() WHERE token_hash=$1`, data.Hash(token))
			}
			if e != nil {
				t.Fatal(e)
			}
			if e = tx.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			select {
			case w := <-done:
				if mcp {
					v := asRow(t, w, 200)
					externalError(t, domain.DecodeRow(v["result"]), "unauthenticated")
				} else {
					referenceHTTPError(t, w, 401, "unauthenticated")
				}
				if strings.Contains(w.Body.String(), a.ID) || strings.Contains(w.Body.String(), a.SHA256) {
					t.Fatal("revoked result leaked")
				}
			case <-time.After(9 * time.Second):
				t.Fatal("reader did not finish")
			}
		})
	}
}
