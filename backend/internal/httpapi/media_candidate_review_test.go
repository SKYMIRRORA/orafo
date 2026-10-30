package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func mediaReviewWAV(frequency float64) []byte {
	const count = 8000
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+count*2))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(count*2))
	for i := 0; i < count; i++ {
		_ = binary.Write(&b, binary.LittleEndian, int16(math.Sin(2*math.Pi*frequency*float64(i)/8000)*2000))
	}
	return b.Bytes()
}

func TestMediaCandidateReviewHTTPActualWAVPlayerAndOriginalTimelineCommand(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "媒体人审HTTP作者", "password": "owned-media-review-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), UserID: domain.String(domain.DecodeRow(session["user"]), "id"), Role: "owner"}
	pr, e := store.CreateProject(ctx, p, "媒体候选原使用位置", "audio", "")
	if e != nil {
		t.Fatal(e)
	}
	entity := domain.ID()
	command := func(kind string, payload domain.Row, revs map[string]int64) domain.Command {
		raw, _ := json.Marshal(payload)
		id := domain.ID()
		return domain.Command{CommandID: id, Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: revs, Payload: raw, CorrelationID: id}
	}
	create := command("entity.create", domain.Row{"id": entity, "type": "shot", "title": "原配音", "content": "合成测试音频，不替代人类听感验收", "properties": domain.Row{}}, nil)
	asRow(t, request(api, "POST", "/api/v1/projects/"+pr.ID+"/commands", create, cookie, csrf), 200)
	_, oldTake, e := api.Assets.RegisterOperationInBranch(ctx, p, pr.ID, pr.BranchID, entity, domain.ID(), "old.wav", "audio/wav", bytes.NewReader(mediaReviewWAV(220)))
	if e != nil {
		t.Fatal(e)
	}
	newAsset, newTake, e := api.Assets.RegisterOperationInBranch(ctx, p, pr.ID, pr.BranchID, entity, domain.ID(), "new.wav", "audio/wav", bytes.NewReader(mediaReviewWAV(440)))
	if e != nil {
		t.Fatal(e)
	}
	snap, e := store.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	track := ""
	for _, r := range snap.Tracks {
		if r["kind"] == "audio" {
			track = domain.String(r, "id")
			break
		}
	}
	if track == "" {
		t.Fatal("audio track missing")
	}
	usage, other := domain.ID(), domain.ID()
	for i, id := range []string{usage, other} {
		c := command("clip.upsert", domain.Row{"id": id, "entityId": entity, "takeId": oldTake.ID, "kind": "media", "trackId": track, "startTick": i * 2000, "sourceInTick": 0, "durationTick": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}, nil)
		bound := httpLeaseCommand(t, api, cookie, csrf, c)
		asRow(t, request(api, "POST", "/api/v1/projects/"+pr.ID+"/commands", bound, cookie, csrf), 200)
		// Setup is a real independent browser client. Inspect and explicitly
		// release only its own exact proofs before handing the fixture to UI;
		// never steal or force-acquire the fixture's still-live lease.
		raw, _ := json.Marshal(bound["editLeases"])
		var proofs []domain.EditLeaseProof
		if e = json.Unmarshal(raw, &proofs); e != nil {
			t.Fatal(e)
		}
		for _, proof := range proofs {
			path := "/api/v1/projects/" + pr.ID + "/edit-leases/" + proof.ResourceKind + "/" + proof.ResourceID
			current := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
			if domain.String(current, "clientId") != proof.ClientID || int64(domain.Number(current, "generation")) != proof.Generation {
				t.Fatal("setup proof no longer owns lease; no forced release")
			}
			secret := data.Hash("http-fixture-client:" + cookie.Value + ":" + pr.ID + ":" + pr.BranchID)
			asRow(t, request(api, "POST", path, domain.Row{"operationId": domain.ID(), "action": "release", "clientId": proof.ClientID, "clientToken": secret, "token": proof.Token, "expectedGeneration": proof.Generation}, cookie, csrf), 200)
			after := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
			if domain.String(after, "clientId") != "" {
				t.Fatal("setup lease remained held")
			}
		}
	}
	base := "/api/v1/projects/" + pr.ID + "/media-candidate-reviews"
	query := "?branchId=" + pr.BranchID + "&usageId=" + usage + "&takeId=" + newTake.ID
	rr := request(api, "GET", base+"/source"+query, nil, cookie, "")
	asRow(t, rr, 200)
	var source data.MediaCandidateSource
	if e = json.Unmarshal(rr.Body.Bytes(), &source); e != nil {
		t.Fatal(e)
	}
	if source.Pin.SHA256 != newAsset.SHA256 || source.Pin.DurationMS != 1000 || source.Pin.TakeID != newTake.ID {
		t.Fatal(source)
	}
	d := domain.MediaCandidateReview{SchemaVersion: 1, Source: source.Pin, Window: domain.MediaReviewWindow{Kind: "range", StartTick: 200, EndTick: 800, Timebase: 1000}, Playback: domain.MediaReviewPlayback{Coverage: []domain.MediaReviewCoverage{}}, Picture: domain.MediaReviewObservation{State: "not_reviewed"}, Sound: domain.MediaReviewObservation{State: "uncertain", Text: "此HTTP阶段尚未播放"}, Decision: "needs_changes", Issues: []string{"尚待本人听审"}, Confirmed: true, Reason: "保留明确未完成状态"}
	id := domain.ID()
	save := command(domain.MediaCandidateReviewSaveCommand, domain.Row{"id": id, "document": d}, map[string]int64{id: 0})
	asRow(t, request(api, "POST", "/api/v1/projects/"+pr.ID+"/commands", save, cookie, csrf), 200)
	asRow(t, request(api, "GET", base+"/commands/"+save.CommandID+"?branchId="+pr.BranchID, nil, cookie, ""), 200)
	asRow(t, request(api, "GET", base+"/source"+query, nil, nil, ""), 401)
	// The source route verifies actual bytes rather than trusting the DB SHA.
	path, e := api.Assets.Path(newAsset.StorageKey)
	if e != nil {
		t.Fatal(e)
	}
	original, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	changed := append([]byte(nil), original...)
	changed[len(changed)-1] ^= 1
	if e = os.WriteFile(path, changed, 0600); e != nil {
		t.Fatal(e)
	}
	if bad := request(api, "GET", base+"/source"+query, nil, cookie, ""); bad.Code < 400 {
		t.Fatal("changed file passed", bad.Body.String())
	}
	if e = os.WriteFile(path, original, 0600); e != nil {
		t.Fatal(e)
	}
	if os.Getenv("ORAFO_MEDIA_REVIEW_BROWSER_TEST") != "1" {
		return
	}
	directory := os.Getenv("ORAFO_MEDIA_REVIEW_BROWSER_OUTPUT")
	if directory == "" {
		directory = t.TempDir()
	}
	if e = os.MkdirAll(directory, 0700); e != nil {
		t.Fatal(e)
	}
	runner, _ := filepath.Abs(filepath.Join("..", "..", "..", "e2e", "media-candidate-review-http.mjs"))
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
			t.Fatalf("media review browser: %v\n%s", e, out)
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
	node(domain.Row{"action": "browser", "directory": directory, "baseURL": server.URL, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value}, "session": session, "scope": domain.Row{"projectId": pr.ID, "branchId": pr.BranchID, "usageId": usage, "takeId": oldTake.ID}, "newTakeId": newTake.ID})
	snap, e = store.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, c := range snap.Clips {
		if c["id"] == usage && (c["takeId"] != newTake.ID || domain.Number(c, "sourceInTick") != 200 || domain.Number(c, "durationTick") != 1000) {
			t.Fatal("actual original usage not replaced", c)
		}
		if c["id"] == other && c["takeId"] != oldTake.ID {
			t.Fatal("other usage changed", c)
		}
	}
	var count, runs int
	if e = store.Pool.QueryRow(ctx, `SELECT count(*) FROM clip_replacement_plans WHERE clip_id=$1 AND old_take_id=$2 AND new_take_id=$3`, usage, oldTake.ID, newTake.ID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	if e = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 0 {
		t.Fatal(runs, e)
	}
}
