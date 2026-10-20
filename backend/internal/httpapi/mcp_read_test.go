package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/uploads"
	"reflect"
	"strings"
	"testing"
)

func externalToken(t *testing.T, s *data.Store, p data.Principal, scope string) string {
	t.Helper()
	if e := s.GrantTier(context.Background(), p.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	v, e := s.IssueToken(context.Background(), p, "external-read-test", scope)
	if e != nil {
		t.Fatal(e)
	}
	return domain.String(v, "token")
}
func externalRPC(t *testing.T, api *Server, token, name string, args any) domain.Row {
	t.Helper()
	b, e := json.Marshal(domain.Row{"jsonrpc": "2.0", "id": "original-rpc-id", "method": "tools/call", "params": domain.Row{"name": name, "arguments": args}})
	if e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", "/api/v1/mcp", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("MCP-Protocol-Version", "2025-11-25")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	v := asRow(t, w, 200)
	if v["id"] != "original-rpc-id" || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("MCP identity/cache boundary", v, w.Header())
	}
	return domain.DecodeRow(v["result"])
}
func externalOK(t *testing.T, v domain.Row) domain.Row {
	t.Helper()
	if v["isError"] == true {
		t.Fatalf("tool failed: %+v", v)
	}
	return domain.DecodeRow(v["structuredContent"])
}
func externalError(t *testing.T, v domain.Row, code string) {
	t.Helper()
	if v["isError"] != true || domain.String(domain.DecodeRow(v["structuredContent"]), "code") != code {
		t.Fatalf("want %s: %+v", code, v)
	}
}
func externalScope(p domain.Project, key, id string) domain.Row {
	return domain.Row{"projectId": p.ID, "branchId": p.BranchID, key: id}
}

func externalEmptyBranch(t *testing.T, f assetSearchHTTPFixture) string {
	t.Helper()
	id := domain.ID()
	snap, err := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(domain.Row{"id": id, "name": "empty external scope"})
	cmd := domain.Command{CommandID: domain.ID(), Type: "branch.create", SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{f.project.BranchID: snap.Project.BranchHeadRevision}, Payload: payload, CorrelationID: domain.ID()}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", cmd, f.cookie, f.csrf), 200)
	return id
}

