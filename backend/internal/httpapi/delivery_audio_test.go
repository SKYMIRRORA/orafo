package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAudioFixedDeliveryRealWAVSameSourceAndLargeZIP(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("ORAFO_AUDIO_DELIVERY_REAL") != "1" {
		t.Skip("requires isolated pinned Linux FFmpeg")
	}
	for _, duration := range []int64{1001, 600000} {
		t.Run(map[bool]string{true: "large-172MB", false: "same-source"}[duration > 1001], func(t *testing.T) {
			f, _, _ := audioDeliveryHTTPFixture(t)
			ctx := context.Background()
			pr := f.project
			base := "/api/v1/projects/" + pr.ID
			delivery := base + "/delivery"
			query := "?branchId=" + pr.BranchID
			command := func(kind string, payload any, revs map[string]int64) domain.Command {
				raw, _ := json.Marshal(payload)
				return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Payload: raw, ExpectedRevisions: revs, CorrelationID: domain.ID()}
			}
			if duration > 1001 {
				source := filepath.Join(t.TempDir(), "source-600001ms.wav")
				if out, e := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=600.001", "-ac", "1", "-c:a", "pcm_s16le", "-y", source).CombinedOutput(); e != nil {
					t.Fatalf("source %v %s", e, out)
				}
				file, e := os.Open(source)
				if e != nil {
					t.Fatal(e)
				}
				a, take, e := f.api.Assets.RegisterOperationInBranch(ctx, f.actor, pr.ID, pr.BranchID, "", domain.ID(), "10分钟来源.wav", "audio/wav", file)
				file.Close()
				if e != nil {
					t.Fatal(e)
				}
				snap, e := f.store.Snapshot(ctx, f.actor, pr.ID)
				if e != nil {
					t.Fatal(e)
				}
				clip := snap.Clips[0]
				id := domain.ID()
				cmd := command("clip.upsert", domain.Row{"id": id, "entityId": take.EntityID, "takeId": take.ID, "trackId": clip["trackId"], "kind": "media", "startTick": 0, "sourceInTick": 0, "durationTick": duration, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}, map[string]int64{id: 0})
				cmd.Scope = domain.Scope{EntityIDs: []string{domain.String(clip, "entityId"), take.EntityID}, UsageIDs: []string{id}}
				asRow(t, request(f.api, "POST", base+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, cmd), f.cookie, f.csrf), 200)
				if a.Size >= 100<<20 {
					t.Fatal("large source accidentally used ordinary-upload bypass")
				}
			}
			if _, e := f.store.Pool.Exec(ctx, `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text) VALUES($1,$2,$3,$4,$5,0,1000,'固定音频同源字幕')`, domain.ID(), pr.WorkspaceID, pr.ID, pr.BranchID, pr.TimelineID); e != nil {
				t.Fatal(e)
			}
			snap, e := f.store.Snapshot(ctx, f.actor, pr.ID)
			if e != nil {
				t.Fatal(e)
			}
			briefID := domain.String(snap.Brief, "id")
			briefRevision := int64(domain.Number(snap.Brief, "revision"))
			audioReq, srtReq, sourceReq := domain.ID(), domain.ID(), domain.ID()
			doc := domain.BriefDocument{SchemaVersion: 1, Goal: "真实音频固定交付", Deliverables: []domain.DeliverableRequirement{{ID: audioReq, Title: "声音成品", Role: "audio", Format: "wav", Quantity: 1, Required: true, ApproverID: f.actor.UserID}, {ID: srtReq, Title: "同源字幕", Role: "subtitles", Format: "srt", Quantity: 1, Required: true, ApproverID: f.actor.UserID}, {ID: sourceReq, Title: "同源工程", Role: "source-project", Format: "zip", Quantity: 1, Required: true, ApproverID: f.actor.UserID}}}
			asRow(t, request(f.api, "POST", base+"/commands", command("brief.updateDocument", domain.Row{"id": briefID, "document": doc, "source": "音频交付隔离验收"}, map[string]int64{briefID: briefRevision}), f.cookie, f.csrf), 200)
			briefRevision++
			planResponse := request(f.api, "GET", base+"/audio-render-plan"+query, nil, f.cookie, "")
			asRow(t, planResponse, 200)
			var prepared AudioDeliveryPlanResponse
			json.Unmarshal(planResponse.Body.Bytes(), &prepared)
			plan := prepared.Plan
			body := data.AudioDeliveryRequest{ID: domain.ID(), ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: pr.BranchID, ExpectedPlanDigest: plan.PlanDigest, ExpectedProfileDigest: plan.ExecutionProfile.Digest, ProjectRevision: plan.Scope.ProjectRevision, BranchHeadRevision: plan.Scope.BranchHeadRevision, TimelineRevision: plan.Scope.TimelineRevision, TargetSource: &domain.AudioDeliveryTargetSource{Kind: "brief", BriefID: briefID, BriefRevision: briefRevision, RequirementID: audioReq}}
			audioReceipt(t, request(f.api, "POST", base+"/audio-renders", body, f.cookie, f.csrf), 202)
			empty := asRow(t, request(f.api, "GET", delivery+query, nil, f.cookie, ""), 200)
			if len(empty["audioRenders"].([]any)) != 0 {
				t.Fatal("queued record offered as completed output")
			}
			attempt := domain.ID()
			if ok, e := f.store.ClaimAudioDeliveryAttempt(ctx, body.ID, attempt); e != nil || !ok {
				t.Fatal("claim", e)
			}
			output := filepath.Join(t.TempDir(), "output.wav")
			report, e := media.RenderAudioDeliveryV1(ctx, plan, func(ctx context.Context, src domain.RenderSource) (string, error) {
				return f.api.Assets.Resolve(ctx, f.actor, src.AssetID)
			}, output)
			if e != nil {
				t.Fatal(e)
			}
			reportBytes, _ := json.Marshal(report)
			a, _, e := f.api.Assets.RegisterAudioDeliveryOutputV1(ctx, f.actor, data.AudioDeliveryPublication{ExportID: body.ID, AttemptID: attempt, Plan: plan, Report: reportBytes, SHA256: report.Output.SHA256, Size: report.Output.Size}, "实际固定音频.wav", output)
			if e != nil {
				t.Fatal(e)
			}
			if duration > 1001 && a.Size <= 100<<20 {
				t.Fatal("large WAV was not large", a.Size)
			}
			got := audioReceipt(t, request(f.api, "GET", base+"/audio-renders/"+body.ID, nil, f.cookie, ""), 200)
			if got.Status != "succeeded" {
				t.Fatal(got)
			}
			draftID := domain.ID()
			bindings := []domain.DeliveryBinding{{RequirementID: audioReq, Kind: "audio", AudioRenderID: body.ID, Language: "不适用"}, {RequirementID: srtReq, Kind: "subtitles", AudioRenderID: body.ID, Language: "中文"}, {RequirementID: sourceReq, Kind: "source-project", AudioRenderID: body.ID, Language: "不适用"}}
			asRow(t, request(f.api, "POST", base+"/commands", command("delivery.saveDraft", domain.Row{"id": draftID, "briefId": briefID, "bindings": bindings}, map[string]int64{briefID: briefRevision, draftID: 0}), f.cookie, f.csrf), 200)
			contextRow := asRow(t, request(f.api, "GET", delivery+query, nil, f.cookie, ""), 200)
			pf := domain.DecodeRow(contextRow["preflight"])
			if pf["technicalReady"] != true || pf["ready"] != true {
				t.Fatalf("preflight %s", mustJSON(pf))
			}
			if len(contextRow["renders"].([]any)) != 0 || len(contextRow["audioRenders"].([]any)) != 1 {
				t.Fatal("audio masqueraded as video or was omitted")
			}
			asRow(t, request(f.api, "GET", delivery+"/audio-source/"+body.ID+query, nil, f.cookie, ""), 200)
			legacy := request(f.api, "GET", delivery+"/source/"+body.ID+query, nil, f.cookie, "")
			if legacy.Code < 400 {
				t.Fatal("video route accepted audio")
			}
			deliveryID := domain.ID()
			freeze := command("delivery.freeze", domain.Row{"id": deliveryID, "draftId": draftID}, map[string]int64{briefID: briefRevision, draftID: 1, pr.ID: int64(domain.Number(contextRow, "projectRevision"))})
			asRow(t, request(f.api, "POST", delivery+"/freeze", freeze, f.cookie, f.csrf), 200)
			fixed := asRow(t, request(f.api, "GET", delivery+"/"+deliveryID+query, nil, f.cookie, ""), 200)
			round := domain.DecodeRow(fixed["round"])
			asRow(t, request(f.api, "POST", base+"/commands", command("review.decide", domain.Row{"roundId": round["id"], "decision": "approved", "note": "核验同源固定音频"}, map[string]int64{domain.String(round, "id"): 1}), f.cookie, f.csrf), 200)
			asRow(t, request(f.api, "POST", delivery+"/seal", command("delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": deliveryID}, map[string]int64{deliveryID: 1, domain.String(round, "id"): 2}), f.cookie, f.csrf), 200)
			zipFile := filepath.Join(t.TempDir(), "delivery.zip")
			downloadTo := func(target string) string {
				file, e := os.Create(target)
				if e != nil {
					t.Fatal(e)
				}
				sink := &audioDownloadSink{header: http.Header{}, file: file}
				req := httptest.NewRequest("GET", delivery+"/"+deliveryID+"/download"+query, nil)
				req.AddCookie(f.cookie)
				f.api.ServeHTTP(sink, req)
				file.Close()
				if sink.status != 200 {
					raw, _ := os.ReadFile(target)
					t.Fatalf("download %d %.1000s", sink.status, raw)
				}
				file, e = os.Open(target)
				if e != nil {
					t.Fatal(e)
				}
				h := sha256.New()
				io.Copy(h, file)
				file.Close()
				return hex.EncodeToString(h.Sum(nil))
			}
			zipSHA := downloadTo(zipFile)
			zr, e := zip.OpenReader(zipFile)
			if e != nil {
				t.Fatal(e)
			}
			if len(zr.File) != 4 {
				t.Fatal("expected WAV SRT source ZIP manifest")
			}
			var manifest domain.Row
			for _, entry := range zr.File {
				file, e := entry.Open()
				if e != nil {
					t.Fatal(e)
				}
				if strings.HasSuffix(entry.Name, ".wav") {
					h := sha256.New()
					n, e := io.Copy(h, file)
					if e != nil || n != a.Size || hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
						t.Fatal("WAV changed in fixed package")
					}
				}
				if entry.Name == "manifest.json" {
					if e = json.NewDecoder(file).Decode(&manifest); e != nil {
						t.Fatal(e)
					}
				}
				if strings.HasSuffix(entry.Name, ".srt") {
					raw, _ := io.ReadAll(file)
					if !bytes.Contains(raw, []byte("固定音频同源字幕")) {
						t.Fatal("wrong frozen subtitle")
					}
				}
				file.Close()
			}
			zr.Close()
			files := deliveryFilesHTTP(manifest["files"])
			if len(files) != 3 || files[0].AudioRenderID != body.ID || files[0].RenderID != "" || files[0].Audio == nil || files[0].Audio.ReportDigest != domain.RenderDigest(domain.DecodeRow(report)) || files[1].AudioRenderID != body.ID || files[2].AudioRenderID != body.ID {
				t.Fatal("manifest lost independent audio/source proof")
			}
			// Current Brief edits cannot rewrite the approved historical package.
			peak := -20.0
			doc.Deliverables[0].AudioTargets = &domain.AudioDeliveryTargets{MaxTruePeakDBTP: &peak}
			asRow(t, request(f.api, "POST", base+"/commands", command("brief.updateDocument", domain.Row{"id": briefID, "document": doc, "source": "严格的新音频目标"}, map[string]int64{briefID: briefRevision}), f.cookie, f.csrf), 200)
			briefRevision++
			if downloadTo(filepath.Join(t.TempDir(), "after.zip")) != zipSHA {
				t.Fatal("Brief edit changed old package")
			}
			asRow(t, request(f.api, "POST", base+"/commands", command("delivery.saveDraft", domain.Row{"id": draftID, "briefId": briefID, "bindings": bindings, "rebase": true}, map[string]int64{briefID: briefRevision, draftID: 1}), f.cookie, f.csrf), 200)
			changed := asRow(t, request(f.api, "GET", delivery+query, nil, f.cookie, ""), 200)
			raw, _ := json.Marshal(changed["preflight"])
			if !bytes.Contains(raw, []byte("audio_target_fail")) {
				t.Fatalf("new fixed brief target not checked %s", raw)
			}
			denied := request(f.api, "GET", delivery+"/"+deliveryID+"/download"+query, nil, nil, "")
			if denied.Code != 401 {
				t.Fatal("download membership bypass")
			}

			if duration == 1001 {
				record := useHTTPRead(t, f, a.ID)
				values := record.Values
				values.OriginalDistribution = "forbidden"
				asRow(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", useHTTPCommand(f, record, values), f.cookie, f.csrf), 200)
				for _, rangeHeader := range []string{"", "bytes=0-9"} {
					req := httptest.NewRequest("GET", delivery+"/"+deliveryID+"/download"+query, nil)
					req.AddCookie(f.cookie)
					if rangeHeader != "" {
						req.Header.Set("Range", rangeHeader)
					}
					recorder := httptest.NewRecorder()
					f.api.ServeHTTP(recorder, req)
					if recorder.Code != 409 || !bytes.Contains(recorder.Body.Bytes(), []byte("delivery_use_blocked")) || recorder.Header().Get("Content-Disposition") != "" {
						t.Fatalf("current usage condition bypass %d %s", recorder.Code, recorder.Body.String())
					}
				}
				if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
					t.Fatal(e)
				}
				revoked := request(f.api, "GET", delivery+"/"+deliveryID+"/download"+query, nil, f.cookie, "")
				if revoked.Code != 403 && revoked.Code != 401 {
					t.Fatal("current membership bypass", revoked.Code)
				}
			}
			t.Logf("actual WAV=%d bytes duration=%d samples=%d ZIP=%s; original fixed brief=%d", a.Size, duration, report.DecodedSamples, zipSHA, briefRevision-1)
		})
	}
}
func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

