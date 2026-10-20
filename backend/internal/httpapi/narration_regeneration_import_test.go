package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"go.temporal.io/sdk/worker"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/media"
)

func (x *narrationRegenFixture) regenerationArchiveImport(mixed harness.NarrationSoundResultV1, subtitles domain.NarrationSubtitlePlanV1) {
	x.t.Helper()
	v := x.read()
	in := domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: x.invocation, BranchID: x.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest}
	var prepared, again NarrationPreparedPackageResponseV1
	x.call("POST", x.base+"package-preview", in, &prepared)
	x.call("POST", x.base+"package-preview", in, &again)
	if !reflect.DeepEqual(prepared, again) || prepared.Plan.Manifest.SourceProject == nil {
		x.t.Fatal("source package not fixed by real preview")
	}
	x.step(domain.NarrationStepOperationV1{Kind: "package-publish", Package: &domain.NarrationPackageAcceptanceV1{PlanDigest: prepared.Plan.Digest, ArchiveSHA256: prepared.ArchiveSHA256, ArchiveSize: prepared.ArchiveSize, Confirmed: true}})
	v = x.read()
	if len(v.Packages) != 1 || v.Stage != "complete" {
		x.t.Fatal("actual package not completed")
	}
	download := request(x.f.api, "GET", "/api/v1/assets/"+v.Packages[0].AssetID+"/file", nil, x.f.cookie, "")
	if download.Code != 200 || int64(download.Body.Len()) != prepared.ArchiveSize || domain.ScriptHash(download.Body.String()) != prepared.ArchiveSHA256 {
		x.t.Fatal("actual fixed package download differs", download.Code)
	}
	outer, e := zip.NewReader(bytes.NewReader(download.Body.Bytes()), int64(download.Body.Len()))
	if e != nil {
		x.t.Fatal(e)
	}
	var source []byte
	for _, entry := range outer.File {
		if entry.Name == "source.orafo.zip" {
			source, e = readArchiveFile(entry, 100<<20)
			if e != nil {
				x.t.Fatal(e)
			}
		}
	}
	if int64(len(source)) != prepared.Plan.Manifest.SourceProject.Size || domain.ScriptHash(string(source)) != prepared.Plan.Manifest.SourceProject.SHA256 {
		x.t.Fatal("source archive pin differs")
	}
	snapshot, assetBytes := x.regenerationReadZIP(source)
	if len(snapshot.Captions) != 3 || len(snapshot.Transcripts) != 3 || len(snapshot.Clips) != 1 {
		x.t.Fatal("current source, captions or transcript omitted", len(snapshot.Captions), len(snapshot.Transcripts), len(snapshot.Clips))
	}
	if _, ok := assetBytes[mixed.Mix.SHA256]; !ok {
		x.t.Fatal("fixed mix bytes absent from original source")
	}
	for _, track := range subtitles.Tracks {
		if _, ok := assetBytes[track.SHA256]; !ok {
			x.t.Fatal("accepted individual sentence bytes absent from source", track.SentenceID)
		}
	}
	x.regenerationCheckCues(snapshot, subtitles)
	imported := x.regenerationImport(source, "单句重做后的可编辑工程")
	before, e := x.f.store.Snapshot(x.ctx, x.f.actor, imported.Project.ID)
	if e != nil {
		x.t.Fatal(e)
	}
	x.regenerationCheckCues(before, subtitles)
	for _, asset := range before.Assets {
		sha := domain.String(asset, "sha256")
		original, ok := assetBytes[sha]
		if !ok {
			x.t.Fatal("import substituted a source asset")
		}
		id := domain.String(asset, "id")
		r := request(x.f.api, "GET", "/api/v1/assets/"+id+"/file", nil, x.f.cookie, "")
		if r.Code != 200 || !bytes.Equal(r.Body.Bytes(), original) {
			x.t.Fatal("imported asset bytes differ", id, r.Code)
		}
	}
	// Re-render the imported editable timeline using the original accepted media
	// workflow. The complete decoded PCM must match the fixed mix, not a sample.
	x.regenerationRenderImported(imported, mixed)
	before, e = x.f.store.Snapshot(x.ctx, x.f.actor, imported.Project.ID)
	if e != nil {
		x.t.Fatal(e)
	}
	cues := append([]domain.Row{}, before.Captions...)
	sort.Slice(cues, func(i, j int) bool { return domain.Number(cues[i], "startTick") < domain.Number(cues[j], "startTick") })
	middle := cues[1]
	captionID := domain.String(middle, "id")
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: x.f.actor.WorkspaceID, ProjectID: imported.Project.ID, BranchID: imported.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: x.f.actor.UserID}, Type: "caption.upsert", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{captionID: int64(domain.Number(middle, "revision"))}, Payload: mustNarrationJSON(domain.Row{"id": captionID, "startTick": middle["startTick"], "endTick": middle["endTick"], "timebase": 1000, "text": "回开后只修改第二句字幕。", "style": middle["style"]})}
	x.call("POST", "/api/v1/projects/"+imported.Project.ID+"/commands", httpLeaseCommand(x.t, x.f.api, x.f.cookie, x.f.csrf, command), nil)
	after, e := x.f.store.Snapshot(x.ctx, x.f.actor, imported.Project.ID)
	if e != nil {
		x.t.Fatal(e)
	}
	if !reflect.DeepEqual(before.Clips, after.Clips) || !reflect.DeepEqual(before.Takes, after.Takes) || !reflect.DeepEqual(before.Assets, after.Assets) || !reflect.DeepEqual(before.Transcripts, after.Transcripts) {
		x.t.Fatal("one caption edit changed source audio or original alignment")
	}
	unchanged := 0
	for _, a := range after.Captions {
		for _, b := range before.Captions {
			if a["id"] == b["id"] && a["id"] != captionID {
				if !reflect.DeepEqual(a, b) {
					x.t.Fatal("unrelated output caption changed")
				}
				unchanged++
			}
		}
	}
	if unchanged != 2 {
		x.t.Fatal("did not preserve unaffected captions")
	}
	exported := request(x.f.api, "GET", "/api/v1/projects/"+imported.Project.ID+"/export?format=zip&branchId="+imported.Project.BranchID, nil, x.f.cookie, "")
	if exported.Code != 200 {
		x.t.Fatal("original editable export failed", exported.Code, exported.Body.String())
	}
	reexport, againBytes := x.regenerationReadZIP(exported.Body.Bytes())
	for sha, b := range assetBytes {
		if !bytes.Equal(b, againBytes[sha]) {
			x.t.Fatal("editable export lost original asset bytes", sha)
		}
	}
	found := false
	for _, caption := range reexport.Captions {
		if domain.String(caption, "text") == "回开后只修改第二句字幕。" {
			found = true
		}
	}
	if !found {
		x.t.Fatal("caption edit absent from actual export")
	}
	reimported := x.regenerationImport(exported.Body.Bytes(), "二次导入重做后的工程")
	reopened, e := x.f.store.Snapshot(x.ctx, x.f.actor, reimported.Project.ID)
	if e != nil {
		x.t.Fatal(e)
	}
	found = false
	for _, caption := range reopened.Captions {
		if domain.String(caption, "text") == "回开后只修改第二句字幕。" {
			found = true
		}
	}
	if !found || len(reopened.Transcripts) != 3 {
		x.t.Fatal("second actual import lost editable proof")
	}
	x.save("package-and-import", domain.Row{"package": prepared, "published": v.Packages[0], "sourceSnapshot": snapshot, "firstImport": imported, "editedSnapshot": after, "secondImport": reimported, "reopenedSnapshot": reopened, "sourceZIPHash": domain.ScriptHash(string(source)), "editedZIPHash": domain.ScriptHash(exported.Body.String()), "actualUserListening": false})
	if x.wireDir != "" {
		for name, b := range map[string][]byte{"package.zip": download.Body.Bytes(), "source.orafo.zip": source, "edited.orafo.zip": exported.Body.Bytes()} {
			if e = os.WriteFile(filepath.Join(x.wireDir, name), b, 0644); e != nil {
				x.t.Fatal(e)
			}
		}
	}
}

