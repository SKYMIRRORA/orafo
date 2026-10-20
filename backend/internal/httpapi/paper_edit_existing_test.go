package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type paperHTTPFixture struct {
	assetSearchHTTPFixture
	request domain.PaperExistingRequest
	u2      string
	source  string
}

func paperHTTPSource(t *testing.T) string {
	t.Helper()
	p := os.Getenv("ORAFO_PAPER_EXISTING_SOURCE")
	if p == "" {
		t.Skip("requires exact synthetic paper-edit source MOV")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != "9c2e8963c99ddc508a69d12618c854fac326c5516f3d4dafdc088ee1a135ad44" {
		t.Fatal("source fixture changed")
	}
	return p
}
func paperHTTPSnapshot(t *testing.T, f assetSearchHTTPFixture) domain.Snapshot {
	t.Helper()
	s, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func newPaperHTTPFixture(t *testing.T, version int) paperHTTPFixture {
	t.Helper()
	source := paperHTTPSource(t)
	f := newAssetSearchHTTPFixture(t)
	t.Cleanup(f.api.Media.Close)
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	asset := f.upload(t, "paper-synthetic.mov", string(raw))
	snap := paperHTTPSnapshot(t, f)
	var entity, take, track string
	for _, v := range snap.Takes {
		if v["assetId"] == asset.ID {
			entity = domain.String(v, "entityId")
			take = domain.String(v, "id")
		}
	}
	for _, v := range snap.Tracks {
		if v["kind"] == "video" {
			track = domain.String(v, "id")
			break
		}
	}
	otherTrack := domain.ID()
	// Fixture-only second video track. Product actions below all use authenticated HTTP.
	if _, e = f.store.Pool.Exec(context.Background(), `INSERT INTO tracks(id,workspace_id,project_id,branch_id,timeline_id,kind,name,sort_order) SELECT $1,workspace_id,project_id,branch_id,timeline_id,kind,'Unselected repeated source',sort_order+100 FROM tracks WHERE id=$2`, otherTrack, track); e != nil {
		t.Fatal(e)
	}
	usage, u2 := domain.ID(), domain.ID()
	for _, r := range []struct {
		id, tr string
		start  int
	}{{usage, track, 20000}, {u2, otherTrack, 40000}} {
		c := textHTTPCommand(f, "clip.upsert", domain.Row{"id": r.id, "entityId": entity, "takeId": take, "trackId": r.tr, "kind": "media", "startTick": r.start, "sourceInTick": 0, "durationTick": 12000, "timebase": 1000, "sourceTimebase": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}, []string{entity}, map[string]int64{r.id: 0})
		c.Scope.UsageIDs = []string{r.id}
		textHTTPExecute(t, f, c)
	}
	if version == 3 {
		c := textHTTPCommand(f, "clip.visual.set", domain.Row{"usageId": u2, "visual": domain.DefaultClipVisual()}, []string{entity}, map[string]int64{u2: 1})
		c.Scope.UsageIDs = []string{u2}
		textHTTPExecute(t, f, c)
	}
	if version == 4 {
		s := paperHTTPSnapshot(t, f)
		var original domain.Row
		for _, v := range s.Clips {
			if v["id"] == u2 {
				original = v
			}
		}
		textHTTPExecute(t, f, httpDetachCommand(t, f, original))
		s = paperHTTPSnapshot(t, f)
		var audio domain.Row
		for _, v := range s.Clips {
			if v["id"] != usage && v["id"] != u2 {
				audio = v
			}
		}
		textHTTPExecute(t, f, httpFadesCommand(t, f, audio, domain.Row{"fadeInTick": 1000, "fadeOutTick": 0}))
	}
	if version == 5 {
		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 160, 90)))
		a := f.upload(t, "transparent-motion.png", b.String())
		f = planHTTPAsset(t, f, a)
		s := paperHTTPSnapshot(t, f)
		var clip domain.Row
		for _, v := range s.Clips {
			if v["id"] != usage && v["id"] != u2 {
				clip = v
			}
		}
		c := httpDetachCommand(t, f, clip)
		c.Type = "clip.picture-motion.set"
		c.Payload, _ = json.Marshal(domain.Row{"usageId": clip["id"], "visual": domain.DefaultClipVisual(), "pictureMotion": domain.Row{"version": 1, "timebase": 1000, "interpolation": "linear-bp-v1", "basisDurationTick": 1000, "offsetTick": 0, "end": domain.Row{"position": domain.Row{"xBP": 1200, "yBP": -400}, "scaleBP": 12500}}})
		textHTTPExecute(t, f, c)
	}
	start := textHTTPCommand(f, "transcript.start", domain.Row{"entityId": entity, "takeId": take, "startTick": 0, "endTick": 12000, "language": "en", "granularity": "sentence"}, []string{entity}, map[string]int64{entity: 1, take: 1})
	textHTTPExecute(t, f, start)
	var src []byte
	if e = f.store.Pool.QueryRow(context.Background(), `SELECT source FROM transcription_jobs WHERE id=$1`, start.CommandID).Scan(&src); e != nil {
		t.Fatal(e)
	}
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "en", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s1", Label: "Synthetic fixture", Confirmed: true}}, Segments: []domain.TranscriptSegment{}}
	for _, r := range []struct {
		start, end int64
		text       string
	}{{0, 4000, "Keep the opening."}, {4000, 6000, "Delete this line."}, {6000, 12000, "Keep the ending."}} {
		doc.Segments = append(doc.Segments, domain.TranscriptSegment{ID: domain.ID(), StartTick: r.start, EndTick: r.end, Text: r.text, SpeakerID: "s1", Alignment: "human_checked"})
	}
	body, _ := json.Marshal(doc)
	if _, e = f.store.Pool.Exec(context.Background(), `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document,original_document) VALUES($1,$2,$3,$4,$5,$6,$6)`, start.CommandID, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, src, body); e != nil {
		t.Fatal(e)
	}
	snap = paperHTTPSnapshot(t, f)
	c := textHTTPCommand(f, "transcript.applyCaptions", domain.Row{"id": start.CommandID, "usageId": usage, "segmentIds": []string{doc.Segments[0].ID, doc.Segments[1].ID, doc.Segments[2].ID}, "replaceCaptionIds": []string{}, "allowClipped": false}, []string{entity}, map[string]int64{f.project.ID: snap.Project.Revision, f.project.TimelineID: int64(domain.Number(snap.Timeline, "revision")), usage: 1, start.CommandID: 1})
	c.Scope.UsageIDs = []string{usage}
	textHTTPExecute(t, f, c)
	return paperHTTPFixture{f, domain.PaperExistingRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, TargetUsageID: usage, TranscriptID: start.CommandID, TranscriptRevision: 1, SegmentID: doc.Segments[1].ID, Mode: "ripple", TrackIDs: []string{track}, Companions: []domain.PaperExistingCompanion{}}, u2, source}
}
func paperHTTPPreview(t *testing.T, f paperHTTPFixture) domain.PaperExistingPreview {
	t.Helper()
	w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/paper-edits/existing/preview", f.request, f.cookie, f.csrf)
	asRow(t, w, 200)
	var p domain.PaperExistingPreview
	if e := json.Unmarshal(w.Body.Bytes(), &p); e != nil {
		t.Fatal(e)
	}
	return p
}
func paperHTTPApply(t *testing.T, f paperHTTPFixture, p domain.PaperExistingPreview) domain.Command {
	t.Helper()
	c := textHTTPCommand(f.assetSearchHTTPFixture, domain.PaperExistingApply, domain.Row{"plan": p.Plan}, p.CommandScope.EntityIDs, p.ExpectedRevisions)
	c.CommandID = f.request.CommandID
	c.Scope = p.CommandScope
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	return c
}
func paperSave(t *testing.T, name string, v any) {
	t.Helper()
	root := os.Getenv("ORAFO_PAPER_EXISTING_EVIDENCE")
	if root == "" {
		return
	}
	dir := filepath.Join(root, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}
func paperDecode(t *testing.T, file, kind string) []byte {
	t.Helper()
	args := []string{"-v", "error", "-i", file}
	if kind == "rgb" {
		args = append(args, "-map", "0:v:0", "-an", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	} else {
		args = append(args, "-map", "0:a:0", "-vn", "-ac", "2", "-ar", "48000", "-f", "s16le", "-")
	}
	b, e := exec.Command("ffmpeg", args...).Output()
	if e != nil {
		t.Fatal(e)
	}
	return b
}

// This oracle is authored independently from the candidate's effect list.
// A selected U1 retains source [0,4)+[6,12) at 20s; U2 keeps [0,12) at 40s.
// AAC is lossy, so compare measured normalized error, not invented exact PCM.
func paperPCMOracle(t *testing.T, source string, decoded []byte, version int) domain.Row {
	t.Helper()
	b, e := exec.Command("ffmpeg", "-v", "error", "-i", source, "-map", "0:a:0", "-vn", "-ac", "1", "-ar", "48000", "-f", "s16le", "-").Output()
	if e != nil {
		t.Fatal(e)
	}
	if len(b) != 12000*48*2 || len(decoded) < 52000*48*4 {
		t.Fatal("unexpected decoded source or program length")
	}
	want := make([]int16, 52000*48)
	for _, cut := range []struct{ dst, start, end int }{{20000, 0, 4000}, {24000, 6000, 12000}, {40000, 0, 12000}} {
		for i := cut.start * 48; i < cut.end*48; i++ {
			v := float64(int16(binary.LittleEndian.Uint16(b[i*2:])))
			if version == 4 && cut.dst == 40000 && i < 48000 {
				v *= float64(i) / 47999
			}
			want[cut.dst*48+i-cut.start*48] = int16(v)
		}
	}
	var energy, squaredError, cross, actualEnergy float64
	for i, x := range want {
		for channel := 0; channel < 2; channel++ {
			a := float64(int16(binary.LittleEndian.Uint16(decoded[i*4+channel*2:])))
			v := float64(x)
			energy += v * v
			squaredError += (a - v) * (a - v)
			cross += a * v
			actualEnergy += a * a
		}
	}
	nrmse := math.Sqrt(squaredError / energy)
	correlation := cross / math.Sqrt(energy*actualEnergy)
	if nrmse > 0.08 || correlation < 0.995 {
		t.Fatalf("authored cut PCM oracle nrmse=%g correlation=%g", nrmse, correlation)
	}
	return domain.Row{"intendedStereoSamples": 52000 * 48, "normalizedRMSE": nrmse, "correlation": correlation, "maxNormalizedRMSE": 0.08, "minCorrelation": 0.995, "scope": "all intended 52s stereo samples; AAC tail padding excluded; selected U1 deletion and unselected U2 preservation"}
}
func TestPaperExistingHTTPRealCandidateAndCommittedMedia(t *testing.T) {
	for _, version := range []int{2, 3, 4, 5} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			f := newPaperHTTPFixture(t, version)
			base := "/api/v1/projects/" + f.project.ID
			asRow(t, request(f.api, "POST", base+"/paper-edits/existing/preview", f.request, nil, ""), 401)
			asRow(t, request(f.api, "POST", base+"/paper-edits/existing/preview", f.request, f.cookie, "invalid"), 403)
			p := paperHTTPPreview(t, f)
			if p.Plan.Cut.StartTick != 24000 || p.Plan.Cut.EndTick != 26000 || p.Plan.ActualProgramDurationDelta != 0 || p.Plan.ProgramDurationAfterTick != 52000 {
				t.Fatal("wrong absolute cut or unselected tail")
			}
			before := programHTTPState(t, f.assetSearchHTTPFixture)
			w := request(f.api, "POST", base+"/paper-edits/existing/program-plan", PaperExistingProgramRequest{p.Plan, domain.Row{"mode": "final", "width": 320, "height": 180}}, f.cookie, f.csrf)
			row := asRow(t, w, 200)
			kind := map[int]string{2: "program", 3: "program-v3", 4: "program-v4", 5: "program-v5"}[version]
			if domain.Number(row, "renderVersion") != float64(version) || row["previewKind"] != kind || row["paperPlanDigest"] != p.Plan.Digest {
				t.Fatal("response discriminator mismatch")
			}
			render := domain.DecodeRow(row["render"])
			plan := domain.DecodeRow(render["plan"])
			digest := domain.String(plan, "planDigest")
			rid := domain.ID()
			w = request(f.api, "POST", base+"/render-preview/"+kind+"/prepare", domain.Row{"branchId": f.project.BranchID, "planDigest": digest, "requestId": rid}, f.cookie, f.csrf)
			if w.Code != 200 && w.Code != 202 {
				t.Fatal(w.Code, w.Body.String())
			}
			var preview domain.ProgramPreviewResponse
			json.Unmarshal(w.Body.Bytes(), &preview)
			deadline := time.Now().Add(60 * time.Second)
			for preview.Status == "preparing" && time.Now().Before(deadline) {
				time.Sleep(50 * time.Millisecond)
				w = request(f.api, "GET", preview.StatusURL, nil, f.cookie, "")
				asRow(t, w, 200)
				json.Unmarshal(w.Body.Bytes(), &preview)
			}
			if preview.Status != "ready" || preview.Proxy == nil || preview.Plan.PlanDigest != digest {
				t.Fatal("candidate not ready", preview)
			}
			proxy := request(f.api, "GET", preview.Proxy.URL, nil, f.cookie, "")
			if proxy.Code != 200 {
				t.Fatal(proxy.Code, proxy.Body.String())
			}
			if !reflect.DeepEqual(before, programHTTPState(t, f.assetSearchHTTPFixture)) {
				t.Fatal("candidate wrote business")
			}
			temp := t.TempDir()
			candidate := filepath.Join(temp, "candidate.mp4")
			os.WriteFile(candidate, proxy.Body.Bytes(), 0600)
			c := paperHTTPApply(t, f, p)
			snap := paperHTTPSnapshot(t, f.assetSearchHTTPFixture)
			paperSave(t, "applied-snapshot.json", snap)
			paperSave(t, "paper-preview.json", p)
			if err := data.ValidateCaptionSources(snap); err != nil {
				t.Fatal(err)
			}
			if len(snap.Captions) != 2 {
				t.Fatal("captions not grouped")
			}
			for _, clip := range snap.Clips {
				if clip["id"] == f.u2 && (domain.Number(clip, "startTick") != 40000 || domain.Number(clip, "durationTick") != 12000) {
					t.Fatal("same-asset unselected usage changed")
				}
			}
			stale := request(f.api, "GET", preview.Proxy.URL, nil, f.cookie, "")
			if stale.Code < 400 {
				t.Fatal("old candidate remained playable after application")
			}
			current := filepath.Join(temp, "committed.mp4")
			var report any
			var err error
			switch version {
			case 2:
				_, q, e := f.api.Media.Compile(context.Background(), f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 320, Height: 180})
				if e != nil {
					t.Fatal(e)
				}
				report, err = media.RenderFromPlan(context.Background(), q, f.api.Media.Resolver(f.actor), current, f.api.Media.Compiler)
			case 3:
				_, q, e := f.api.Media.CompileV3(context.Background(), f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 320, Height: 180})
				if e != nil {
					t.Fatal(e)
				}
				report, err = media.RenderFromPlanV3(context.Background(), q, f.api.Media.Resolver(f.actor), current, f.api.Media.Compiler)
			case 5:
				_, q, e := f.api.Media.CompileV5(context.Background(), f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 320, Height: 180})
				if e != nil {
					t.Fatal(e)
				}
				report, err = media.RenderFromPlanV5(context.Background(), q, f.api.Media.Resolver(f.actor), current, f.api.Media.Compiler)
			case 4:
				_, q, e := f.api.Media.CompileV4(context.Background(), f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 320, Height: 180})
				if e != nil {
					t.Fatal(e)
				}
				report, err = media.RenderFromPlanV4(context.Background(), q, f.api.Media.Resolver(f.actor), current, f.api.Media.Compiler)
			}
			if err != nil {
				t.Fatal(err)
			}
			metrics := domain.Row{"renderVersion": version, "previewKind": kind, "candidateDigest": digest, "paperPlanDigest": p.Plan.Digest, "unselectedUsageId": f.u2}
			for _, k := range []string{"rgb", "pcm"} {
				a, b := paperDecode(t, candidate, k), paperDecode(t, current, k)
				if !bytes.Equal(a, b) {
					t.Fatalf("candidate and committed decoded %s differ", k)
				}
				h := sha256.Sum256(a)
				metrics[k+"SHA256"] = hex.EncodeToString(h[:])
				metrics[k+"Bytes"] = len(a)
				if k == "rgb" && len(a) != 1300*320*180*3 {
					t.Fatal("wrong frame count")
				}
			}
			frames := paperDecode(t, current, "rgb")
			for _, r := range []struct {
				frame int
				rgb   [3]int
			}{{599, [3]int{23, 75, 114}}, {600, [3]int{40, 108, 82}}, {749, [3]int{40, 108, 82}}, {750, [3]int{17, 21, 27}}, {1099, [3]int{23, 75, 114}}, {1100, [3]int{212, 139, 54}}, {1149, [3]int{212, 139, 54}}, {1150, [3]int{40, 108, 82}}} {
				offset := r.frame*320*180*3 + (5*320+5)*3
				for i := 0; i < 3; i++ {
					d := int(frames[offset+i]) - r.rgb[i]
					if d < -8 || d > 8 {
						t.Fatalf("frame %d channel %d expected %d actual %d", r.frame, i, r.rgb[i], frames[offset+i])
					}
				}
			}
			metrics["cutBoundaryFramesPassed"] = true
			metrics["authoredPCMOracle"] = paperPCMOracle(t, f.source, paperDecode(t, current, "pcm"), version)
			route := base + "/paper-edits/existing/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
			receipt := asRow(t, request(New(f.store, f.api.Assets), "GET", route, nil, f.cookie, ""), 200)
			if receipt["state"] != "accepted" {
				t.Fatal(receipt)
			}
			undoRequest := domain.PaperExistingUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: c.CommandID}
			w = request(f.api, "POST", base+"/paper-edits/existing/undo-preview", undoRequest, f.cookie, f.csrf)
			asRow(t, w, 200)
			var undo domain.PaperExistingUndoPreview
			json.Unmarshal(w.Body.Bytes(), &undo)
			uc := textHTTPCommand(f.assetSearchHTTPFixture, domain.PaperExistingUndo, domain.Row{"plan": undo.Plan}, undo.CommandScope.EntityIDs, undo.ExpectedRevisions)
			uc.CommandID = undoRequest.CommandID
			uc.Scope = undo.CommandScope
			textHTTPExecute(t, f.assetSearchHTTPFixture, uc)
			if len(paperHTTPSnapshot(t, f.assetSearchHTTPFixture).Captions) != 3 {
				t.Fatal("undo omitted caption")
			}
			paperSave(t, "preview-response.json", row)
			paperSave(t, "accepted-receipt.json", receipt)
			paperSave(t, "committed-report.json", report)
			paperSave(t, "decoded-comparison.json", metrics)
			if dir := os.Getenv("ORAFO_PAPER_EXISTING_EVIDENCE"); dir != "" {
				out := filepath.Join(dir, t.Name())
				os.WriteFile(filepath.Join(out, "candidate.mp4"), proxy.Body.Bytes(), 0600)
				b, e := os.ReadFile(current)
				if e != nil {
					t.Fatal(e)
				}
				os.WriteFile(filepath.Join(out, "committed.mp4"), b, 0600)
			}
		})
	}
}