func TestMCPReadStrictArgumentsAndCatalog(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{} {}`, `{"id":"a","id":"b"}`, `{"nested":{"a":1,"a":2}}`, `{"bad":true}`, `{"id":"a"} false`} {
		var dst struct {
			ID     string         `json:"id"`
			Nested map[string]any `json:"nested"`
		}
		if decodeMCPArguments([]byte(raw), &dst) == nil {
			t.Fatalf("accepted ambiguous args %s", raw)
		}
	}
	var dst struct {
		ID string `json:"id"`
	}
	if e := decodeMCPArguments([]byte(`{"id":"a"}`), &dst); e != nil || dst.ID != "a" {
		t.Fatal(e)
	}
	catalog := MCPReadTools()
	if len(catalog) != 6 {
		t.Fatal(catalog)
	}
	for _, v := range catalog {
		if domain.DecodeRow(v["inputSchema"])["additionalProperties"] != false || domain.DecodeRow(v["annotations"])["readOnlyHint"] != true || v["outputSchema"] == nil {
			t.Fatal(v)
		}
	}
}

func TestMCPReadCreationOriginalReceiptViewerAndIdempotency(t *testing.T) {
	api, s := testAPI(t)
	ctx := context.Background()
	ss, e := s.Setup(ctx, "External creator", "external-test-password")
	if e != nil {
		t.Fatal(e)
	}
	read, write := externalToken(t, s, ss.Principal, "read"), externalToken(t, s, ss.Principal, "write")
	op := domain.ID()
	args := domain.Row{"name": "原请求", "kind": "audio", "description": "immutable", "operationId": op}
	externalError(t, externalRPC(t, api, read, "project.create", args), "forbidden")
	made := externalOK(t, externalRPC(t, api, write, "project.create", args))
	again := externalOK(t, externalRPC(t, api, write, "project.create", args))
	if !reflect.DeepEqual(made, again) {
		t.Fatal("same operation changed")
	}
	receipt := externalOK(t, externalRPC(t, api, read, "project.creation.inspect", domain.Row{"operationId": op}))
	if receipt["projectId"] != made["id"] || receipt["actorId"] != ss.Principal.UserID || receipt["operationId"] != op {
		t.Fatal(receipt)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE projects SET name='changed',revision=revision+1 WHERE id=$1`, made["id"]); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, ss.Principal.UserID); e != nil {
		t.Fatal(e)
	}
	got := externalOK(t, externalRPC(t, api, read, "project.creation.inspect", domain.Row{"operationId": op}))
	if !reflect.DeepEqual(got, receipt) {
		t.Fatal("receipt drift")
	}
	externalError(t, externalRPC(t, api, read, "project.creation.inspect", domain.Row{"operationId": domain.ID()}), "not_found")
	var projects, commands int
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM projects),(SELECT count(*) FROM commands WHERE type='project.create')`).Scan(&projects, &commands); e != nil || projects != 1 || commands != 1 {
		t.Fatal(projects, commands, e)
	}
}

func TestMCPReadUploadInspectionDoesNotReconcileAndRetainsHTTPRecovery(t *testing.T) {
	api, s, ss, p, cookie := uploadFixture(t)
	ctx := context.Background()
	read := externalToken(t, s, ss.Principal, "read")
	raw := []byte("unpaid external upload original\n")
	in := uploads.Input{ID: domain.ID(), ProjectID: p.ID, BranchID: p.BranchID, Name: "original.txt", Kind: "text", MIME: "text/plain", Size: int64(len(raw)), SHA256: uploadSum(raw)}
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", in, cookie, ss.CSRFToken))
	uploadResponse(t, putPart(api, in, 0, raw, cookie, ss.CSRFToken))
	done := uploadResponse(t, request(api, "POST", "/api/v1/uploads/"+in.ID+"/complete", nil, cookie, ss.CSRFToken))
	if done.Result == nil {
		t.Fatal(done)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE upload_sessions SET state='checking',result=NULL WHERE id=$1`, in.ID); e != nil {
		t.Fatal(e)
	}
	row := func() string {
		var b string
		if e := s.Pool.QueryRow(ctx, `SELECT to_jsonb(u)::text FROM upload_sessions u WHERE id=$1`, in.ID).Scan(&b); e != nil {
			t.Fatal(e)
		}
		return b
	}
	before := row()
	args := externalScope(p, "uploadId", in.ID)
	got := externalOK(t, externalRPC(t, api, read, "upload.inspect", args))
	session := domain.DecodeRow(got["session"])
	if got["status"] != "checking" || session["result"] != nil || session["sha256"] != in.SHA256 || row() != before {
		t.Fatal("read-only inspection reconciled or changed original")
	}
	wrong, e := s.CreateProject(ctx, ss.Principal, "other", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	externalError(t, externalRPC(t, api, read, "upload.inspect", externalScope(wrong, "uploadId", in.ID)), "not_found")
	recovered := uploadResponse(t, request(api, "GET", "/api/v1/uploads/"+in.ID, nil, cookie, ""))
	if recovered.State != "completed" || recovered.Result.Asset.ID != done.Result.Asset.ID {
		t.Fatal("legacy HTTP reconciliation lost")
	}
	got = externalOK(t, externalRPC(t, api, read, "upload.inspect", args))
	if got["status"] != "completed" {
		t.Fatal(got)
	}
}

