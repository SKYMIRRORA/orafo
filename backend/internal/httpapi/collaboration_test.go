package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// This fixture goes through the same public preflight/heartbeat/acquire endpoints as a browser.
func httpLeaseCommand(t *testing.T, api *Server, cookie *http.Cookie, csrf string, command any) domain.Row {
	t.Helper()
	raw, _ := json.Marshal(command)
	var cmd domain.Row
	json.Unmarshal(raw, &cmd)
	project, branch := domain.String(cmd, "projectId"), domain.String(cmd, "branchId")
	pre := asRow(t, request(api, "POST", "/api/v1/projects/"+project+"/commands/lease-requirements", cmd, cookie, csrf), 200)
	requirements, _ := pre["required"].([]any)
	if len(requirements) == 0 {
		return cmd
	}
	seed := cookie.Value + ":" + project + ":" + branch
	client := uuid.NewSHA1(uuid.NameSpaceOID, []byte(seed)).String()
	secret, token := data.Hash("http-fixture-client:"+seed), data.Hash("http-fixture-lease:"+seed)
	var sequence int64
	if e := api.Store.Pool.QueryRow(context.Background(), `SELECT COALESCE((SELECT sequence FROM collaboration_clients WHERE id=$1),0)`, client).Scan(&sequence); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "PUT", "/api/v1/projects/"+project+"/presence/"+client, domain.Row{"clientToken": secret, "branchId": branch, "sequence": sequence + 1, "state": domain.Row{"surface": "canvas", "activity": "viewing", "selection": []string{}}}, cookie, csrf), 200)
	proofs := []domain.Row{}
	for _, raw := range requirements {
		res := domain.DecodeRow(raw)
		path := "/api/v1/projects/" + project + "/edit-leases/" + domain.String(res, "resourceKind") + "/" + domain.String(res, "resourceId")
		lease := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
		got := asRow(t, request(api, "POST", path, domain.Row{"operationId": domain.ID(), "action": "acquire", "clientId": client, "clientToken": secret, "token": token, "expectedGeneration": lease["generation"]}, cookie, csrf), 200)
		proofs = append(proofs, domain.DecodeRow(got["proof"]))
	}
	cmd["editLeases"] = proofs
	return cmd
}