func TestPaperExistingHTTPOriginalReceiptAndDurableRejection(t *testing.T) {
	f := newPaperHTTPFixture(t, 2)
	base := "/api/v1/projects/" + f.project.ID
	p := paperHTTPPreview(t, f)
	c := textHTTPCommand(f.assetSearchHTTPFixture, domain.PaperExistingApply, domain.Row{"plan": p.Plan}, p.CommandScope.EntityIDs, p.ExpectedRevisions)
	c.CommandID = f.request.CommandID
	c.Scope = p.CommandScope
	route := base + "/paper-edits/existing/commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	before := programHTTPState(t, f.assetSearchHTTPFixture)
	asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), 404)
	if !reflect.DeepEqual(before, programHTTPState(t, f.assetSearchHTTPFixture)) {
		t.Fatal("unknown GET wrote business")
	}
	asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, "wrong-csrf"), 403)
	asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), 404)
	// This is a real later edit. Its revision invalidates the entire prior plan.
	entity := p.Plan.Source.EntityID
	textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "entity.update", domain.Row{"id": entity, "title": "Later unrelated title"}, []string{entity}, map[string]int64{entity: 1}))
	before = programHTTPState(t, f.assetSearchHTTPFixture)
	rejected := asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, f.csrf), 409)
	if rejected["code"] != "paper_existing_rejected" {
		t.Fatal(rejected)
	}
	r := asRow(t, request(f.api, "GET", route, nil, f.cookie, ""), 409)
	admission := domain.DecodeRow(domain.DecodeRow(r["details"])["paperExistingAdmission"])
	semantic := domain.DecodeRow(c)
	delete(semantic, "editLeases")
	if admission["state"] != "rejected" || admission["kind"] != "paper-edit-existing-command" || !reflect.DeepEqual(domain.DecodeRow(admission["request"]), semantic) {
		t.Fatal("missing full original rejection semantics")
	}
	asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, f.csrf), 409)
	if !reflect.DeepEqual(before, programHTTPState(t, f.assetSearchHTTPFixture)) {
		t.Fatal("rejection changed business")
	}
	c.CorrelationID = domain.ID()
	conflict := asRow(t, request(f.api, "POST", base+"/commands", c, f.cookie, f.csrf), 409)
	if conflict["code"] != "idempotency_conflict" {
		t.Fatal(conflict)
	}
	paperSave(t, "durable-rejection.json", r)
}