func TestMCPReadArtifactBranchEvidencePrivateDownloadAndRevocation(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	read := externalToken(t, f.store, f.actor, "read")
	empty := externalEmptyBranch(t, f)
	other, e := f.store.CreateProject(ctx, f.actor, "other", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	asset := f.upload(t, "private-original.txt", "private exact original\n")
	args := externalScope(f.project, "assetId", asset.ID)
	before := f.state(t)
	ref := externalOK(t, externalRPC(t, f.api, read, "artifact.inspect", args))
	access := domain.DecodeRow(ref["access"])
	version := domain.DecodeRow(ref["version"])
	if ref["kind"] != "asset" || version["sha256"] != asset.SHA256 || access["public"] != false || access["expiresAt"] != nil || len(ref["references"].([]any)) != 1 {
		t.Fatal(ref)
	}
	bytesRef, _ := json.Marshal(ref)
	if strings.Contains(string(bytesRef), "storageKey") || strings.Contains(string(bytesRef), "object_key") || strings.Contains(string(bytesRef), "http://") {
		t.Fatal("private locator exposed")
	}
	download := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", domain.String(access, "href"), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, req)
		return w
	}
	file := download(read)
	if file.Code != 200 || uploadSum(file.Body.Bytes()) != asset.SHA256 {
		t.Fatal("artifact bytes mismatch")
	}
	args["branchId"] = empty
	externalError(t, externalRPC(t, f.api, read, "artifact.inspect", args), "not_found")
	args["branchId"] = domain.ID()
	externalError(t, externalRPC(t, f.api, read, "artifact.inspect", args), "not_found")
	externalError(t, externalRPC(t, f.api, read, "artifact.inspect", externalScope(other, "assetId", asset.ID)), "not_found")
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("read tools changed original project or runtime counts")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE access_tokens SET revoked_at=now() WHERE token_hash=$1`, data.Hash(read)); e != nil {
		t.Fatal(e)
	}
	if download(read).Code != 401 {
		t.Fatal("revoked token still downloads")
	}
	req := httptest.NewRequest("POST", "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Authorization", "Bearer "+read)
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, req)
	asRow(t, w, 401)
}

func externalRuntime(api *Server, s *data.Store) *harness.Service {
	svc := harness.NewService(s.Pool, nil, &gateway.Gateway{})
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("unauthenticated", "missing identity")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	svc.SetProjectAccess(func(ctx context.Context, w, u, p string) error {
		return s.CheckProject(ctx, data.Principal{WorkspaceID: w, UserID: u}, p)
	})
	api.Runtime = svc.Handler()
	return svc
}
func TestMCPReadRunUsesOriginalHTTPAuthorizationAndDoesNotExecute(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	read := externalToken(t, f.store, f.actor, "read")
	svc := externalRuntime(f.api, f.store)
	run := harness.Run{ID: domain.ID(), SessionID: domain.ID(), Scope: harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID, ObjectIDs: []string{}, AllowedTools: []string{}, AllowGeneration: false}, Goal: "inspect only", Modality: "text", Mode: "auto", State: harness.Queued}
	if e := svc.Repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	before := f.state(t)
	got := externalOK(t, externalRPC(t, f.api, read, "run.inspect", externalScope(f.project, "runId", run.ID)))
	if got["id"] != run.ID || got["kind"] != "agent-run" || got["status"] != "queued" || domain.DecodeRow(got["scope"])["actorId"] != f.actor.UserID || !bytes.Equal(before, f.state(t)) {
		t.Fatal("run inspection mutated or wrong original", got)
	}
	args := externalScope(f.project, "runId", domain.ID())
	externalError(t, externalRPC(t, f.api, read, "run.inspect", args), "not_found")
	other, e := f.store.CreateProject(ctx, f.actor, "other", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	externalError(t, externalRPC(t, f.api, read, "run.inspect", externalScope(other, "runId", run.ID)), "not_found")
	// Even if an existing handler has already read a body, fresh membership must
	// be checked before the MCP response releases it.
	wrapped := svc.Handler()
	f.api.Runtime = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wrapped.ServeHTTP(w, r)
		if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
			t.Error(e)
		}
	})
	externalError(t, externalRPC(t, f.api, read, "run.inspect", externalScope(f.project, "runId", run.ID)), "unauthenticated")
}

func TestMCPReadExportExplicitKindScopeAndStrictArguments(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	read := externalToken(t, f.store, f.actor, "read")
	id := domain.ID()
	calls := 0
	f.api.RenderStatusHandler = func(w http.ResponseWriter, r *http.Request) {
		calls++
		respond(w, 200, domain.Row{"id": id, "branchId": f.project.BranchID, "status": "queued", "planDigest": strings.Repeat("a", 64)})
	}
	args := externalScope(f.project, "exportId", id)
	args["kind"] = "video"
	got := externalOK(t, externalRPC(t, f.api, read, "export.inspect", args))
	if got["kind"] != "video-export" || domain.DecodeRow(got["receipt"])["planDigest"] != strings.Repeat("a", 64) {
		t.Fatal(got)
	}
	args["kind"] = "run"
	externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "invalid_argument")
	delete(args, "kind")
	externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "invalid_argument")
	args["kind"] = "video"
	args["runId"] = id
	externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "invalid_argument")
	delete(args, "runId")
	args["exportId"] = strings.ToUpper(id)
	externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "invalid_argument")
	if calls != 1 {
		t.Fatal("invalid scope reached handler", calls)
	}
	otherBranch := externalEmptyBranch(t, f)
	f.api.RenderStatusHandler = func(w http.ResponseWriter, r *http.Request) {
		fail(w, r, &domain.Error{Code: "render_plan_rejected", Message: "原计划已拒绝", Details: domain.Row{"renderAdmission": data.RenderAdmissionRejectionV5{Kind: data.RenderKindV5, SchemaVersion: 5, State: "rejected", ID: id, ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, Request: data.RenderRequestIdentity{BranchID: f.project.BranchID}}}})
	}
	args["exportId"] = id
	externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "render_plan_rejected")
	args["branchId"] = otherBranch
	externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "not_found")
}

func TestMCPReadPersistedVideoAndAudioRejectionsMatchOriginalHTTP(t *testing.T) {
	for _, kind := range []string{"video", "audio"} {
		t.Run(kind, func(t *testing.T) {
			f := newAssetSearchHTTPFixture(t)
			ctx, id := context.Background(), domain.ID()
			motionAdmissionHTTP(t, f)
			read := externalToken(t, f.store, f.actor, "read")
			empty := externalEmptyBranch(t, f)
			other, e := f.store.CreateProject(ctx, f.actor, "other scope", "blank", "")
			if e != nil {
				t.Fatal(e)
			}
			base := "/api/v1/projects/" + f.project.ID
			code, key, table := "render_plan_rejected", "renderAdmission", "render_plan_v5_admissions"
			var rejected error
			if kind == "video" {
				identity := data.RenderRequestIdentity{BranchID: f.project.BranchID, ExpectedPlanDigest: strings.Repeat("a", 64), Mode: "final", Width: 320, Height: 180}
				_, rejected = f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, id, identity, domain.E("render_plan_changed", "fixed request changed"))
				base += "/render/" + id
			} else {
				identity := data.AudioDeliveryRequest{ID: id, ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: f.project.BranchID, ExpectedPlanDigest: strings.Repeat("a", 64), ExpectedProfileDigest: strings.Repeat("b", 64), ProjectRevision: 1, BranchHeadRevision: 1, TimelineRevision: 1}
				_, rejected = f.store.RejectAudioDelivery(ctx, f.actor, f.project.ID, identity, domain.E("audio_render_changed", "fixed request changed"))
				base += "/audio-renders/" + id
				code, key, table = "audio_render_rejected", "audioAdmission", "audio_delivery_admissions"
			}
			if motionAdmissionCode(rejected) != code {
				t.Fatal(rejected)
			}
			original := asRow(t, request(f.api, "GET", base, nil, f.cookie, ""), 409)
			proof := domain.DecodeRow(domain.DecodeRow(original["details"])[key])
			identity := domain.DecodeRow(proof["request"])
			if kind == "video" && (proof["id"] != id || identity["id"] != nil) {
				t.Fatal("V5 real DTO identity location changed", proof)
			}
			if kind == "audio" && (proof["id"] != nil || identity["id"] != id) {
				t.Fatal("audio real DTO identity location changed", proof)
			}
			state := func() string {
				var raw string
				if e := f.store.Pool.QueryRow(ctx, "SELECT to_jsonb(a)::text FROM "+table+" a WHERE id=$1", id).Scan(&raw); e != nil {
					t.Fatal(e)
				}
				return raw
			}
			before := state()
			args := externalScope(f.project, "exportId", id)
			args["kind"] = kind
			for i := 0; i < 2; i++ {
				got := externalRPC(t, f.api, read, "export.inspect", args)
				externalError(t, got, code)
				if !reflect.DeepEqual(domain.DecodeRow(got["structuredContent"])["details"], original["details"]) {
					t.Fatal("MCP changed original durable proof", got)
				}
			}
			args["branchId"] = empty
			externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "not_found")
			args = externalScope(other, "exportId", id)
			args["kind"] = kind
			externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "not_found")
			args = externalScope(f.project, "exportId", id)
			args["kind"] = map[string]string{"video": "audio", "audio": "video"}[kind]
			externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "not_found")
			args["kind"] = kind
			if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
				t.Fatal(e)
			}
			externalError(t, externalRPC(t, f.api, read, "export.inspect", args), code)
			if state() != before {
				t.Fatal("inspection changed persisted rejection")
			}
			if kind == "video" {
				originalHandler := f.api.RenderStatusHandler
				f.api.RenderStatusHandler = func(w http.ResponseWriter, r *http.Request) {
					originalHandler(w, r)
					if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
						t.Error(e)
					}
				}
				externalError(t, externalRPC(t, f.api, read, "export.inspect", args), "unauthenticated")
			} else {
				if _, e := f.store.Pool.Exec(ctx, `UPDATE access_tokens SET revoked_at=now() WHERE token_hash=$1`, data.Hash(read)); e != nil {
					t.Fatal(e)
				}
				raw, _ := json.Marshal(domain.Row{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": domain.Row{"name": "export.inspect", "arguments": args}})
				r := httptest.NewRequest("POST", "/api/v1/mcp", bytes.NewReader(raw))
				r.Header.Set("Authorization", "Bearer "+read)
				w := httptest.NewRecorder()
				f.api.ServeHTTP(w, r)
				asRow(t, w, 401)
			}
		})
	}
}

func TestMCPReadRejectedProofIdentityUsesEachTypedContract(t *testing.T) {
	p := data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID()}
	scope, id := mcpScope{ProjectID: domain.ID(), BranchID: domain.ID()}, domain.ID()
	for _, kind := range []string{"video", "audio"} {
		key, code := "renderAdmission", "render_plan_rejected"
		var proof any = data.RenderAdmissionRejectionV5{Kind: data.RenderKindV5, SchemaVersion: 5, State: "rejected", ID: id, ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: scope.ProjectID, Request: data.RenderRequestIdentity{BranchID: scope.BranchID}}
		if kind == "audio" {
			key, code = "audioAdmission", "audio_render_rejected"
			proof = data.AudioDeliveryAdmissionRejection{Kind: domain.AudioRenderKindV1, SchemaVersion: 1, State: "rejected", ProjectID: scope.ProjectID, Request: data.AudioDeliveryRequest{ID: id, ActorID: p.UserID, WorkspaceID: p.WorkspaceID, BranchID: scope.BranchID}}
		}
		raw, _ := json.Marshal(proof)
		for _, field := range []string{"original", "id", "actorId", "workspaceId", "projectId", "branchId", "kind", "schemaVersion", "state", "wrong-tool-kind", "old-guessed-video-shape"} {
			t.Run(kind+"/"+field, func(t *testing.T) {
				var row domain.Row
				if e := json.Unmarshal(raw, &row); e != nil {
					t.Fatal(e)
				}
				r := domain.DecodeRow(row["request"])
				toolKind := kind
				switch field {
				case "original":
				case "id", "actorId", "workspaceId":
					if kind == "video" {
						row[field] = domain.ID()
					} else {
						r[field] = domain.ID()
						row["request"] = r
					}
				case "branchId":
					r[field] = domain.ID()
					row["request"] = r
				case "projectId":
					row[field] = domain.ID()
				case "schemaVersion":
					row[field] = 5.5
				case "kind", "state":
					row[field] = "unexpected"
				case "wrong-tool-kind":
					toolKind = map[string]string{"video": "audio", "audio": "video"}[kind]
				case "old-guessed-video-shape":
					if kind == "video" {
						delete(row, "id")
						r["id"] = id
						row["request"] = r
					} else {
						delete(r, "id")
						row["id"] = id
						row["request"] = r
					}
				}
				de := &domain.Error{Code: code, Details: domain.Row{key: row}}
				if got := mcpExportRejectionMatches(p, scope, id, toolKind, de); got != (field == "original") {
					t.Fatalf("identity accepted=%v for %s", got, field)
				}
			})
		}
	}
}

func TestMCPReadOtherWorkspaceAndExpiredTokenCannotUseArtifact(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	asset := f.upload(t, "scope.txt", "scoped original")
	otherWorkspace := domain.ID()
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'another workspace')`, otherWorkspace); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), otherWorkspace, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	other := f.actor
	other.WorkspaceID = otherWorkspace
	token := externalToken(t, f.store, other, "read")
	externalError(t, externalRPC(t, f.api, token, "artifact.inspect", externalScope(f.project, "assetId", asset.ID)), "not_found")
	read := externalToken(t, f.store, f.actor, "read")
	if _, e := f.store.Pool.Exec(ctx, `UPDATE access_tokens SET expires_at=now()-interval '1 second' WHERE token_hash=$1`, data.Hash(read)); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/api/v1/mcp", "/api/v1/assets/" + asset.ID + "/file"} {
		method := "GET"
		if strings.HasSuffix(path, "mcp") {
			method = "POST"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Authorization", "Bearer "+read)
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, req)
		asRow(t, w, 401)
	}
}