func TestHTTPCollaborationActualRoutesProofsAndRevokedSSE(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	ss, e := store.Setup(ctx, "collaboration-owner", "collaboration-test-password")
	if e != nil {
		t.Fatal(e)
	}
	p := ss.Principal
	if err := store.GrantTier(ctx, p.WorkspaceID, "yufeng"); err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	proj, e := store.CreateProject(ctx, p, "协作实库验收", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	base := "/api/v1/projects/" + proj.ID
	asRow(t, request(api, "GET", base+"/collaboration", nil, nil, ""), 401)
	snap, e := store.Snapshot(ctx, p, proj.ID)
	if e != nil {
		t.Fatal(e)
	}
	track := domain.String(snap.Tracks[0], "id")
	command := domain.Row{"commandId": domain.ID(), "type": "track.update", "schemaVersion": 1, "workspaceId": p.WorkspaceID, "projectId": proj.ID, "branchId": proj.BranchID, "actor": domain.Row{"kind": "user", "id": p.UserID}, "scope": domain.Row{"entityIds": []string{}}, "expectedRevisions": domain.Row{track: 1}, "payload": domain.Row{"id": track, "muted": true}, "correlationId": domain.ID()}
	if body := asRow(t, request(api, "POST", base+"/commands", command, cookie, ss.CSRFToken), 409); body["code"] != "lease_required" {
		t.Fatal(body)
	}
	command = httpLeaseCommand(t, api, cookie, ss.CSRFToken, command)
	asRow(t, request(api, "POST", base+"/commands", command, cookie, ""), 403)
	result := asRow(t, request(api, "POST", base+"/commands", command, cookie, ss.CSRFToken), 200)
	// Simulate a new API process: only DB state and authenticated request credentials carry over.
	restarted := New(store, api.Assets)
	delete(command, "editLeases")
	again := asRow(t, request(restarted, "POST", base+"/commands", command, cookie, ss.CSRFToken), 200)
	if again["replayed"] != true || again["eventId"] != result["eventId"] {
		t.Fatal("process restart lost idempotent command receipt")
	}
	invitation := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "editor", "expiresInHours": 1}, cookie, ss.CSRFToken), 201)
	accepted := request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invitation["token"], "name": "collaboration-editor", "password": "collaboration-test-password"}, nil, "")
	memberSession := asRow(t, accepted, 201)
	memberCookie := accepted.Result().Cookies()[0]
	memberUser := domain.String(domain.DecodeRow(memberSession["user"]), "id")
	memberCSRF := domain.String(memberSession, "csrfToken")
	memberClient := domain.ID()
	beat := domain.Row{"clientToken": data.Hash("editor-client"), "branchId": proj.BranchID, "sequence": 1, "state": domain.Row{"surface": "canvas", "activity": "viewing", "selection": []string{}}}
	actual := asRow(t, request(api, "PUT", base+"/presence/"+memberClient, beat, memberCookie, memberCSRF), 200)
	if domain.DecodeRow(actual["user"])["id"] != memberUser {
		t.Fatal("presence identity did not come from session")
	}
	beat["actorId"] = p.UserID
	asRow(t, request(api, "PUT", base+"/presence/"+memberClient, beat, memberCookie, memberCSRF), 400)
	delete(beat, "actorId")
	liveServer := httptest.NewServer(api)
	defer liveServer.Close()
	streamCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(streamCtx, "GET", liveServer.URL+base+"/collaboration/events?branchId="+proj.BranchID, nil)
	req.AddCookie(memberCookie)
	response, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("SSE route unavailable", response.StatusCode)
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	if !scanner.Scan() || scanner.Text() != "event: snapshot" {
		t.Fatal("initial snapshot missing")
	}
	members, e := store.Members(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	var target domain.Row
	for _, m := range members {
		if m["userId"] == memberUser {
			target = m
		}
	}
	asRow(t, request(api, "PATCH", "/api/v1/members/"+domain.String(target, "id"), domain.Row{"disabled": true, "expectedRevision": target["revision"]}, cookie, ss.CSRFToken), 200)
	revoked := false
	for scanner.Scan() {
		if scanner.Text() == "event: access-revoked" {
			revoked = true
			break
		}
	}
	if !revoked {
		t.Fatal("existing SSE did not revoke", scanner.Err())
	}
	response.Body.Close()
	asRow(t, request(api, "PUT", base+"/presence/"+memberClient, beat, memberCookie, memberCSRF), 401)
	current := asRow(t, request(api, "GET", base+"/collaboration?branchId="+proj.BranchID, nil, cookie, ""), 200)
	for _, raw := range current["participants"].([]any) {
		if domain.DecodeRow(raw)["clientId"] == memberClient {
			t.Fatal("revoked member still shown online")
		}
	}
	audit := asRow(t, request(api, "GET", base+"/collaboration/audit?after=0", nil, cookie, ""), 200)
	encoded, _ := json.Marshal(audit)
	if strings.Contains(string(encoded), data.Hash("editor-client")) {
		t.Fatal("client secret in audit")
	}
}

func TestCollaborationStreamFailureDistinguishesRevocation(t *testing.T) {
	if kind, _ := collaborationStreamError(errors.New("temporary storage unavailable")); kind != "unavailable" {
		t.Fatal("dependency failure claimed revoked membership")
	}
	if kind, _ := collaborationStreamError(domain.E("unauthenticated", "expired")); kind != "access-revoked" {
		t.Fatal("session expiry did not revoke")
	}
}

