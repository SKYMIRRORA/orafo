package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func TestUgcLipsyncHTTPAuthenticationAndCSRF(t *testing.T) {
	t.Setenv("ORAFO_UGC_LIPSYNC_PYTHON", "")
	t.Setenv("ORAFO_UGC_LIPSYNC_SCRIPT", "")
	t.Setenv("ORAFO_UGC_LIPSYNC_MODELS", "")
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "ugc-owner", "ugc-owner-test-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	asRow(t, request(api, "GET", "/api/v1/ugc-lipsync/capabilities", nil, nil, ""), 401)
	cap := asRow(t, request(api, "GET", "/api/v1/ugc-lipsync/capabilities", nil, cookie, ""), 200)
	if cap["available"] != false || domain.String(cap, "reason") == "" || cap["execution"] != "local-media-operation" || domain.DecodeRow(cap["limits"])["maxDurationMs"] != float64(10000) {
		t.Fatal(cap)
	}
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "口型安全验收", "kind": "blank"}, cookie, ss.CSRFToken), 201)
	base := "/api/v1/projects/" + domain.String(project, "id") + "/ugc-lipsync"
	in := domain.Row{"operationId": domain.ID(), "branchId": domain.String(project, "branchId"), "videoAssetId": domain.ID(), "audioAssetId": domain.ID()}
	asRow(t, request(api, "POST", base+"/prepare", in, nil, ""), 401)
	asRow(t, request(api, "POST", base+"/prepare", in, cookie, ""), 403)
	in["shell"] = "arbitrary-command"
	asRow(t, request(api, "POST", base+"/prepare", in, cookie, ss.CSRFToken), 400)
	for _, suffix := range []string{"/execute", "/cancel"} {
		asRow(t, request(api, "POST", base+"/"+domain.ID()+suffix, domain.Row{"branchId": in["branchId"]}, cookie, ""), 403)
	}
	asRow(t, request(api, "GET", base+"/"+domain.ID()+"?branchId="+domain.String(project, "branchId"), nil, nil, ""), 401)
}