func (x *narrationRegenFixture) regenerationReadZIP(b []byte) (domain.Snapshot, map[string][]byte) {
	x.t.Helper()
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		x.t.Fatal(e)
	}
	var snap domain.Snapshot
	assets := map[string][]byte{}
	for _, entry := range z.File {
		raw, e := readArchiveFile(entry, 100<<20)
		if e != nil {
			x.t.Fatal(e)
		}
		if entry.Name == "project.orafo.json" {
			if e = json.Unmarshal(raw, &snap); e != nil {
				x.t.Fatal(e)
			}
		}
		if strings.HasPrefix(entry.Name, "assets/") {
			assets[domain.ScriptHash(string(raw))] = raw
		}
	}
	if snap.Project.ID == "" || len(assets) == 0 {
		x.t.Fatal("not an actual editable source archive")
	}
	return snap, assets
}
func (x *narrationRegenFixture) regenerationCheckCues(snap domain.Snapshot, plan domain.NarrationSubtitlePlanV1) {
	x.t.Helper()
	cues := append([]domain.Row{}, snap.Captions...)
	sort.Slice(cues, func(i, j int) bool { return domain.Number(cues[i], "startTick") < domain.Number(cues[j], "startTick") })
	if len(cues) != len(plan.Cues) {
		x.t.Fatal("current cue count changed")
	}
	for i, c := range cues {
		p := plan.Cues[i]
		if domain.String(c, "text") != p.Text || int64(domain.Number(c, "startTick")) != p.StartTick || int64(domain.Number(c, "endTick")) != p.EndTick {
			x.t.Fatal("source caption offsets differ", i, c, p)
		}
	}
}
func (x *narrationRegenFixture) regenerationImport(b []byte, title string) data.ImportResult {
	x.t.Helper()
	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	part, e := form.CreateFormFile("file", "source.orafo.zip")
	if e != nil {
		x.t.Fatal(e)
	}
	if _, e = part.Write(b); e != nil {
		x.t.Fatal(e)
	}
	if e = form.WriteField("name", title); e != nil {
		x.t.Fatal(e)
	}
	if e = form.Close(); e != nil {
		x.t.Fatal(e)
	}
	q := httptest.NewRequest("POST", "/api/v1/projects/import", &upload)
	q.AddCookie(x.f.cookie)
	q.Header.Set("X-CSRF-Token", x.f.csrf)
	q.Header.Set("Idempotency-Key", domain.ID())
	q.Header.Set("Content-Type", form.FormDataContentType())
	r := httptest.NewRecorder()
	x.f.api.ServeHTTP(r, q)
	asRow(x.t, r, 201)
	var out data.ImportResult
	if e = json.Unmarshal(r.Body.Bytes(), &out); e != nil {
		x.t.Fatal(e)
	}
	return out
}
func (x *narrationRegenFixture) regenerationRenderImported(imported data.ImportResult, mixed harness.NarrationSoundResultV1) {
	x.t.Helper()
	base := "/api/v1/projects/" + imported.Project.ID
	var view AudioDeliveryPlanResponse
	x.call("GET", base+"/audio-render-plan?branchId="+imported.Project.BranchID, nil, &view)
	p := view.Plan
	body := data.AudioDeliveryRequest{ID: domain.ID(), ActorID: x.f.actor.UserID, WorkspaceID: x.f.actor.WorkspaceID, BranchID: p.Scope.BranchID, ExpectedPlanDigest: p.PlanDigest, ExpectedProfileDigest: p.ExecutionProfile.Digest, ProjectRevision: p.Scope.ProjectRevision, BranchHeadRevision: p.Scope.BranchHeadRevision, TimelineRevision: p.Scope.TimelineRevision}
	x.f.api.AudioDeliveryReady = func(context.Context) error { return nil }
	r := request(x.f.api, "POST", base+"/audio-renders", body, x.f.cookie, x.f.csrf)
	asRow(x.t, r, 202)
	w := worker.New(x.tc, media.AudioDeliveryTaskQueueV1, worker.Options{MaxConcurrentActivityExecutionSize: 1})
	media.RegisterAudioDeliveryV1(w, x.f.store, x.f.api.Assets)
	if e := w.Start(); e != nil {
		x.t.Fatal(e)
	}
	defer w.Stop()
	if e := audioJobDispatch(x.ctx, x.f.store, x.tc); e != nil {
		x.t.Fatal(e)
	}
	if e := x.tc.GetWorkflow(x.ctx, "orafo-export-"+body.ID, "").Get(x.ctx, nil); e != nil {
		x.t.Fatal(e)
	}
	var receipt data.AudioDeliveryReceipt
	x.call("GET", base+"/audio-renders/"+body.ID, nil, &receipt)
	if receipt.Status != "succeeded" {
		x.t.Fatal("imported timeline original render not succeeded", receipt)
	}
	actual := x.decodeAudio(receipt.AssetID, "s24le", "pcm_s24le")
	expected := x.decodeAudio(mixed.Mix.AssetID, "s24le", "pcm_s24le")
	if !bytes.Equal(actual, expected) {
		x.t.Fatal("full imported editable timeline PCM differs from fixed mix", len(actual), len(expected))
	}
	x.save("imported-actual-render", domain.Row{"plan": view, "receipt": receipt, "fullPCMEqual": true, "fullPCMSHA256": domain.ScriptHash(string(actual)), "bytes": len(actual), "actualTemporal": true})
}
