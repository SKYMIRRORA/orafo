package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestMediaCandidateRecheckHTTPActualTwoWAVsOriginalCommandAndOptionalBrowser(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "media-recheck-original-owner", "password": "owned-recheck-original-only"}, nil, "")
	ownerSession := asRow(t, setup, 201)
	ownerCookie, ownerCSRF := setup.Result().Cookies()[0], domain.String(ownerSession, "csrfToken")
	p := data.Principal{WorkspaceID: domain.String(domain.DecodeRow(ownerSession["workspace"]), "id"), UserID: domain.String(domain.DecodeRow(ownerSession["user"]), "id"), Role: "owner"}
	if e := store.GrantTier(ctx, p.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	invite := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": "editor", "expiresInHours": 24}, ownerCookie, ownerCSRF), 201)
	accept := request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "media-recheck-independent-editor", "password": "owned-recheck-editor-only"}, nil, "")
	session := asRow(t, accept, 201)
	cookie, csrf := accept.Result().Cookies()[0], domain.String(session, "csrfToken")
	bob := data.Principal{WorkspaceID: p.WorkspaceID, UserID: domain.String(domain.DecodeRow(session["user"]), "id"), Role: "editor"}
	pr, e := store.CreateProject(ctx, p, "真实两份WAV与独立复验", "audio", "")
	if e != nil {
		t.Fatal(e)
	}
	entity, usage := domain.ID(), domain.ID()
	command := func(actor data.Principal, kind string, payload any, expected map[string]int64) domain.Command {
		raw, _ := json.Marshal(payload)
		id := domain.ID()
		return domain.Command{CommandID: id, Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: actor.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: expected, Payload: raw, CorrelationID: id}
	}
	base := "/api/v1/projects/" + pr.ID
	asRow(t, request(api, "POST", base+"/commands", command(p, "entity.create", domain.Row{"id": entity, "type": "shot", "title": "固定原声音问题", "content": "测试声明不当实际听感", "properties": domain.Row{}}, nil), ownerCookie, ownerCSRF), 200)
	_, oldTake, e := api.Assets.RegisterOperationInBranch(ctx, p, pr.ID, pr.BranchID, entity, domain.ID(), "old.wav", "audio/wav", bytes.NewReader(mediaReviewWAV(110)))
	if e != nil {
		t.Fatal(e)
	}
	_, originalTake, e := api.Assets.RegisterOperationInBranch(ctx, p, pr.ID, pr.BranchID, entity, domain.ID(), "original-issue.wav", "audio/wav", bytes.NewReader(mediaReviewWAV(220)))
	if e != nil {
		t.Fatal(e)
	}
	_, candidateTake, e := api.Assets.RegisterOperationInBranch(ctx, p, pr.ID, pr.BranchID, entity, domain.ID(), "explicit-repair.wav", "audio/wav", bytes.NewReader(mediaReviewWAV(440)))
	if e != nil {
		t.Fatal(e)
	}
	snapshot, e := store.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	track := ""
	for _, row := range snapshot.Tracks {
		if row["kind"] == "audio" {
			track = domain.String(row, "id")
			break
		}
	}
	clip := command(p, "clip.upsert", domain.Row{"id": usage, "entityId": entity, "takeId": oldTake.ID, "kind": "media", "trackId": track, "startTick": 0, "sourceInTick": 0, "durationTick": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}, nil)
	bound := httpLeaseCommand(t, api, ownerCookie, ownerCSRF, clip)
	asRow(t, request(api, "POST", base+"/commands", bound, ownerCookie, ownerCSRF), 200)
	// Release only the setup client's own original proofs. A later UI adapter
	// must acquire its own lease through the normal Timeline flow.
	var proofs []domain.EditLeaseProof
	raw, _ := json.Marshal(bound["editLeases"])
	if e = json.Unmarshal(raw, &proofs); e != nil {
		t.Fatal(e)
	}
	for _, proof := range proofs {
		path := base + "/edit-leases/" + proof.ResourceKind + "/" + proof.ResourceID
		secret := data.Hash("http-fixture-client:" + ownerCookie.Value + ":" + pr.ID + ":" + pr.BranchID)
		asRow(t, request(api, "POST", path, domain.Row{"operationId": domain.ID(), "action": "release", "clientId": proof.ClientID, "clientToken": secret, "token": proof.Token, "expectedGeneration": proof.Generation}, ownerCookie, ownerCSRF), 200)
		after := asRow(t, request(api, "GET", path, nil, ownerCookie, ""), 200)
		if domain.String(after, "clientId") != "" {
			t.Fatal("setup retained its own original lease")
		}
	}
	mediaBase := base + "/media-candidate-reviews"
	src, e := store.MediaCandidateSource(ctx, p, pr.ID, pr.BranchID, usage, originalTake.ID)
	if e != nil {
		t.Fatal(e)
	}
	obs := domain.MediaReviewObservationEvidence{Playback: domain.MediaReviewPlayback{Loaded: true, Coverage: []domain.MediaReviewCoverage{{StartTick: 200, EndTick: 800}}}, Picture: domain.MediaReviewObservation{State: "not_reviewed"}, Sound: domain.MediaReviewObservation{State: "observed", Text: "Synthetic human fixture declaration; not subjective listening acceptance"}}
	window := domain.MediaReviewWindow{Kind: "range", StartTick: 200, EndTick: 800, Timebase: 1000}
	original := domain.MediaCandidateReview{SchemaVersion: 1, Source: src.Pin, Window: window, Playback: obs.Playback, Picture: obs.Picture, Sound: obs.Sound, Decision: "needs_changes", Issues: []string{"固定原声音问题，须对应原范围复验"}, Confirmed: true, Reason: "Synthetic original human issue record"}
	originalID := domain.ID()
	originalSave := command(p, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": originalID, "document": original}, map[string]int64{originalID: 0})
	asRow(t, request(api, "POST", base+"/commands", originalSave, ownerCookie, ownerCSRF), 200)
	ref := domain.MediaCandidateReviewUsePin{ID: originalID, Revision: 1, Digest: domain.MediaCandidateReviewDigest(original)}
	q := url.Values{"branchId": {pr.BranchID}, "reviewId": {ref.ID}, "reviewRevision": {"1"}, "reviewDigest": {ref.Digest}, "takeId": {candidateTake.ID}}
	path := mediaBase + "/recheck-source?" + q.Encode()
	read := request(api, "GET", path, nil, cookie, "")
	asRow(t, read, 200)
	if read.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("recheck source cache header")
	}
	var source data.MediaCandidateRecheckSource
	if e = json.Unmarshal(read.Body.Bytes(), &source); e != nil || !source.Independent {
		t.Fatal(source, e)
	}
	asRow(t, request(api, "GET", path, nil, nil, ""), 401)
	asRow(t, request(api, "GET", path+"&unknown=1", nil, cookie, ""), 400)
	d := domain.MediaCandidateReview{SchemaVersion: 1, Source: source.CandidatePin, Window: window, Playback: obs.Playback, Picture: obs.Picture, Sound: obs.Sound, Decision: "usable", Issues: []string{}, Confirmed: true, Reason: "Synthetic independent human declaration, no automatic adoption", Recheck: &domain.MediaCandidateRecheck{OriginalReview: ref, OriginalSnapshot: source.OriginalSnapshot, OriginalObservation: obs, Mapping: domain.MediaReviewRepairMapping{OriginalWindow: window, CandidateWindow: window, Evidence: "Original 0.2-0.8s explicitly maps to candidate 0.2-0.8s"}, Resolutions: []domain.MediaReviewIssueResolution{{IssueID: source.OriginalSnapshot.Issues[0].IssueID, State: "supported", Evidence: "Synthetic human assertion limited to the exact question and fixed range"}}}}
	id := domain.ID()
	save := command(bob, domain.MediaCandidateReviewSaveCommand, domain.Row{"id": id, "document": d}, map[string]int64{id: 0})
	asRow(t, request(api, "POST", base+"/commands", save, cookie, csrf), 200)
	asRow(t, request(api, "GET", mediaBase+"/commands/"+save.CommandID+"?branchId="+pr.BranchID, nil, cookie, ""), 200)
	asRow(t, request(api, "GET", mediaBase+"/commands/"+save.CommandID+"?branchId="+pr.BranchID, nil, ownerCookie, ""), 404)
	view := asRow(t, request(api, "GET", mediaBase+"/"+id+"?branchId="+pr.BranchID, nil, cookie, ""), 200)
	if domain.DecodeRow(view["recheckAssessment"])["status"] != "independently_supported" {
		t.Fatal(view)
	}
	if os.Getenv("ORAFO_MEDIA_RECHECK_BROWSER_TEST") == "1" {
		directory := os.Getenv("ORAFO_MEDIA_RECHECK_BROWSER_OUTPUT")
		if directory == "" {
			directory = t.TempDir()
		}
		if e = os.MkdirAll(directory, 0700); e != nil {
			t.Fatal(e)
		}
		runner, _ := filepath.Abs(filepath.Join("..", "..", "..", "e2e", "media-candidate-recheck-http.mjs"))
		node := func(input domain.Row) {
			t.Helper()
			raw, _ := json.Marshal(input)
			nodeCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
			defer cancel()
			cmd := exec.CommandContext(nodeCtx, "node", runner)
			cmd.WaitDelay = 5 * time.Second
			cmd.Stdin = bytes.NewReader(raw)
			out, e := cmd.CombinedOutput()
			if e != nil {
				t.Fatalf("recheck browser %v\n%s", e, out)
			}
			t.Log(string(out))
		}
		node(domain.Row{"action": "build", "directory": directory})
		mux := http.NewServeMux()
		mux.Handle("/api/v1/", api)
		mux.Handle("/", http.FileServer(http.Dir(directory)))
		server := httptest.NewServer(mux)
		defer server.Close()
		api.AllowedOrigins[server.URL] = true
		node(domain.Row{"action": "browser", "directory": directory, "baseURL": server.URL, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value}, "session": session, "scope": domain.Row{"projectId": pr.ID, "branchId": pr.BranchID, "usageId": usage, "takeId": originalTake.ID}, "candidateTakeId": candidateTake.ID, "originalReviewId": originalID})
	}
	var runs int
	if e = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 0 {
		t.Fatal("human recheck created model runs", runs, e)
	}
}