// Executed only in a separate test process. It uses the production router and
// the parent's isolated PostgreSQL schema; no test-only authorization exists.
func TestCollaborationProcessFixture(t *testing.T) {
	if os.Getenv("ORAFO_COLLAB_CHILD") != "1" {
		return
	}
	cfg, e := pgxpool.ParseConfig(os.Getenv("ORAFO_COLLAB_CHILD_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	schema := os.Getenv("ORAFO_COLLAB_CHILD_SCHEMA")
	if !strings.HasPrefix(schema, "http_") || len(schema) != 13 {
		t.Fatal("child requires isolated HTTP test schema")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	store := &data.Store{Pool: pool}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	fmt.Println("COLLAB_READY " + listener.Addr().String())
	if e = http.Serve(listener, New(store, &assets.Service{Store: store, Root: t.TempDir()})); e != nil {
		t.Fatal(e)
	}
}

func TestHTTPCollaborationKilledProcessPreservesFenceAndUnknownReceipt(t *testing.T) {
	_, store := testAPI(t)
	ctx := context.Background()
	ss, e := store.Setup(ctx, "process-owner", "process-test-password")
	if e != nil {
		t.Fatal(e)
	}
	p := ss.Principal
	proj, e := store.CreateProject(ctx, p, "隔离进程重启", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	start := func() (string, func()) {
		t.Helper()
		exe, e := os.Executable()
		if e != nil {
			t.Fatal(e)
		}
		child := exec.Command(exe, "-test.run=^TestCollaborationProcessFixture$")
		child.Env = append(os.Environ(), "ORAFO_COLLAB_CHILD=1", "ORAFO_COLLAB_CHILD_DSN="+store.Pool.Config().ConnString(), "ORAFO_COLLAB_CHILD_SCHEMA="+store.Pool.Config().ConnConfig.RuntimeParams["search_path"])
		stdout, e := child.StdoutPipe()
		if e != nil {
			t.Fatal(e)
		}
		if e = child.Start(); e != nil {
			t.Fatal(e)
		}
		stopped := false
		stop := func() {
			if !stopped {
				stopped = true
				child.Process.Kill()
				child.Wait()
			}
		}
		t.Cleanup(stop)
		ready := make(chan string, 1)
		go func() {
			scan := bufio.NewScanner(stdout)
			for scan.Scan() {
				if strings.HasPrefix(scan.Text(), "COLLAB_READY ") {
					ready <- strings.TrimPrefix(scan.Text(), "COLLAB_READY ")
					return
				}
			}
			ready <- ""
		}()
		select {
		case addr := <-ready:
			if addr == "" {
				t.Fatal("child did not start")
			}
			return "http://" + addr, stop
		case <-time.After(10 * time.Second):
			stop()
			t.Fatal("child start timed out")
		}
		return "", stop
	}
	call := func(base, method, path string, body any, want int) domain.Row {
		t.Helper()
		encoded, _ := json.Marshal(body)
		req, e := http.NewRequest(method, base+"/api/v1"+path, strings.NewReader(string(encoded)))
		if e != nil {
			t.Fatal(e)
		}
		req.AddCookie(&http.Cookie{Name: "orafo_session", Value: ss.Token})
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", ss.CSRFToken)
		client := &http.Client{Timeout: 5 * time.Second}
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		var row domain.Row
		if e = json.NewDecoder(res.Body).Decode(&row); e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != want {
			t.Fatalf("%s: %d %+v", path, res.StatusCode, row)
		}
		return row
	}
	base, kill := start()
	prefix := "/projects/" + proj.ID
	clientID, secret, token := domain.ID(), data.Hash(domain.ID()), data.Hash(domain.ID())
	call(base, "PUT", prefix+"/presence/"+clientID, domain.Row{"clientToken": secret, "branchId": proj.BranchID, "sequence": 1, "state": domain.Row{"surface": "canvas", "activity": "viewing", "selection": []string{}}}, 200)
	body := domain.Row{"operationId": domain.ID(), "action": "acquire", "clientId": clientID, "clientToken": secret, "token": token, "expectedGeneration": 0}
	path := prefix + "/edit-leases/timeline/" + proj.TimelineID
	first := call(base, "POST", path, body, 200)
	before := domain.DecodeRow(first["lease"])
	kill()
	base, kill = start()
	defer kill()
	again := call(base, "POST", path, body, 200)
	if again["replayed"] != true || domain.DecodeRow(again["lease"])["generation"] != before["generation"] || domain.DecodeRow(again["proof"])["token"] != token {
		t.Fatal("process kill lost fencing/idempotent proof receipt")
	}
	snapshot := call(base, "GET", prefix+"/collaboration", nil, 200)
	if len(snapshot["participants"].([]any)) != 1 {
		t.Fatal("API restart fabricated/erased a still-live heartbeat")
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE collaboration_clients SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, clientID); e != nil {
		t.Fatal(e)
	}
	snapshot = call(base, "GET", prefix+"/collaboration", nil, 200)
	if len(snapshot["participants"].([]any)) != 0 {
		t.Fatal("process restart kept expired ghost presence")
	}
	if row := call(base, "POST", path, body, 409); row["code"] != "presence_unavailable" {
		t.Fatal("offline caller recovered live credential", row)
	}
}
