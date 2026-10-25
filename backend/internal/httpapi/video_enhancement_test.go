package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestVideoEnhancementHTTPAuthenticationAndCSRF(t *testing.T) {
	t.Setenv("ORAFO_VIDEO_RIFE_BIN", "")
	t.Setenv("ORAFO_VIDEO_ESRGAN_BIN", "")
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "video-owner", "video-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	asRow(t, request(api, "GET", "/api/v1/creative-video/capabilities", nil, nil, ""), 401)
	cap := asRow(t, request(api, "GET", "/api/v1/creative-video/capabilities", nil, cookie, ""), 200)
	items, ok := cap["items"].([]any)
	if !ok || len(items) != 2 || cap["execution"] != "local-media-operation" {
		t.Fatal(cap)
	}
	for _, item := range items {
		row := domain.DecodeRow(item)
		if row["available"] != false || domain.String(row, "reason") == "" {
			t.Fatal(row)
		}
	}
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "视频处理安全验收", "kind": "blank"}, cookie, ss.CSRFToken), 201)
	projectID := domain.String(project, "id")
	base := "/api/v1/projects/" + projectID + "/video-enhancements"
	in := domain.Row{"operationId": domain.ID(), "branchId": domain.String(project, "branchId"), "sourceAssetId": domain.ID(), "kind": "video-smoothing", "targetFps": 60}
	asRow(t, request(api, "POST", base+"/prepare", in, nil, ""), 401)
	asRow(t, request(api, "POST", base+"/prepare", in, cookie, ""), 403)
	in["shell"] = "arbitrary-command"
	asRow(t, request(api, "POST", base+"/prepare", in, cookie, ss.CSRFToken), 400)
	delete(in, "shell")
	for _, suffix := range []string{"/" + domain.ID() + "/execute", "/" + domain.ID() + "/cancel"} {
		asRow(t, request(api, "POST", base+suffix, domain.Row{"branchId": in["branchId"]}, cookie, ""), 403)
	}
	asRow(t, request(api, "GET", base+"/"+domain.ID()+"?branchId="+domain.String(project, "branchId"), nil, nil, ""), 401)
}

// Full real HTTP+PostgreSQL+asset-registration proof, separately opt-in from
// deterministic tests. No paid provider is used and outputs remain unselected.
func TestVideoEnhancementHTTPRealEngines(t *testing.T) {
	if os.Getenv("ORAFO_VIDEO_ENHANCEMENT_LIVE") != "1" {
		t.Skip("explicit real local AI engine validation flag required")
	}
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "video-live-owner", "video-live-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	cap := asRow(t, request(api, "GET", "/api/v1/creative-video/capabilities", nil, cookie, ""), 200)
	for _, item := range cap["items"].([]any) {
		if domain.DecodeRow(item)["available"] != true {
			t.Fatalf("real engine not ready: %+v", item)
		}
	}
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "真实本地AI视频处理验收", "kind": "blank"}, cookie, ss.CSRFToken), 201)
	projectID, branch := domain.String(project, "id"), domain.String(project, "branchId")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	source := filepath.Join(t.TempDir(), "source.mp4")
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=32x32:rate=10:duration=0.4", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=0.4", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", source)
	if b, er := cmd.CombinedOutput(); er != nil {
		t.Fatalf("source clip: %v %s", er, b)
	}
	f, e := os.Open(source)
	if e != nil {
		t.Fatal(e)
	}
	asset, _, e := api.Assets.RegisterOperationInBranch(t.Context(), ss.Principal, projectID, branch, "", domain.ID(), "原片.mp4", "video/mp4", f)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"video-smoothing", "video-upscaler"} {
		t.Run(kind, func(t *testing.T) {
			base := "/api/v1/projects/" + projectID + "/video-enhancements"
			id := domain.ID()
			in := domain.Row{"operationId": id, "branchId": branch, "sourceAssetId": asset.ID, "kind": kind}
			if kind == "video-smoothing" {
				in["targetFps"] = 60
			} else {
				in["scale"] = 2
			}
			prepared := asRow(t, request(api, "POST", base+"/prepare", in, cookie, ss.CSRFToken), 200)
			if prepared["state"] != "prepared" {
				t.Fatal(prepared)
			}
			path := base + "/" + id
			approval := domain.Row{"branchId": branch, "expectedDigest": prepared["digest"]}
			completed := asRow(t, request(api, "POST", path+"/execute", approval, cookie, ss.CSRFToken), 200)
			if completed["state"] != "succeeded" {
				t.Fatal(completed)
			}
			output := domain.DecodeRow(completed["output"])
			got := asRow(t, request(api, "GET", path+"?branchId="+branch, nil, cookie, ""), 200)
			if domain.DecodeRow(got["output"])["assetId"] != output["assetId"] {
				t.Fatal("GET changed output")
			}
			again := asRow(t, request(api, "POST", path+"/execute", approval, cookie, ss.CSRFToken), 200)
			if domain.DecodeRow(again["output"])["takeId"] != output["takeId"] {
				t.Fatal("same ID re-executed")
			}
			snap, e := store.SnapshotBranch(t.Context(), ss.Principal, projectID, branch)
			if e != nil {
				t.Fatal(e)
			}
			for _, take := range snap.Takes {
				if take["selected"] == true {
					t.Fatal("AI result automatically selected", take)
				}
			}
			// Recreate the exact crash gap after DB import, before local success.
			receipt := filepath.Join(api.Assets.Root, "operations", "video-enhancement", ss.Principal.WorkspaceID, ss.Principal.UserID, id, "receipt.json")
			raw, e := os.ReadFile(receipt)
			if e != nil {
				t.Fatal(e)
			}
			var lost domain.Row
			if e = json.Unmarshal(raw, &lost); e != nil {
				t.Fatal(e)
			}
			lost["state"] = "unknown"
			delete(lost, "output")
			raw, _ = json.Marshal(lost)
			if e = os.WriteFile(receipt, raw, 0600); e != nil {
				t.Fatal(e)
			}
			recovered := asRow(t, request(api, "GET", path+"?branchId="+branch, nil, cookie, ""), 200)
			if recovered["state"] != "succeeded" || domain.DecodeRow(recovered["output"])["assetId"] != output["assetId"] {
				t.Fatal("crash recovery did not find exact imported candidate", recovered)
			}
			after, e := store.SnapshotBranch(t.Context(), ss.Principal, projectID, branch)
			if e != nil || len(after.Takes) != len(snap.Takes) || len(after.Assets) != len(snap.Assets) {
				t.Fatal("GET recovery mutated project", e)
			}
			t.Logf("real HTTP %s: operation=%s asset=%s take=%s; same-ID replay and import-before-receipt crash recovered without new media", kind, id, output["assetId"], output["takeId"])
		})
	}
}
