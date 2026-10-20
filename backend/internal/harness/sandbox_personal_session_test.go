package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
)

// Inspection is a shared project operation. Its public identity must not link
// the project report back to the producer's private conversation.
func TestSandboxPGPersonalChildSharedHTTPDoesNotExposePrivateConversation(t *testing.T) {
	a, driver, in, scope := sandboxDBFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	poolConfig := a.Repo.Pool.Config()
	poolConfig.MaxConns = 1
	singleConnection, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(singleConnection.Close)
	a.Repo.Pool = singleConnection
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}
	privateText := "OWNER_ONLY_INSPECTION_NOTE_" + uuid.NewString()
	conversation, parent := personalTestTurn(t, a, p, "检查当前项目素材的视频和配音。"+privateText, in.ProjectID, in.BranchID, "")
	parent, err = a.Repo.Transition(ctx, parent.ID, Running, "")
	if err != nil || parent.SessionID != conversation.ID {
		t.Fatal("private parent identity", err, parent)
	}
	call := gateway.ToolCall{ID: "shared-inspection-original", Type: "function"}
	call.Function.Name = "sandbox_inspect"
	call.Function.Arguments = string(marshal(map[string]any{"assetIds": in.AssetIDs}))
	type replayResult struct {
		id  string
		err error
	}
	replies := make(chan replayResult, 2)
	var replay sync.WaitGroup
	for i := 0; i < 2; i++ {
		replay.Add(1)
		go func() {
			defer replay.Done()
			message, err := a.executePersonalTool(ctx, parent, call)
			if err != nil {
				replies <- replayResult{err: err}
				return
			}
			var body struct {
				RunID string `json:"runId"`
			}
			err = json.Unmarshal([]byte(message.Content), &body)
			replies <- replayResult{id: body.RunID, err: err}
		}()
	}
	replay.Wait()
	close(replies)
	var childID string
	for reply := range replies {
		if reply.err != nil || reply.id == "" || (childID != "" && childID != reply.id) {
			t.Fatal("concurrent replay changed child identity", reply, childID)
		}
		childID = reply.id
	}
	child, err := a.Repo.Get(ctx, childID)
	if err != nil || child.SandboxInspection == nil || child.PersonalAgent != nil || child.PersonalImageProposalID != "" || child.Modality != "inspection" {
		t.Fatal("inspection was misclassified as a private/image proposal", err, child)
	}
	var associated int
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_inspections WHERE parent_run_id=$1 AND tool_call_id=$2`, parent.ID, call.ID).Scan(&associated); err != nil || associated != 1 {
		t.Fatal("replay must retain one original association", err, associated)
	}
	child, err = a.Repo.Transition(ctx, child.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	// Persist a real lost-reply/resume input before finishing the fake operation,
	// so the HTTP events and inputs surfaces contain actual stored observations.
	driver.lost = true
	result, err := a.SandboxStep(ctx, child.ID)
	if err != nil || result.Outcome != "requires_input" {
		t.Fatal("lost original reply", err, result)
	}
	if _, err = a.Repo.Transition(ctx, child.ID, WaitingInput, result.Reason); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: child.ID, Kind: "resume", ExpectedPlanRevision: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.ApplyInputs(ctx, child.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Transition(ctx, child.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err = a.SandboxStep(ctx, child.ID)
	if err != nil || result.Outcome != "completed" || driver.starts != 1 {
		t.Fatal("original inspection did not publish once", err, result, driver.starts)
	}
	child, err = a.Repo.Transition(ctx, child.ID, Succeeded, "")
	if err != nil {
		t.Fatal(err)
	}
	peer := uuid.NewString()
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'inspection-peer','synthetic-unused')`, peer); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), p.WorkspaceID, peer); err != nil {
		t.Fatal(err)
	}
	service := personalTestService(t, a, p)
	server := httptest.NewServer(service.Handler())
	t.Cleanup(server.Close)
	get := func(route, actor string) (int, []byte) {
		t.Helper()
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+route, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Test-Actor", actor)
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, body
	}
	type surface struct {
		Phase               string `json:"phase"`
		Route               string `json:"route"`
		Status              int    `json:"status"`
		Bytes               int    `json:"bytes"`
		SHA256              string `json:"sha256"`
		Items               *int   `json:"items,omitempty"`
		PrivateConversation bool   `json:"containsPrivateConversation"`
		PrivateParent       bool   `json:"containsPrivateParent"`
		PrivateText         bool   `json:"containsPrivateText"`
	}
	var shared, private []surface
	var failures []string
	phase := "new-child"
	check := func(route string, want int, target *[]surface) []byte {
		t.Helper()
		status, body := get(route, peer)
		view := surface{Phase: phase, Route: route, Status: status, Bytes: len(body), SHA256: sandbox.Sum(body), PrivateConversation: bytes.Contains(body, []byte(conversation.ID)), PrivateParent: bytes.Contains(body, []byte(parent.ID)), PrivateText: bytes.Contains(body, []byte(privateText))}
		for _, key := range []string{"events", "inputs", "attempts"} {
			if strings.HasSuffix(route, "/"+key) && want == 200 {
				var entries []json.RawMessage
				// Events include an additional numeric "after" key, so decode
				// only the collection without weakening the nonempty oracle.
				var object map[string]json.RawMessage
				if json.Unmarshal(body, &object) == nil && json.Unmarshal(object[key], &entries) == nil {
					count := len(entries)
					view.Items = &count
					if key != "attempts" && count == 0 {
						failures = append(failures, phase+": expected persisted "+key)
					}
				} else {
					failures = append(failures, phase+": malformed "+key+" collection")
				}
			}
		}
		*target = append(*target, view)
		if status != want || len(body) == 0 || view.PrivateConversation || view.PrivateParent || view.PrivateText {
			failures = append(failures, fmt.Sprintf("%s %s status=%d privateConversation=%t privateParent=%t privateText=%t", phase, route, status, view.PrivateConversation, view.PrivateParent, view.PrivateText))
		}
		return body
	}
	base := "/runs/" + child.ID
	readShared := func() {
		t.Helper()
		var listed RunListPage
		listBody := check("/runs?projectId="+in.ProjectID+"&branchId="+in.BranchID+"&limit=1", 200, &shared)
		if err := json.Unmarshal(listBody, &listed); err != nil || len(listed.Runs) != 1 || listed.Runs[0].ID != child.ID || listed.Runs[0].SessionID != child.ID {
			failures = append(failures, phase+": shared list must retain original child with its own public session identity")
		}
		var detail Run
		if err := json.Unmarshal(check(base, 200, &shared), &detail); err != nil || detail.ID != child.ID || detail.SessionID != child.ID {
			failures = append(failures, phase+": shared detail must retain original child with its own public session identity")
		}
		for _, suffix := range []string{"/events", "/inputs", "/attempts", "/sandbox", "/sandbox/resources/report", "/sandbox/resources/contact-sheet"} {
			body := check(base+suffix, 200, &shared)
			switch suffix {
			case "/sandbox":
				var status struct {
					Inspection SandboxInspection `json:"inspection"`
				}
				if json.Unmarshal(body, &status) != nil || status.Inspection.State != "succeeded" || len(status.Inspection.Resources) != 2 {
					failures = append(failures, phase+": shared inspection lost actual completed report resources")
				}
			case "/sandbox/resources/report":
				if !json.Valid(body) {
					failures = append(failures, phase+": report is not actual JSON")
				}
			case "/sandbox/resources/contact-sheet":
				config, err := png.DecodeConfig(bytes.NewReader(body))
				if err != nil || config.Width < 1 || config.Height < 1 {
					failures = append(failures, phase+": contact sheet is not actual PNG")
				}
			}
		}
	}
	readShared()
	if child.SessionID != child.ID {
		failures = append(failures, "new inspection must store its stable child ID as public session")
	}
	// Reproduce the actual pre-fix persisted shape, including its original
	// request hash. Peer reads must be safe before the owner happens to replay.
	var rawRequest []byte
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT request FROM sandbox_inspections WHERE run_id=$1`, child.ID).Scan(&rawRequest); err != nil {
		t.Fatal(err)
	}
	var legacyRequest SandboxInspectionRequest
	if err := json.Unmarshal(rawRequest, &legacyRequest); err != nil {
		t.Fatal(err)
	}
	legacyRequest.SessionID = conversation.ID
	legacyRaw := marshal(legacyRequest)
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET session_id=$2,data=jsonb_set(data,'{sessionId}',to_jsonb($2::text)) WHERE id=$1`, child.ID, conversation.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET request=$2,request_hash=$3 WHERE run_id=$1`, child.ID, legacyRaw, sandbox.Sum(legacyRaw)); err != nil {
		t.Fatal(err)
	}
	var originalLegacyStored []byte
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT request FROM sandbox_inspections WHERE run_id=$1`, child.ID).Scan(&originalLegacyStored); err != nil {
		t.Fatal(err)
	}
	phase = "legacy-before-owner-replay"
	readShared()
	for i := 0; i < 2; i++ {
		message, err := a.executePersonalTool(ctx, parent, call)
		var body struct {
			RunID string `json:"runId"`
		}
		if err != nil || json.Unmarshal([]byte(message.Content), &body) != nil || body.RunID != child.ID {
			failures = append(failures, fmt.Sprintf("legacy replay must recover the original child: id=%s err=%v", body.RunID, err))
		}
	}
	legacyRecovered, _, legacyReplayError := a.Repo.CreateSandboxInspection(ctx, parent.Scope, legacyRequest, parent.ID, call.ID)
	if legacyReplayError != nil || legacyRecovered.ID != child.ID {
		failures = append(failures, fmt.Sprintf("a legitimate old-worker session must recover the same child: %v", legacyReplayError))
	}
	phase = "legacy-after-owner-replay"
	readShared()
	canonical := legacyRequest
	canonical.SessionID = child.ID
	negativeReplays := map[string]bool{}
	for _, kind := range []string{"different-tool-call", "different-parent", "different-assets", "unrelated-session", "different-owner", "different-project", "different-branch", "different-workspace"} {
		request, caller, parentID, callID := canonical, parent.Scope, parent.ID, call.ID
		switch kind {
		case "different-tool-call":
			callID = "another-tool-call"
		case "different-parent":
			parentID = uuid.NewString()
		case "different-assets":
			request.AssetIDs = request.AssetIDs[:1]
		case "unrelated-session":
			request.SessionID = uuid.NewString()
		case "different-owner":
			caller.ActorID = peer
		case "different-project":
			request.ProjectID = uuid.NewString()
		case "different-branch":
			request.BranchID = uuid.NewString()
		case "different-workspace":
			caller.WorkspaceID = uuid.NewString()
		}
		_, _, err := a.Repo.CreateSandboxInspection(ctx, caller, request, parentID, callID)
		negativeReplays[kind] = err != nil
		if err == nil {
			failures = append(failures, "changed replay was accepted: "+kind)
		}
	}
	malformedLegacy := legacyRequest
	malformedLegacy.SessionID = uuid.NewString()
	malformedRaw := marshal(malformedLegacy)
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET request=$2,request_hash=$3 WHERE run_id=$1`, child.ID, malformedRaw, sandbox.Sum(malformedRaw)); err != nil {
		t.Fatal(err)
	}
	_, _, malformedError := a.Repo.CreateSandboxInspection(ctx, parent.Scope, canonical, parent.ID, call.ID)
	negativeReplays["malformed-legacy-session"] = malformedError != nil
	if malformedError == nil {
		failures = append(failures, "a fabricated third original session was normalized as a real legacy request")
	}
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET request=$2,request_hash=$3 WHERE run_id=$1`, child.ID, legacyRaw, sandbox.Sum(legacyRaw)); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"/personal/conversations/" + conversation.ID, "/runs/" + parent.ID, "/runs/" + parent.ID + "/events", "/runs/" + parent.ID + "/inputs", "/runs/" + parent.ID + "/attempts"} {
		check(route, 404, &private)
	}
	ownerStatus, ownerBody := get("/runs/"+parent.ID, p.UserID)
	var ownerParent Run
	if ownerStatus != 200 || !bytes.Contains(ownerBody, []byte(privateText)) || json.Unmarshal(ownerBody, &ownerParent) != nil || ownerParent.SessionID != conversation.ID {
		failures = append(failures, "owner must still read the original private parent")
	}
	var retainedRequest []byte
	var retainedHash string
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT request,request_hash FROM sandbox_inspections WHERE run_id=$1`, child.ID).Scan(&retainedRequest, &retainedHash); err != nil {
		t.Fatal(err)
	}
	var retained SandboxInspectionRequest
	if json.Unmarshal(retainedRequest, &retained) != nil || !bytes.Equal(retainedRequest, originalLegacyStored) || retained.SessionID != conversation.ID || retainedHash != sandbox.Sum(legacyRaw) {
		failures = append(failures, "replay rewrote the original legacy request or hash")
	}
	if driver.starts != 1 {
		failures = append(failures, "replay executed inspection again")
	}
	proof := map[string]any{"conversationId": conversation.ID, "parentRunId": parent.ID, "childRunId": child.ID, "newStoredSessionId": child.SessionID, "legacyOriginalRequestRetained": bytes.Equal(retainedRequest, originalLegacyStored) && retainedHash == sandbox.Sum(legacyRaw), "legitimateOldWorkerReplay": legacyReplayError == nil && legacyRecovered.ID == child.ID, "poolMaxConnections": poolConfig.MaxConns, "concurrentReplayCount": 2, "originalAssociationCount": associated, "sandboxDispatchCount": driver.starts, "negativeReplaysRejected": negativeReplays, "imageProposalMarker": child.PersonalImageProposalID, "sharedSurfaces": shared, "privateSurfaces": private, "ownerParentStatus": ownerStatus, "attemptsNote": "Sandbox execution uses sandbox_inspections/operation receipts and creates no runtime_attempts; the attempts HTTP collection is intentionally empty, not a claim about provider-attempt privacy", "failureCount": len(failures)}
	t.Logf("SANDBOX_SESSION_HTTP_PROOF %s", marshal(proof))
	if len(failures) != 0 {
		t.Fatalf("shared inspection private identity boundary: %s", strings.Join(failures, "; "))
	}
}