func ugcHTTPSourceFiles(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	video, audio := filepath.Join(dir, "source.mp4"), filepath.Join(dir, "speech.wav")
	for _, args := range [][]string{
		{"-v", "error", "-nostdin", "-f", "lavfi", "-i", "testsrc2=size=256x256:rate=25:duration=0.4", "-an", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", video},
		{"-v", "error", "-nostdin", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=16000:duration=0.4", "-c:a", "pcm_s16le", audio},
	} {
		if raw, e := exec.Command("ffmpeg", args...).CombinedOutput(); e != nil {
			t.Fatalf("local media fixture: %v %s", e, raw)
		}
	}
	return video, audio
}

// This uses real PG, imports and original asset.import transactions. The test
// checks the publication fence only; its testsrc2 clip is not neural evidence.
func TestUgcLipsyncPublicationRealPostgresSourceFence(t *testing.T) {
	api, store := testAPI(t)
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip("ffmpeg required for real media imports")
	}
	ss, e := store.Setup(t.Context(), "ugc-publication-owner", "ugc-publication-test-password")
	if e != nil {
		t.Fatal(e)
	}
	p := ss.Principal
	project, e := store.CreateProject(t.Context(), p, "口型发布栅栏验收", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	videoFile, audioFile := ugcHTTPSourceFiles(t)
	importSource := func(file, name, mime string) (domain.Asset, domain.Take) {
		f, e := os.Open(file)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		a, take, e := api.Assets.RegisterOperationInBranch(t.Context(), p, project.ID, project.BranchID, "", domain.ID(), name, mime, f)
		if e != nil {
			t.Fatal(e)
		}
		return a, take
	}
	video, videoTake := importSource(videoFile, "原视频.mp4", "video/mp4")
	audio, audioTake := importSource(audioFile, "原声音.wav", "audio/wav")
	snap, e := store.SnapshotBranch(t.Context(), p, project.ID, project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	pin := func(asset domain.Asset, take domain.Take) media.UgcLipsyncSource {
		var entityRev, takeRev int64
		for _, r := range snap.Entities {
			if domain.String(r, "id") == take.EntityID {
				entityRev = int64(domain.Number(r, "revision"))
			}
		}
		for _, r := range snap.Takes {
			if domain.String(r, "id") == take.ID {
				takeRev = int64(domain.Number(r, "revision"))
			}
		}
		return media.UgcLipsyncSource{ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, EntityID: take.EntityID, EntityRevision: entityRev, TakeID: take.ID, TakeRevision: takeRev, AssetID: asset.ID, SHA256: asset.SHA256, Size: asset.Size, MIMEType: asset.MimeType}
	}
	v, a := pin(video, videoTake), pin(audio, audioTake)
	convert := func(s media.UgcLipsyncSource) data.UgcLipsyncPublicationSource {
		return data.UgcLipsyncPublicationSource{AssetID: s.AssetID, TakeID: s.TakeID, EntityID: s.EntityID, SHA256: s.SHA256, MIMEType: s.MIMEType, EntityRevision: s.EntityRevision, TakeRevision: s.TakeRevision, Size: s.Size}
	}
	for _, tc := range []struct {
		name           string
		noProof        bool
		withdraw       string
		alter          bool
		paused         bool
		actualRevision bool
		wantOK         bool
	}{
		{name: "ordinary-import-without-ugc-tag", wantOK: true},
		{name: "forged-json-without-capability", noProof: true},
		{name: "video-withdrawn", withdraw: video.ID},
		{name: "audio-withdrawn", withdraw: audio.ID},
		{name: "fixed-revision-mismatch", alter: true},
		{name: "source-take-edited-after-preflight", actualRevision: true},
		{name: "project-paused-after-preflight", paused: true},
		{name: "exact-original-sources", wantOK: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			id := domain.ID()
			digest := domain.RenderDigest(id)
			provenance := domain.Row{"tool": "ugc-lipsync", "operationDigest": digest, "profileDigest": digest, "ugcLipsyncVideo": v, "ugcLipsyncAudio": a, "automaticallyAdopted": false}
			proof := data.UgcLipsyncPublication{OperationID: id, Digest: digest, ProfileDigest: digest, ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Video: convert(v), Audio: convert(a)}
			if tc.alter {
				proof.Audio.TakeRevision++
			}
			if tc.name == "ordinary-import-without-ugc-tag" {
				provenance = nil
			} else if !tc.noProof {
				ctx = data.WithUgcLipsyncPublication(ctx, proof)
			}
			if tc.withdraw != "" {
				if _, e := store.Pool.Exec(t.Context(), `INSERT INTO asset_trash(asset_id,workspace_id,trashed,revision,updated_by) VALUES($1,$2,true,1,$3) ON CONFLICT(asset_id) DO UPDATE SET trashed=true`, tc.withdraw, p.WorkspaceID, p.UserID); e != nil {
					t.Fatal(e)
				}
				defer store.Pool.Exec(t.Context(), `UPDATE asset_trash SET trashed=false WHERE asset_id=$1`, tc.withdraw)
			}
			if tc.paused {
				if _, e := store.Pool.Exec(t.Context(), `UPDATE projects SET paused_at=now(),paused_by=$2,pause_reason='publication-fence-test' WHERE id=$1`, project.ID, p.UserID); e != nil {
					t.Fatal(e)
				}
				defer store.Pool.Exec(t.Context(), `UPDATE projects SET paused_at=NULL,paused_by=NULL,pause_reason='' WHERE id=$1`, project.ID)
			}
			if tc.actualRevision {
				if _, e := store.Pool.Exec(t.Context(), `UPDATE takes SET revision=revision+1 WHERE id=$1`, audioTake.ID); e != nil {
					t.Fatal(e)
				}
				defer store.Pool.Exec(t.Context(), `UPDATE takes SET revision=revision-1 WHERE id=$1`, audioTake.ID)
			}
			var beforeCount int
			if e := store.Pool.QueryRow(t.Context(), `SELECT count(*) FROM assets WHERE project_id=$1`, project.ID).Scan(&beforeCount); e != nil {
				t.Fatal(e)
			}
			f, e := os.Open(videoFile)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			asset, take, e := api.Assets.RegisterOperationInBranchWithProvenance(ctx, p, project.ID, project.BranchID, videoTake.EntityID, id, "栅栏候选.mp4", "video/mp4", f, provenance)
			if tc.wantOK {
				if e != nil || take.Selected || asset.ID == "" {
					t.Fatalf("expected unselected import: %+v %+v %v", asset, take, e)
				}
			} else if e == nil {
				t.Fatal("invalid fixed sources published")
			}
			if !tc.wantOK {
				var afterCount int
				if e := store.Pool.QueryRow(t.Context(), `SELECT count(*) FROM assets WHERE project_id=$1`, project.ID).Scan(&afterCount); e != nil || afterCount != beforeCount {
					t.Fatalf("refused publication added candidate: before=%d after=%d %v", beforeCount, afterCount, e)
				}
			}
		})
	}
}

// Official CPU inference, HTTP admission and real PG import are opt-in so a
// skipped engine test can never masquerade as completed lip-sync acceptance.
func TestUgcLipsyncHTTPRealNeuralEngine(t *testing.T) {
	if os.Getenv("ORAFO_UGC_LIPSYNC_LIVE") != "1" {
		t.Skip("explicit official-weight local neural validation required")
	}
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "ugc-neural-owner", "ugc-neural-test-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	cap := asRow(t, request(api, "GET", "/api/v1/ugc-lipsync/capabilities", nil, cookie, ""), 200)
	if cap["available"] != true {
		t.Fatalf("real neural capability unavailable: %+v", cap)
	}
	project, e := store.CreateProject(t.Context(), ss.Principal, "真实MuseTalk口型验收", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	register := func(file, name, mime string) domain.Asset {
		f, e := os.Open(file)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		a, _, e := api.Assets.RegisterOperationInBranch(t.Context(), ss.Principal, project.ID, project.BranchID, "", domain.ID(), name, mime, f)
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	video := register(os.Getenv("ORAFO_UGC_LIPSYNC_TEST_VIDEO"), "人脸原片.mp4", "video/mp4")
	audio := register(os.Getenv("ORAFO_UGC_LIPSYNC_TEST_AUDIO"), "选择的声音.wav", "audio/wav")
	base := "/api/v1/projects/" + project.ID + "/ugc-lipsync"
	id := domain.ID()
	in := domain.Row{"operationId": id, "branchId": project.BranchID, "videoAssetId": video.ID, "audioAssetId": audio.ID}
	prepared := asRow(t, request(api, "POST", base+"/prepare", in, cookie, ss.CSRFToken), 200)
	if prepared["state"] != "prepared" {
		t.Fatal(prepared)
	}
	path := base + "/" + id
	approval := domain.Row{"branchId": project.BranchID, "expectedDigest": prepared["digest"]}
	completed := asRow(t, request(api, "POST", path+"/execute", approval, cookie, ss.CSRFToken), 200)
	if completed["state"] != "succeeded" {
		t.Fatal(completed)
	}
	output := domain.DecodeRow(completed["output"])
	for _, response := range []domain.Row{asRow(t, request(api, "GET", path+"?branchId="+project.BranchID, nil, cookie, ""), 200), asRow(t, request(api, "POST", path+"/execute", approval, cookie, ss.CSRFToken), 200)} {
		if domain.DecodeRow(response["output"])["assetId"] != output["assetId"] {
			t.Fatal("same operation changed output")
		}
	}
	snap, e := store.SnapshotBranch(t.Context(), ss.Principal, project.ID, project.BranchID)
	if e != nil || len(snap.Assets) != 3 || len(snap.Takes) != 3 {
		t.Fatalf("expected two originals and one output: %v %+v", e, snap)
	}
	for _, take := range snap.Takes {
		if take["selected"] == true {
			t.Fatal("candidate automatically adopted")
		}
	}
	// Simulate only the precise import-before-receipt gap, retaining original
	// claim/digest and real imported media, then prove GET adds no objects.
	receipt := filepath.Join(api.Assets.Root, "operations", "ugc-lipsync", ss.Principal.WorkspaceID, ss.Principal.UserID, id, "receipt.json")
	raw, e := os.ReadFile(receipt)
	if e != nil {
		t.Fatal(e)
	}
	var lost domain.Row
	if json.Unmarshal(raw, &lost) != nil {
		t.Fatal("receipt")
	}
	lost["state"] = "unknown"
	delete(lost, "output")
	raw, _ = json.Marshal(lost)
	if os.WriteFile(receipt, raw, 0600) != nil {
		t.Fatal("crash gap fixture")
	}
	recovered := asRow(t, request(api, "GET", path+"?branchId="+project.BranchID, nil, cookie, ""), 200)
	if recovered["state"] != "succeeded" || domain.DecodeRow(recovered["output"])["assetId"] != output["assetId"] {
		t.Fatal("original import not recovered", recovered)
	}
	after, e := store.SnapshotBranch(t.Context(), ss.Principal, project.ID, project.BranchID)
	if e != nil || len(after.Assets) != 3 || len(after.Takes) != 3 {
		t.Fatal("GET recovery mutated project", e)
	}
	file, e := api.Assets.Resolve(t.Context(), ss.Principal, domain.String(output, "assetId"))
	if e != nil {
		t.Fatal(e)
	}
	if dest := os.Getenv("ORAFO_UGC_LIPSYNC_TEST_OUTPUT"); dest != "" {
		raw, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(dest, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("real MuseTalk HTTP/PG: operation=%s asset=%s take=%s bytes=%v sha=%s; exact original replay and crash gap GET recovered without new media", id, output["assetId"], output["takeId"], output["size"], output["sha256"])
	// Distinct prepared operation is explicitly cancelled without inference.
	in["operationId"] = domain.ID()
	cancelledID := domain.String(in, "operationId")
	asRow(t, request(api, "POST", base+"/prepare", in, cookie, ss.CSRFToken), 200)
	cancelled := asRow(t, request(api, "POST", base+"/"+cancelledID+"/cancel", domain.Row{"branchId": project.BranchID}, cookie, ss.CSRFToken), 200)
	if cancelled["state"] != "cancelled" {
		t.Fatal(cancelled)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	end, e := store.SnapshotBranch(ctx, ss.Principal, project.ID, project.BranchID)
	if e != nil || len(end.Assets) != 3 {
		t.Fatal("prepared cancellation created output", e)
	}
	// Confirm a real adapter process has started before cancellation or source
	// withdrawal. These checks do not call a fake long-running neural script.
	for _, mode := range []string{"running-cancel", "running-audio-withdrawal", "running-membership-revocation"} {
		t.Run(mode, func(t *testing.T) {
			in["operationId"] = domain.ID()
			id := domain.String(in, "operationId")
			prepared := asRow(t, request(api, "POST", base+"/prepare", in, cookie, ss.CSRFToken), 200)
			approval := domain.Row{"branchId": project.BranchID, "expectedDigest": prepared["digest"]}
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- request(api, "POST", base+"/"+id+"/execute", approval, cookie, ss.CSRFToken) }()
			deadline := time.Now().Add(30 * time.Second)
			for !ugcHTTPAdapterProcess(id) && time.Now().Before(deadline) {
				select {
				case response := <-done:
					t.Fatalf("adapter ended before observable start: %s", response.Body.String())
				default:
				}
				time.Sleep(20 * time.Millisecond)
			}
			if !ugcHTTPAdapterProcess(id) {
				t.Fatal("actual adapter process did not start")
			}
			switch mode {
			case "running-cancel":
				asRow(t, request(api, "POST", base+"/"+id+"/cancel", domain.Row{"branchId": project.BranchID}, cookie, ss.CSRFToken), 200)
			case "running-audio-withdrawal":
				state, e := store.AssetTrashState(t.Context(), ss.Principal, audio.ID)
				if e != nil {
					t.Fatal(e)
				}
				withdrawn, e := store.ChangeAssetTrash(t.Context(), ss.Principal, audio.ID, data.AssetTrashInput{RequestID: domain.ID(), ExpectedRevision: state.Revision, Action: "trash"})
				if e != nil {
					t.Fatal(e)
				}
				defer func() {
					if _, e := store.ChangeAssetTrash(context.Background(), ss.Principal, audio.ID, data.AssetTrashInput{RequestID: domain.ID(), ExpectedRevision: withdrawn.Revision, Action: "restore"}); e != nil {
						t.Error(e)
					}
				}()
			case "running-membership-revocation":
				if _, e := store.Pool.Exec(t.Context(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID); e != nil {
					t.Fatal(e)
				}
				defer store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=NULL WHERE workspace_id=$1 AND user_id=$2`, ss.Principal.WorkspaceID, ss.Principal.UserID)
			}
			select {
			case response := <-done:
				result := asRow(t, response, 200)
				if result["state"] == "succeeded" || result["output"] != nil || mode == "running-cancel" && result["state"] != "cancelled" {
					t.Fatal("interrupted process published result", result)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("running adapter did not stop within monitor interval")
			}
			if ugcHTTPAdapterProcess(id) {
				t.Fatal("adapter process survived interruption")
			}
			var count int
			if e := store.Pool.QueryRow(t.Context(), `SELECT count(*) FROM assets WHERE project_id=$1`, project.ID).Scan(&count); e != nil || count != 3 {
				t.Fatal("interruption created an output", count, e)
			}
		})
	}
	t.Run("legacy-registered-m4a-aac-prepare", func(t *testing.T) {
		for _, extension := range []string{"m4a", "aac"} {
			t.Run(extension, func(t *testing.T) {
				project, e := store.CreateProject(t.Context(), ss.Principal, "原导入口型音频兼容-"+extension, "blank", "")
				if e != nil {
					t.Fatal(e)
				}
				register := func(file, name string) domain.Asset {
					f, e := os.Open(file)
					if e != nil {
						t.Fatal(e)
					}
					defer f.Close()
					a, _, e := api.Assets.RegisterOperationInBranch(t.Context(), ss.Principal, project.ID, project.BranchID, "", domain.ID(), name, "application/octet-stream", f)
					if e != nil {
						t.Fatal(e)
					}
					return a
				}
				video := register(os.Getenv("ORAFO_UGC_LIPSYNC_TEST_VIDEO"), "真实脸原视频.mp4")
				file := filepath.Join(t.TempDir(), "speech."+extension)
				// At 16kHz the AAC encoder's priming/padding extends this 0.4s
				// fixture to 0.512s, correctly outside the 100ms matching bound.
				// Use 48kHz to test a genuinely matching registered ADTS source.
				if raw, e := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-i", os.Getenv("ORAFO_UGC_LIPSYNC_TEST_AUDIO"), "-ar", "48000", "-c:a", "aac", file).CombinedOutput(); e != nil {
					t.Fatalf("audio container %s: %v %s", extension, e, raw)
				}
				audio := register(file, "真实声音."+extension)
				if !strings.HasPrefix(audio.MimeType, "audio/") {
					t.Fatalf("real audio import lost media class: %s", audio.MimeType)
				}
				t.Logf("actual original import .%s MIME=%s", extension, audio.MimeType)
				base := "/api/v1/projects/" + project.ID + "/ugc-lipsync"
				id := domain.ID()
				prepared := asRow(t, request(api, "POST", base+"/prepare", domain.Row{"operationId": id, "branchId": project.BranchID, "videoAssetId": video.ID, "audioAssetId": audio.ID}, cookie, ss.CSRFToken), 200)
				if prepared["state"] != "prepared" || domain.DecodeRow(prepared["audio"])["mimeType"] != audio.MimeType {
					t.Fatal("actual registered container not prepared", prepared)
				}
				cancelled := asRow(t, request(api, "POST", base+"/"+id+"/cancel", domain.Row{"branchId": project.BranchID}, cookie, ss.CSRFToken), 200)
				if cancelled["state"] != "cancelled" {
					t.Fatal(cancelled)
				}
			})
		}
	})
}

func ugcHTTPAdapterProcess(operationID string) bool {
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		raw, e := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if e == nil && strings.Contains(string(raw), "musetalk_cpu.py") && strings.Contains(string(raw), operationID) {
			return true
		}
	}
	return false
}
