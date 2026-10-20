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

func httpFadesCommand(t *testing.T, f assetSearchHTTPFixture, clip domain.Row, value any) domain.Command {
	c := httpDetachCommand(t, f, clip)
	c.Type = "clip.audio.fades.set"
	c.Payload, _ = json.Marshal(domain.Row{"usageId": clip["id"], "audioFades": value})
	return c
}
func httpFadesMoveToAudio(t *testing.T, f assetSearchHTTPFixture) domain.Row {
	t.Helper()
	snap, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	clip := snap.Clips[0]
	var track string
	for _, r := range snap.Tracks {
		if r["kind"] == "audio" {
			track = domain.String(r, "id")
		}
	}
	body := domain.Row{}
	for _, k := range []string{"id", "entityId", "takeId", "kind", "startTick", "sourceInTick", "durationTick", "playbackRate", "volume", "timebase", "sourceTimebase"} {
		body[k] = clip[k]
	}
	body["trackId"] = track
	c := httpDetachCommand(t, f, clip)
	c.Type = "clip.upsert"
	c.Payload, _ = json.Marshal(body)
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	snap, e = f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	return snap.Clips[0]
}
func TestClipAudioFadesHTTPActualProbeCheckReceiptAndScope(t *testing.T) {
	f := planHTTPFixture(t)
	clip := httpFadesMoveToAudio(t, f)
	usage := domain.String(clip, "id")
	base := "/api/v1/projects/" + f.project.ID
	route := base + "/clips/" + usage + "/audio-fades?branchId=" + f.project.BranchID
	before := programHTTPState(t, f)
	check := asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), 200)
	if check["usageId"] != usage || check["audioFades"] != nil || domain.Number(domain.DecodeRow(check["audio"]), "sampleRate") != 48000 || check["sourceSize"] == nil || check["trackMuted"] != false {
		t.Fatal(check)
	}
	if !reflect.DeepEqual(before, programHTTPState(t, f)) {
		t.Fatal("readonly check wrote")
	}
	for _, bad := range []string{route + "&branchId=" + f.project.BranchID, route + "&extra=1", strings.Split(route, "?")[0]} {
		asRow(t, request(f.api, "GET", bad, nil, f.cookie, ""), 400)
	}
	asRow(t, request(f.api, "GET", route, nil, nil, ""), 401)
	c := httpFadesCommand(t, f, clip, domain.Row{"fadeInTick": 250, "fadeOutTick": 250})
	receiptRoute := base + "/clips/" + usage + "/audio-fades/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	asRow(t, request(f.api, "GET", receiptRoute, nil, f.cookie, ""), 404)
	asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, "bad"), 403)
	withLease := httpLeaseCommand(t, f.api, f.cookie, f.csrf, c)
	saved := asRow(t, request(f.api, "POST", base+"/commands", withLease, f.cookie, f.csrf), 200)
	state := programHTTPState(t, f)
	receipt := asRow(t, request(f.api, "GET", receiptRoute, nil, f.cookie, ""), 200)
	fades := domain.DecodeRow(receipt["audioFades"])
	if receipt["commandId"] != c.CommandID || receipt["type"] != "clip.audio.fades.set" || receipt["durationTick"] != float64(1000) || fades["basisDurationTick"] != float64(1000) || fades["offsetTick"] != float64(0) || domain.DecodeRow(receipt["result"])["projectRevision"] != saved["projectRevision"] {
		t.Fatal(receipt)
	}
	if !reflect.DeepEqual(state, programHTTPState(t, f)) {
		t.Fatal("GET recovery wrote")
	}
	if asRow(t, request(f.api, "POST", base+"/commands", withLease, f.cookie, f.csrf), 200)["replayed"] != true {
		t.Fatal("lost idempotency")
	}
	asRow(t, request(f.api, "GET", strings.Replace(receiptRoute, usage, domain.ID(), 1), nil, f.cookie, ""), 404)
	invite := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "fade-reader", "password": "fade-reader-password"}, nil, "")
	asRow(t, joined, 201)
	asRow(t, request(f.api, "GET", receiptRoute, nil, joined.Result().Cookies()[0], ""), 404)
}
func TestClipAudioFadesHTTPMissingAudioAndCorruptSource(t *testing.T) {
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
			b, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			asset := f.upload(t, "真实源.mp4", string(b))
			f = planHTTPAsset(t, f, asset)
			clip := httpFadesMoveToAudio(t, f)
			status, code := 422, "audio_fades_no_audio"
			if kind == "corrupt" {
				original, e := f.api.Assets.Resolve(context.Background(), f.actor, asset.ID)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(original, []byte("isolated bad source"), 0600); e != nil {
					t.Fatal(e)
				}
				status, code = 409, "checksum_mismatch"
			}
			before := programHTTPState(t, f)
			base := "/api/v1/projects/" + f.project.ID
			route := base + "/clips/" + domain.String(clip, "id") + "/audio-fades?branchId=" + f.project.BranchID
			got := asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), status)
			if got["code"] != code {
				t.Fatal(got)
			}
			c := httpFadesCommand(t, f, clip, domain.Row{"fadeInTick": 250, "fadeOutTick": 250})
			got = asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, f.csrf), status)
			if got["code"] != code {
				t.Fatal(got)
			}
			if !reflect.DeepEqual(before, programHTTPState(t, f)) {
				t.Fatal("probe failure wrote")
			}
		})
	}
}
