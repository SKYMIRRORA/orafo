package httpapi

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func httpDetachCommand(t *testing.T, f assetSearchHTTPFixture, clip domain.Row) domain.Command {
	t.Helper()
	snap, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	revs := map[string]int64{domain.String(clip, "id"): int64(domain.Number(clip, "revision"))}
	for _, tr := range snap.Tracks {
		if tr["id"] == clip["trackId"] {
			revs[domain.String(tr, "id")] = int64(domain.Number(tr, "revision"))
		}
	}
	payload, _ := json.Marshal(domain.Row{"usageId": clip["id"]})
	return domain.Command{CommandID: domain.ID(), Type: "clip.audio.detach", SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{domain.String(clip, "entityId")}, UsageIDs: []string{domain.String(clip, "id")}}, ExpectedRevisions: revs, Payload: payload, CorrelationID: domain.ID()}
}
func TestClipAudioDetachHTTPActualProbeScopeReceiptAndUnchangedV2(t *testing.T) {
	f := planHTTPFixture(t)
	snap, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	clip := snap.Clips[0]
	usage := domain.String(clip, "id")
	base := "/api/v1/projects/" + f.project.ID
	route := base + "/clips/" + usage + "/audio-detach?branchId=" + f.project.BranchID
	before := programHTTPState(t, f)
	check := asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), 200)
	if check["type"] != "clip.audio.detach.check" || check["usageId"] != usage || domain.Number(domain.DecodeRow(check["audio"]), "sampleRate") != 48000 || domain.Number(check, "usageRevision") != 1 {
		t.Fatal(check)
	}
	if !reflect.DeepEqual(before, programHTTPState(t, f)) {
		t.Fatal("preflight wrote business data")
	}
	for _, bad := range []string{route + "&branchId=" + f.project.BranchID, route + "&audio=1", strings.Split(route, "?")[0]} {
		asRow(t, request(f.api, "GET", bad, nil, f.cookie, ""), 400)
	}
	asRow(t, request(f.api, "GET", route, nil, nil, ""), 401)
	asRow(t, request(f.api, "GET", strings.Replace(route, usage, domain.ID(), 1), nil, f.cookie, ""), 404)
	oldPlan := getPlanHTTP(t, f).Plan
	c := httpDetachCommand(t, f, clip)
	receiptRoute := base + "/clips/" + usage + "/audio-detach/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	asRow(t, request(f.api, "GET", receiptRoute, nil, f.cookie, ""), 404)
	asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, "bad-csrf"), 403)
	withLease := httpLeaseCommand(t, f.api, f.cookie, f.csrf, c)
	asRow(t, request(f.api, "POST", base+"/commands", withLease, f.cookie, f.csrf), 200)
	receipt := asRow(t, request(f.api, "GET", receiptRoute, nil, f.cookie, ""), 200)
	audio := domain.String(receipt, "audioUsageId")
	if !domain.ValidID(audio) || !domain.ValidID(domain.String(receipt, "audioTrackId")) || receipt["commandId"] != c.CommandID || domain.Number(receipt, "originalVolume") != 1 {
		t.Fatal(receipt)
	}
	if asRow(t, request(f.api, "POST", base+"/commands", withLease, f.cookie, f.csrf), 200)["replayed"] != true {
		t.Fatal("retry duplicated split")
	}
	fresh := getPlanHTTP(t, f).Plan
	if fresh.SchemaVersion != 2 || len(fresh.Usages) != 2 || len(fresh.Audio.Contributors) != 2 || len(fresh.Visuals) != 1 {
		t.Fatal("renderer identity/routing changed", fresh.Audio, fresh.Visuals)
	}
	for _, contributor := range fresh.Audio.Contributors {
		if contributor.UsageID == audio && contributor.GainLinear != 1 || contributor.UsageID == usage && contributor.GainLinear != 0 {
			t.Fatal("incorrect contributor gains", fresh.Audio)
		}
	}
	if !reflect.DeepEqual(fresh.Sources, oldPlan.Sources) {
		t.Fatal("changed audio source")
	}
	asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), 422)
	inv := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inv["token"], "name": "detach-reader", "password": "detach-reader-password"}, nil, "")
	asRow(t, joined, 201)
	asRow(t, request(f.api, "GET", receiptRoute, nil, joined.Result().Cookies()[0], ""), 404)
	asRow(t, request(f.api, "GET", strings.Replace(receiptRoute, usage, audio, 1), nil, f.cookie, ""), 404)
	asRow(t, request(f.api, "GET", receiptRoute, nil, nil, ""), 401)
}
func TestClipAudioDetachHTTPNoAudioAndOriginalHashFailClosed(t *testing.T) {
	for _, kind := range []string{"no-audio", "corrupt"} {
		t.Run(kind, func(t *testing.T) {
			f := newAssetSearchHTTPFixture(t)
			t.Cleanup(f.api.Media.Close)
			file := filepath.Join(t.TempDir(), "video.mp4")
			args := []string{"-v", "error", "-f", "lavfi", "-i", "color=red:s=160x160:r=25:d=1"}
			if kind == "corrupt" {
				args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1", "-c:a", "aac")
			}
			args = append(args, "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-t", "1", file)
			if b, e := exec.Command("ffmpeg", args...).CombinedOutput(); e != nil {
				t.Fatal(e, string(b))
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			asset := f.upload(t, "真实检查.mp4", string(raw))
			f = planHTTPAsset(t, f, asset)
			snap, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
			if e != nil {
				t.Fatal(e)
			}
			clip := snap.Clips[0]
			wantStatus, code := 422, "audio_detach_no_audio"
			if kind == "corrupt" {
				original, e := f.api.Assets.Resolve(context.Background(), f.actor, asset.ID)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(original, []byte("damaged isolated fixture"), 0600); e != nil {
					t.Fatal(e)
				}
				wantStatus = 409
				code = "checksum_mismatch"
			}
			before := programHTTPState(t, f)
			route := "/api/v1/projects/" + f.project.ID + "/clips/" + domain.String(clip, "id") + "/audio-detach?branchId=" + f.project.BranchID
			body := asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), wantStatus)
			if body["code"] != code {
				t.Fatal(body)
			}
			c := httpDetachCommand(t, f, clip)
			body = asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), wantStatus)
			if body["code"] != code {
				t.Fatal(body)
			}
			if !reflect.DeepEqual(before, programHTTPState(t, f)) {
				t.Fatal("probe rejection committed partial command")
			}
		})
	}
}

func TestClipAudioDetachProbeCancellationAndSourceBudget(t *testing.T) {
	f := planHTTPFixture(t)
	snapshot, err := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	before := programHTTPState(t, f)
	asset := snapshot.Assets[0]
	probeAsset := domain.Row{"id": asset["id"], "project_id": asset["projectId"], "sha256": asset["sha256"], "size": asset["size"], "mime_type": asset["mimeType"]}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if stream, err := f.api.Media.ProbeClipAudioDetach(ctx, f.actor, probeAsset, nil); err == nil || stream.Type != "" {
		t.Fatal("cancelled probe returned audio", stream, err)
	}
	probeAsset["size"] = int64(4<<30) + 1
	if stream, err := f.api.Media.ProbeClipAudioDetach(context.Background(), f.actor, probeAsset, nil); err == nil || !strings.Contains(err.Error(), "原件大小") || stream.Type != "" {
		t.Fatal("over-budget source returned audio", stream, err)
	}
	if !reflect.DeepEqual(before, programHTTPState(t, f)) {
		t.Fatal("cancelled or over-budget probe wrote business state")
	}
}