type audioDownloadSink struct {
	header http.Header
	status int
	file   *os.File
}

func (w *audioDownloadSink) Header() http.Header    { return w.header }
func (w *audioDownloadSink) WriteHeader(status int) { w.status = status }
func (w *audioDownloadSink) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.file.Write(p)
}

func TestAudioDeliveryZIPWriterHardLimitAndCancellation(t *testing.T) {
	var b bytes.Buffer
	w := &deliveryBoundWriter{ctx: context.Background(), w: &b, left: 4}
	if n, e := w.Write([]byte("1234")); e != nil || n != 4 {
		t.Fatal(n, e)
	}
	if _, e := w.Write([]byte("5")); e == nil || b.Len() != 4 {
		t.Fatal("limit bypass")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w = &deliveryBoundWriter{ctx: ctx, w: &b, left: 100}
	if _, e := w.Write([]byte("secret")); e == nil || b.Len() != 4 {
		t.Fatal("cancel ignored")
	}
}

func TestAudioFixedDeliveryIgnoresUnconsumedCaptions(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("ORAFO_AUDIO_DELIVERY_REAL") != "1" {
		t.Skip("requires isolated pinned Linux FFmpeg")
	}
	f, _, _ := audioDeliveryHTTPFixture(t)
	ctx := context.Background()
	pr := f.project
	base := "/api/v1/projects/" + pr.ID
	delivery := base + "/delivery"
	query := "?branchId=" + pr.BranchID
	cmd := func(kind string, payload any, revs map[string]int64) domain.Command {
		raw, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Payload: raw, ExpectedRevisions: revs, CorrelationID: domain.ID()}
	}
	snap, e := f.store.Snapshot(ctx, f.actor, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	briefID := domain.String(snap.Brief, "id")
	revision := int64(domain.Number(snap.Brief, "revision"))
	audioReq, srtReq, draft := domain.ID(), domain.ID(), domain.ID()
	doc := domain.BriefDocument{SchemaVersion: 1, Goal: "只交付声音", Deliverables: []domain.DeliverableRequirement{{ID: audioReq, Title: "WAV声音", Role: "audio", Format: "wav", Required: true, Quantity: 1, ApproverID: f.actor.UserID}}}
	asRow(t, request(f.api, "POST", base+"/commands", cmd("brief.updateDocument", domain.Row{"id": briefID, "document": doc, "source": "未消费字幕不阻挡音频"}, map[string]int64{briefID: revision}), f.cookie, f.csrf), 200)
	revision++
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text,source_anchor) VALUES($1,$2,$3,$4,$5,0,1000,'待复核但不交付的字幕','{"needsReview":true}')`, domain.ID(), pr.WorkspaceID, pr.ID, pr.BranchID, pr.TimelineID); e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "GET", base+"/audio-render-plan"+query, nil, f.cookie, "")
	asRow(t, w, 200)
	var response AudioDeliveryPlanResponse
	json.Unmarshal(w.Body.Bytes(), &response)
	plan := response.Plan
	body := data.AudioDeliveryRequest{ID: domain.ID(), ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: pr.BranchID, ExpectedPlanDigest: plan.PlanDigest, ExpectedProfileDigest: plan.ExecutionProfile.Digest, ProjectRevision: plan.Scope.ProjectRevision, BranchHeadRevision: plan.Scope.BranchHeadRevision, TimelineRevision: plan.Scope.TimelineRevision}
	audioReceipt(t, request(f.api, "POST", base+"/audio-renders", body, f.cookie, f.csrf), 202)
	attempt := domain.ID()
	if ok, e := f.store.ClaimAudioDeliveryAttempt(ctx, body.ID, attempt); e != nil || !ok {
		t.Fatal(e)
	}
	output := filepath.Join(t.TempDir(), "audio.wav")
	report, e := media.RenderAudioDeliveryV1(ctx, plan, func(ctx context.Context, source domain.RenderSource) (string, error) {
		return f.api.Assets.Resolve(ctx, f.actor, source.AssetID)
	}, output)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(report)
	if _, _, e = f.api.Assets.RegisterAudioDeliveryOutputV1(ctx, f.actor, data.AudioDeliveryPublication{ExportID: body.ID, AttemptID: attempt, Plan: plan, Report: raw, SHA256: report.Output.SHA256, Size: report.Output.Size}, "无字幕WAV.wav", output); e != nil {
		t.Fatal(e)
	}
	bindings := []domain.DeliveryBinding{{RequirementID: audioReq, Kind: "audio", AudioRenderID: body.ID, Language: "不适用"}}
	asRow(t, request(f.api, "POST", base+"/commands", cmd("delivery.saveDraft", domain.Row{"id": draft, "briefId": briefID, "bindings": bindings}, map[string]int64{briefID: revision, draft: 0}), f.cookie, f.csrf), 200)
	current := asRow(t, request(f.api, "GET", delivery+query, nil, f.cookie, ""), 200)
	pf := domain.DecodeRow(current["preflight"])
	if pf["technicalReady"] != true || pf["ready"] != true {
		t.Fatalf("WAV blocked by unconsumed caption %s", mustJSON(pf))
	}
	asRow(t, request(f.api, "POST", delivery+"/freeze", cmd("delivery.freeze", domain.Row{"id": domain.ID(), "draftId": draft}, map[string]int64{briefID: revision, draft: 1, pr.ID: int64(domain.Number(current, "projectRevision"))}), f.cookie, f.csrf), 200)
	doc.Deliverables = append(doc.Deliverables, domain.DeliverableRequirement{ID: srtReq, Title: "另行交付字幕", Role: "subtitles", Format: "srt", Quantity: 1, Required: true, ApproverID: f.actor.UserID})
	asRow(t, request(f.api, "POST", base+"/commands", cmd("brief.updateDocument", domain.Row{"id": briefID, "document": doc, "source": "现在要求SRT"}, map[string]int64{briefID: revision}), f.cookie, f.csrf), 200)
	revision++
	bindings = append(bindings, domain.DeliveryBinding{RequirementID: srtReq, Kind: "subtitles", AudioRenderID: body.ID, Language: "中文"})
	asRow(t, request(f.api, "POST", base+"/commands", cmd("delivery.saveDraft", domain.Row{"id": draft, "briefId": briefID, "bindings": bindings, "rebase": true}, map[string]int64{briefID: revision, draft: 1}), f.cookie, f.csrf), 200)
	current = asRow(t, request(f.api, "GET", delivery+query, nil, f.cookie, ""), 200)
	raw, _ = json.Marshal(current["preflight"])
	if !bytes.Contains(raw, []byte("caption_review_required")) || domain.DecodeRow(current["preflight"])["technicalReady"] != false {
		t.Fatal("SRT bypassed actual caption review", string(raw))
	}
}