func TestPaperExistingHTTPCandidateTamperAndRevokedAccess(t *testing.T) {
	f := newPaperHTTPFixture(t, 2)
	base := "/api/v1/projects/" + f.project.ID
	p := paperHTTPPreview(t, f)
	input := PaperExistingProgramRequest{p.Plan, domain.Row{"mode": "final", "width": 320, "height": 180}}
	before := programHTTPState(t, f.assetSearchHTTPFixture)
	for _, which := range []string{"foreign-actor", "forged-effect", "arbitrary-snapshot"} {
		body := domain.DecodeRow(input)
		plan := domain.DecodeRow(body["plan"])
		switch which {
		case "foreign-actor":
			scope := domain.DecodeRow(plan["scope"])
			scope["actorId"] = domain.ID()
			plan["scope"] = scope
		case "forged-effect":
			plan["removedTargetDurationTick"] = 1999
		case "arbitrary-snapshot":
			body["snapshot"] = domain.Row{"clips": []any{}}
		}
		body["plan"] = plan
		w := request(f.api, "POST", base+"/paper-edits/existing/program-plan", body, f.cookie, f.csrf)
		if w.Code < 400 || w.Code >= 500 {
			t.Fatalf("%s accepted: %d", which, w.Code)
		}
	}
	if !reflect.DeepEqual(before, programHTTPState(t, f.assetSearchHTTPFixture)) {
		t.Fatal("rejected candidate wrote business")
	}
	file, e := f.api.Assets.Resolve(context.Background(), f.actor, p.Plan.Source.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, []byte("damaged isolated original"), 0600); e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "POST", base+"/paper-edits/existing/program-plan", input, f.cookie, f.csrf)
	if w.Code < 400 || w.Code >= 500 {
		t.Fatal("damaged original candidate allowed", w.Code, w.Body.String())
	}
	if _, e = f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	w = request(f.api, "POST", base+"/paper-edits/existing/program-plan", input, f.cookie, f.csrf)
	if w.Code < 400 || w.Code >= 500 {
		t.Fatal("revoked access allowed")
	}
}
