package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/media"
)

func interviewHTTPRetainActualFile(t *testing.T, f assetSearchHTTPFixture, asset, name string) {
	t.Helper()
	root := os.Getenv("ORAFO_INTERVIEW_WIRE")
	if root == "" {
		return
	}
	w := request(f.api, "GET", "/api/v1/assets/"+asset+"/file", nil, f.cookie, "")
	if w.Code != 200 {
		t.Fatal("actual file download", w.Code)
	}
	dir := filepath.Join(root, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, name), w.Body.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
}
func interviewHTTPFixedPackage(t *testing.T, f assetSearchHTTPFixture, a *harness.Activities, in harness.InterviewMethodInvocationRequestV1, auditions []data.InterviewPackageAudioSelectionV1, coverReview string, decode func(string, string, any, any)) {
	t.Helper()
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/interview-methods/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	var state data.InterviewMethodRecordV1
	decode("GET", base+q, nil, &state)
	input := data.InterviewPackageRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, OperationID: domain.ID(), ExpectedRevision: state.Revision, Name: "合成访谈完整技术交付包", AudioReviews: auditions, CoverReviewID: coverReview}
	omitted := input
	omitted.AudioReviews = auditions[:1]
	if w := request(f.api, "POST", base+"/package-preview", omitted, f.cookie, f.csrf); w.Code != 409 {
		t.Fatal("omitted independent excerpt was allowed", w.Code, w.Body.String())
	}
	var preview data.InterviewPackagePlanV1
	decode("POST", base+"/package-preview", input, &preview)
	if len(preview.Manifest.Sequences) != len(auditions) || len(preview.Manifest.Files) < 20 || preview.ArchiveBytes < 1 {
		t.Fatal("incomplete actual fixed package", preview)
	}
	// The publicly submitted original primitive cannot borrow its reserved ID.
	if w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", preview.Command, f.cookie, f.csrf); w.Code != 403 {
		t.Fatal("public primitive bypassed method package", w.Code, w.Body.String())
	}
	if _, e := f.store.Execute(ctx, f.actor, preview.Command); e == nil {
		t.Fatal("generic original Store bypassed reserved package command")
	}
	// A real project edit after preview must yield a durable explicit rejection.
	// It cannot poison the reserved successful package command or mark completion.
	stale := preview
	noteID := domain.ID()
	notePayload, e := json.Marshal(domain.Row{"id": noteID, "type": "note", "title": "完整包预览之后的原项目备注", "x": 0, "y": 0})
	if e != nil {
		t.Fatal(e)
	}
	edit := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: preview.Command.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{noteID}}, ExpectedRevisions: map[string]int64{noteID: 0}, Payload: notePayload}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, edit), f.cookie, f.csrf), 200)
	var denied, deniedAgain data.InterviewPackageReceiptV1
	decode("POST", base+"/packages", InterviewPackagePublishHTTPV1{Plan: stale}, &denied)
	decode("GET", base+"/packages/"+stale.Request.OperationID+q, nil, &deniedAgain)
	if denied.State != "rejected" || denied.Code != "interview_package_changed" || denied.Result != nil || denied.AssetID != "" || !reflect.DeepEqual(denied, deniedAgain) {
		t.Fatal("stale package rejection did not retain the exact original request", denied)
	}
	decode("POST", base+"/packages", InterviewPackagePublishHTTPV1{Plan: stale}, &deniedAgain)
	if !reflect.DeepEqual(denied, deniedAgain) {
		t.Fatal("rejected original package replay changed")
	}
	input.OperationID = domain.ID()
	decode("POST", base+"/package-preview", input, &preview)
	publication := InterviewPackagePublishHTTPV1{Plan: preview}
	encoded, e := json.Marshal(publication)
	var decoded InterviewPackagePublishHTTPV1
	if e != nil || json.Unmarshal(encoded, &decoded) != nil || !reflect.DeepEqual(decoded, publication) {
		t.Fatal("actual complete package HTTP request did not round trip", e)
	}
	before, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, preview.Command.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	// Synthetic failure at the final outbox insertion, AFTER asset import, package
	// receipt and parent transition. All four must roll back together.
	_, e = f.store.Pool.Exec(ctx, `CREATE FUNCTION synthetic_interview_package_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.message_id='`+input.OperationID+`' THEN RAISE EXCEPTION 'synthetic final outbox fault'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_interview_package_fail BEFORE INSERT ON production_outbox FOR EACH ROW EXECUTE FUNCTION synthetic_interview_package_fail()`)
	if e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "POST", base+"/packages", publication, f.cookie, f.csrf)
	if w.Code != 500 {
		t.Fatal("request did not reach synthetic final transaction fault", w.Code, w.Body.String())
	}
	after, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, preview.Command.BranchID)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("failed package left original domain writes", e)
	}
	var count int
	var parent string
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM interview_method_packages WHERE invocation_id=$1)+(SELECT count(*) FROM commands WHERE id=$2)`, in.InvocationID, preview.Command.CommandID).Scan(&count); e != nil || count != 0 {
		t.Fatal("failed final transaction left receipt/command", e, count)
	}
	if e = f.store.Pool.QueryRow(ctx, `SELECT r.state FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.id=$1`, in.InvocationID).Scan(&parent); e != nil || parent == "succeeded" {
		t.Fatal("failed final transaction falsely completed parent", e, parent)
	}
	if _, e = f.store.Pool.Exec(ctx, `DROP TRIGGER synthetic_interview_package_fail ON production_outbox; DROP FUNCTION synthetic_interview_package_fail()`); e != nil {
		t.Fatal(e)
	}
	var missing data.InterviewPackageReceiptV1
	decode("GET", base+"/packages/"+input.OperationID+q, nil, &missing)
	if missing.State != "not_found" {
		t.Fatal("rolled back transaction falsely had result")
	}
	var receipt, restored data.InterviewPackageReceiptV1
	// Two simultaneous callers use the exact original fixed identity and body.
	answers := make(chan []byte, 2)
	errors := make(chan int, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			response := request(f.api, "POST", base+"/packages", publication, f.cookie, f.csrf)
			answers <- response.Body.Bytes()
			errors <- response.Code
		}()
	}
	close(start)
	for i := 0; i < 2; i++ {
		body, status := <-answers, <-errors
		if status != 200 {
			t.Fatal("concurrent original package publication did not recover", status, string(body))
		}
	}
	decode("POST", base+"/packages", publication, &receipt)
	decode("GET", base+"/packages/"+input.OperationID+q, nil, &restored)
	if receipt.State != "applied" || !reflect.DeepEqual(receipt, restored) || receipt.Result == nil {
		t.Fatal("original fixed package receipt differs", receipt)
	}
	decode("GET", base+"/packages/"+stale.Request.OperationID+q, nil, &deniedAgain)
	if !reflect.DeepEqual(denied, deniedAgain) {
		t.Fatal("successful new package rewrote the prior rejected request")
	}
	decode("GET", base+q, nil, &state)
	if !reflect.DeepEqual(state.CompletedPackage, &receipt) {
		t.Fatal("current original state did not expose exact completed package")
	}
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_outbox WHERE plan_id=$1 AND message_id=$2`, in.InvocationID, input.OperationID).Scan(&count); e != nil || count != 1 {
		t.Fatal("concurrent package created duplicate original wakeup", count, e)
	}
	if os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS") == "" {
		if tick, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID}); e != nil || !tick.Done {
			t.Fatal("full original fixed package did not complete parent", e, tick)
		}
	}
	saved := f.api.InterviewLocal
	f.api.InterviewLocal = nil
	decode("POST", base+"/packages", publication, &restored)
	f.api.InterviewLocal = saved
	if !reflect.DeepEqual(receipt, restored) {
		t.Fatal("historical package replay changed")
	}
	if w := request(f.api, "POST", base+"/cover-preview", harness.InterviewCoverRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, OperationID: domain.ID()}, f.cookie, f.csrf); w.Code != 409 {
		t.Fatal("complete package allowed fresh production", w.Code, w.Body.String())
	}
	archive := request(f.api, "GET", "/api/v1/assets/"+receipt.AssetID+"/file", nil, f.cookie, "")
	if archive.Code != 200 || int64(archive.Body.Len()) != preview.ArchiveBytes || data.Hash(archive.Body.String()) != preview.ArchiveSHA256 {
		t.Fatal("actual original package download differs", archive.Code)
	}
	z, e := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	files := map[string][]byte{}
	for _, file := range z.File {
		r, e := file.Open()
		if e != nil {
			t.Fatal(e)
		}
		body, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		files[file.Name] = body
	}
	if len(files) != len(preview.Manifest.Files)+1 || data.Hash(string(files["manifest.json"])) != preview.ManifestSHA256 {
		t.Fatal("actual zip manifest mismatch")
	}
	for _, file := range preview.Manifest.Files {
		if int64(len(files[file.Path])) != file.Bytes || data.Hash(string(files[file.Path])) != file.SHA256 {
			t.Fatal("actual full ZIP entry differs", file.Path)
		}
	}
	for _, sequence := range preview.Manifest.Sequences {
		t.Run("fixed-zip-edit-and-reexport-"+sequence.Key, func(t *testing.T) {
			interviewPackageZIPReedit(t, f, files[sequence.Key+"/source.orafo.zip"], sequence, files[sequence.Key+"/audio.wav"])
		})
	}
	interviewHTTPRetainActualFile(t, f, receipt.AssetID, "actual-fixed-package.zip")
}
func interviewPackageZIPReedit(t *testing.T, f assetSearchHTTPFixture, archive []byte, sequence data.InterviewPackageSequenceV1, originalWAV []byte) {
	t.Helper()
	ctx := context.Background()
	loaded := asRow(t, importRequest(f.api, archive, "固定包内原工程回开", domain.ID(), f.cookie, f.csrf), 201)
	project := domain.String(domain.DecodeRow(loaded["project"]), "id")
	if project == f.project.ID {
		t.Fatal("source import borrowed original authority")
	}
	snap, e := f.store.Snapshot(ctx, f.actor, project)
	if e != nil {
		t.Fatal(e)
	}
	if len(snap.Clips) < 1 || len(snap.Captions) < 1 || len(snap.PaperEdits) != 1 {
		t.Fatal("editable original source graph missing")
	}
	service := media.NewPlanService(f.store, f.api.Assets)
	defer service.Close()
	pcm := func(file string) []byte {
		raw, e := exec.Command("ffmpeg", "-v", "error", "-i", file, "-f", "s24le", "-acodec", "pcm_s24le", "-ac", "2", "-ar", "48000", "-").Output()
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	render := func(label string) []byte {
		_, plan, e := service.CompileAudioDelivery(ctx, f.actor, project, snap.Project.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		if plan.Output.ProgramDurationTick != sequence.DurationTick {
			t.Fatal("imported duration differs")
		}
		file := filepath.Join(t.TempDir(), label+".wav")
		if _, e = media.RenderAudioDeliveryV1(ctx, plan, service.Resolver(f.actor), file); e != nil {
			t.Fatal(e)
		}
		return pcm(file)
	}
	original := filepath.Join(t.TempDir(), "original.wav")
	if e = os.WriteFile(original, originalWAV, 0600); e != nil {
		t.Fatal(e)
	}
	baseline := pcm(original)
	if !bytes.Equal(baseline, render("reopened")) {
		t.Fatal("fixed source ZIP changed complete original waveform")
	}
	execute := func(kind string, payload domain.Row, entities []string, revision map[string]int64) {
		c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: project, BranchID: snap.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: kind, Scope: domain.Scope{EntityIDs: entities}, ExpectedRevisions: revision, Payload: mustComicJSON(payload)}
		asRow(t, request(f.api, "POST", "/api/v1/projects/"+project+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	}
	for _, clip := range snap.Clips {
		payload := domain.Row{}
		for _, key := range []string{"id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate"} {
			payload[key] = clip[key]
		}
		payload["volume"] = 0.5
		execute("clip.upsert", payload, []string{domain.String(clip, "entityId")}, map[string]int64{domain.String(clip, "id"): int64(domain.Number(clip, "revision"))})
	}
	first := snap.Captions[0]
	for _, c := range snap.Captions {
		if domain.Number(c, "startTick") < domain.Number(first, "startTick") {
			first = c
		}
	}
	id := domain.String(first, "id")
	execute("caption.upsert", domain.Row{"id": id, "startTick": first["startTick"], "endTick": first["endTick"], "text": "源 ZIP 回开后实际字幕改稿", "timebase": 1000}, []string{}, map[string]int64{id: int64(domain.Number(first, "revision"))})
	changed := render("actual-gain-half")
	if len(changed) != len(baseline) {
		t.Fatal("gain edit changed complete sample count")
	}
	sample := func(b []byte) int32 {
		n := int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
		if n&0x800000 != 0 {
			n -= 1 << 24
		}
		return n
	}
	different := false
	for i := 0; i < len(changed); i += 3 {
		want, got := sample(baseline[i:i+3])/2, sample(changed[i:i+3])
		d := got - want
		if d < -1 || d > 1 {
			t.Fatal("actual edited full PCM gain differs", i, want, got)
		}
		different = different || got != sample(baseline[i:i+3])
	}
	if !different {
		t.Fatal("gain edit did not affect actual waveform")
	}
	edited, e := f.store.Snapshot(ctx, f.actor, project)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, c := range edited.Captions {
		found = found || (domain.String(c, "id") == id && domain.String(c, "text") == "源 ZIP 回开后实际字幕改稿")
	}
	if !found {
		t.Fatal("actual leased caption edit missing")
	}
	second := request(f.api, "GET", "/api/v1/projects/"+project+"/export?format=zip&branchId="+snap.Project.BranchID, nil, f.cookie, f.csrf)
	if second.Code != 200 {
		t.Fatal("edited original source could not reexport", second.Code)
	}
	reload := asRow(t, importRequest(f.api, second.Body.Bytes(), "改稿后再导出回开", domain.ID(), f.cookie, f.csrf), 201)
	next := domain.String(domain.DecodeRow(reload["project"]), "id")
	again, e := f.store.Snapshot(ctx, f.actor, next)
	if e != nil {
		t.Fatal(e)
	}
	found = false
	for _, c := range again.Captions {
		found = found || domain.String(c, "text") == "源 ZIP 回开后实际字幕改稿"
	}
	if !found {
		t.Fatal("second ZIP lost edited captions")
	}
	project = next
	snap = again
	if !bytes.Equal(changed, render("reimported-edit")) {
		t.Fatal("second actual ZIP changed edited full PCM")
	}
	if root := os.Getenv("ORAFO_INTERVIEW_WIRE"); root != "" {
		dir := filepath.Join(root, t.Name())
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		proof := domain.Row{"syntheticProvider": true, "actualHumanListening": false, "actualOriginalImport": true, "actualCaptionEdit": true, "actualGain": 0.5, "completePCMCompared": true, "actualSecondImport": true, "sourceArchiveSHA256": data.Hash(string(archive)), "reexportSHA256": data.Hash(second.Body.String()), "decodedBytes": len(changed)}
		raw, _ := json.MarshalIndent(proof, "", "  ")
		if e = os.WriteFile(filepath.Join(dir, "proof.json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "edited-source.orafo.zip"), second.Body.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
