package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/media"
	"orafo/internal/transcription"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
)

type narrationPackageASR struct{ calls int }

func (*narrationPackageASR) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (p *narrationPackageASR) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.calls++
	if in.DurationMillis != 4000 {
		return gateway.Transcript{}, domain.E("test_source", "wrong fixed range")
	}
	return gateway.Transcript{ProviderRequestID: "synthetic-package-asr", Duration: 4, Speakers: 1, Segments: []gateway.TranscriptSegment{{ID: 0, Start: .08, End: 1.2, Speaker: "narrator", Text: "清晨开门。"}, {ID: 1, Start: 1.4, End: 2.5, Speaker: "narrator", Text: "整理书架。"}, {ID: 2, Start: 2.8, End: 3.9, Speaker: "narrator", Text: "迎接读者。"}}}, nil
}

type narrationPackageHTTPFixture struct {
	f                 assetSearchHTTPFixture
	v                 harness.NarrationMethodInvocationV1
	base, root, query string
	original          domain.Asset
	call              func(string, string, any, any)
	read              func() harness.NarrationMethodInvocationV1
	step              func(domain.NarrationStepOperationV1) domain.NarrationStepReceiptV1
	asr               *narrationPackageASR
}

func narrationPackageHTTP(t *testing.T) *narrationPackageHTTPFixture {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("fixed actual audio renderer runs in isolated Linux")
	}
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	channel := gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}
	speech := channel
	speech.Model = "qwen3-tts-flash"
	g := &gateway.Gateway{ASR: channel, Speech: speech, SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	svc.Repo.NarrationAssets = f.api.Assets
	svc.Repo.NarrationAudioVerifier = media.NarrationSourceVerifier(f.api.Assets)
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	acts := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return f.store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	acts.Sink = func(c context.Context, r harness.Run, op string, a gateway.Artifact) (string, error) {
		_, take, e := f.api.Assets.RegisterOperationInBranchWithProvenance(c, f.actor, f.project.ID, f.project.BranchID, r.Scope.ObjectIDs[0], op, a.Name, a.MIME, bytes.NewReader(a.Data), domain.Row(a.Provenance))
		return "take:" + take.ID, e
	}
	entity := domain.ID()
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, Actor: domain.Actor{Kind: "user", ID: scope.ActorID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: mustNarrationJSON(domain.Row{"id": entity, "type": "audio", "title": "固定原声音", "content": "原声音来源说明", "properties": domain.Row{}, "x": 0, "y": 0})}
	if _, e := f.store.Execute(ctx, f.actor, command); e != nil {
		t.Fatal(e)
	}
	wav := make([]byte, 44+6000*48)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	copy(wav[8:12], "WAVE")
	copy(wav[12:16], "fmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 1)
	binary.LittleEndian.PutUint32(wav[24:28], 24000)
	binary.LittleEndian.PutUint32(wav[28:32], 48000)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:40], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	for i := 44; i+1 < len(wav); i += 2 {
		binary.LittleEndian.PutUint16(wav[i:i+2], uint16((i*31)%9000))
	}
	asset, take, e := f.api.Assets.RegisterOperationInBranch(ctx, f.actor, f.project.ID, f.project.BranchID, entity, domain.ID(), "固定原声.wav", "audio/wav", bytes.NewReader(wav))
	if e != nil {
		t.Fatal(e)
	}
	var revision int64
	if e = f.store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	install, ref := domain.ID(), "orafo.narration-caption@1.0.0"
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: scope.ProjectID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	in := harness.NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "media", Media: &domain.NarrationMediaSourceV1{EntityID: entity, EntityRevision: revision, TakeID: take.ID, TakeRevision: take.Revision, AssetID: asset.ID, SHA256: asset.SHA256, StartTick: 1000, EndTick: 5000, Timebase: 1000}}, OutputMode: "preserve-audio", OutputTitle: "原声字幕源工程", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxASROperations: 1, MaxASRMilliseconds: 4000, MaxLocalMixes: 1, MaxCommands: 100, MaxDurationSeconds: 600}, MaxConcurrent: 1}
	x := &narrationPackageHTTPFixture{f: f, original: asset, asr: &narrationPackageASR{}}
	x.base = "/api/v1/projects/" + f.project.ID + "/narration-method/"
	x.root = x.base + "invocations/" + in.InvocationID
	x.query = "?branchId=" + scope.BranchID
	x.call = func(method, path string, body, out any) {
		t.Helper()
		r := request(f.api, method, path, body, f.cookie, f.csrf)
		asRow(t, r, 200)
		if out != nil {
			if e := json.Unmarshal(r.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
	}
	x.read = func() harness.NarrationMethodInvocationV1 {
		t.Helper()
		var v harness.NarrationMethodInvocationV1
		x.call("GET", x.root+x.query, nil, &v)
		x.v = v
		return v
	}
	var preview harness.NarrationMethodPreviewV1
	x.call("POST", x.base+"preview", in, &preview)
	x.call("POST", x.base+"invocations", harness.CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, nil)
	x.step = func(op domain.NarrationStepOperationV1) domain.NarrationStepReceiptV1 {
		t.Helper()
		v := x.read()
		req := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Operation: op}
		var plan domain.NarrationStepPlanV1
		x.call("POST", x.base+"step-preview", req, &plan)
		if len(plan.RequiredEditLeases) != 0 {
			t.Fatal("unexpected lease requirement")
		}
		var receipt domain.NarrationStepReceiptV1
		x.call("POST", x.base+"steps", domain.NarrationExecuteStepV1{Plan: plan}, &receipt)
		if receipt.State != "applied" {
			t.Fatal(receipt)
		}
		x.read()
		return receipt
	}
	transcribe := x.step(domain.NarrationStepOperationV1{Kind: "source-transcribe"})
	worker := &transcription.Activities{Store: f.store, Assets: f.api.Assets, Gateway: x.asr, SpoolRoot: t.TempDir()}
	if e = worker.Execute(ctx, transcribe.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e = acts.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID}); e != nil {
		t.Fatal(e)
	}
	v := x.read()
	draft := *v.Workspace.Text
	for i := range draft.Speakers {
		draft.Speakers[i].Confirmed = true
	}
	for i := range draft.Sentences {
		draft.Sentences[i].TextConfirmed = true
		draft.Sentences[i].BoundaryNeedsReview = false
	}
	for _, kind := range []string{"source-save", "source-confirm"} {
		v = x.read()
		a := harness.NarrationTextActionV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Kind: kind}
		if kind == "source-save" {
			a.Draft = &draft
		} else {
			a.ExpectedDraftDigest, _ = domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
		}
		x.call("POST", x.base+"text", a, nil)
	}
	x.step(domain.NarrationStepOperationV1{Kind: "output-create"})
	v = x.read()
	tr := v.Workspace.OriginalTranscript
	patches := []domain.TranscriptSegmentPatch{}
	for _, s := range tr.Document.Segments {
		patches = append(patches, domain.TranscriptSegmentPatch{ID: s.ID, ConfirmTiming: true})
	}
	x.step(domain.NarrationStepOperationV1{Kind: "alignment-correct", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision}, Patches: patches}})
	speakers := append([]domain.TranscriptSpeaker{}, tr.Document.Speakers...)
	for i := range speakers {
		speakers[i].Confirmed = true
	}
	x.step(domain.NarrationStepOperationV1{Kind: "alignment-speakers", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision + 1}, Speakers: speakers}})
	v = x.read()
	style := domain.DefaultCaptionStyle()
	style.FontSizeBP = 480
	picks := domain.NarrationSubtitleSelectionV1{Style: style, Tracks: []domain.NarrationSubtitleTrackSelectionV1{{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision + 2}}}}
	sound := harness.NarrationSoundRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, SessionID: domain.ID(), Kind: "mix", Generation: 1, Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 90}, Mix: &harness.NarrationMixInputV1{Subtitles: picks, Choices: domain.NarrationMixChoicesV1{Mode: "preserve-audio", OriginalSound: "primary", Layers: []domain.NarrationMixLayerV1{{Role: "primary", Source: *v.Plan.Source.Media, GainLinear: 1}}}}}
	var mixPreview harness.NarrationSoundPreviewV1
	x.call("POST", x.base+"sound-preview", sound, &mixPreview)
	x.call("POST", x.base+"sounds", harness.CreateNarrationSoundV1{Request: sound, ExpectedPreviewDigest: mixPreview.Digest}, nil)
	tick, e := acts.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = svc.Repo.Transition(ctx, mixPreview.RunID, harness.Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := acts.ExecuteStep(ctx, harness.StepInput{RunID: mixPreview.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if _, e = acts.SetState(ctx, harness.StateChange{RunID: mixPreview.RunID, State: harness.Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = acts.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	v = x.read()
	var mix *harness.NarrationMixOutputV1
	for _, g := range v.Generations {
		if g.OperationID == mixPreview.OperationID && g.Result != nil {
			mix = g.Result.Mix
		}
	}
	if mix == nil {
		t.Fatal("mix not delivered")
	}
	x.step(domain.NarrationStepOperationV1{Kind: "mix-adopt", Mix: &domain.NarrationMixAcceptanceV1{OperationID: mixPreview.OperationID, TakeID: mix.TakeID, PlanDigest: mixPreview.Selection.Source.Mix.Digest, Listened: true, SubtitlesChecked: true}})
	return x
}

func TestNarrationEditablePackageHTTPActualArchiveImportEditRefreshExport(t *testing.T) {
	x := narrationPackageHTTP(t)
	f, v := x.f, x.read()
	ctx := context.Background()
	input := domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, BranchID: f.project.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest}
	// A unrelated private manuscript must not travel with this focused mix.
	unrelated := domain.ID()
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: mustNarrationJSON(domain.Row{"id": unrelated, "type": "note", "title": "Unrelated private note", "content": "DO_NOT_EXPORT_PRIVATE_NOTE", "properties": domain.Row{}, "x": 0, "y": 0})}
	if _, e := f.store.Execute(ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	var countBefore, countAfter int
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, f.project.ID).Scan(&countBefore); e != nil {
		t.Fatal(e)
	}
	var p NarrationPreparedPackageResponseV1
	x.call("POST", x.base+"package-preview", input, &p)
	if p.Plan.Manifest.SourceProject == nil || len(p.Plan.Files) != 12 {
		t.Fatal("not a real source package")
	}
	var again NarrationPreparedPackageResponseV1
	x.call("POST", x.base+"package-preview", input, &again)
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, f.project.ID).Scan(&countAfter); e != nil {
		t.Fatal(e)
	}
	if countBefore != countAfter {
		t.Fatal("preview wrote business commands")
	}
	if !reflect.DeepEqual(p, again) {
		t.Fatal("fixed source ZIP bytes changed on readonly preview")
	}
	receipt := x.step(domain.NarrationStepOperationV1{Kind: "package-publish", Package: &domain.NarrationPackageAcceptanceV1{PlanDigest: p.Plan.Digest, ArchiveSHA256: p.ArchiveSHA256, ArchiveSize: p.ArchiveSize, Confirmed: true}})
	var recovered domain.NarrationStepReceiptV1
	x.call("GET", x.root+"/steps/"+receipt.MessageID+x.query, nil, &recovered)
	if !reflect.DeepEqual(receipt, recovered) {
		t.Fatal("original receipt differs")
	}
	v = x.read()
	if v.Stage != "complete" || len(v.Packages) != 1 || x.asr.calls != 1 {
		t.Fatal("incorrect actual completion")
	}
	file, e := f.api.Assets.Resolve(ctx, f.actor, v.Packages[0].AssetID)
	if e != nil {
		t.Fatal(e)
	}
	outer, e := zip.OpenReader(file)
	if e != nil {
		t.Fatal(e)
	}
	defer outer.Close()
	var source []byte
	for _, z := range outer.File {
		if z.Name == "source.orafo.zip" {
			source, e = readArchiveFile(z, 100<<20)
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if int64(len(source)) != p.Plan.Manifest.SourceProject.Size || domain.ScriptHash(string(source)) != p.Plan.Manifest.SourceProject.SHA256 {
		t.Fatal("nested source pin differs")
	}
	inner, e := zip.NewReader(bytes.NewReader(source), int64(len(source)))
	if e != nil {
		t.Fatal(e)
	}
	var original domain.Snapshot
	originalBytesFound := false
	for _, z := range inner.File {
		b, e := readArchiveFile(z, 100<<20)
		if e != nil {
			t.Fatal(e)
		}
		if z.Name == "project.orafo.json" {
			if e = json.Unmarshal(b, &original); e != nil {
				t.Fatal(e)
			}
		}
		if strings.HasPrefix(z.Name, "assets/") && domain.ScriptHash(string(b)) == x.original.SHA256 {
			originalBytesFound = true
		}
	}
	snapshotJSON, _ := json.Marshal(original)
	if bytes.Contains(snapshotJSON, []byte("DO_NOT_EXPORT_PRIVATE_NOTE")) || bytes.Contains(snapshotJSON, []byte(unrelated)) {
		t.Fatal("unrelated project content exported")
	}
	if !originalBytesFound || len(original.Captions) != 3 || len(original.Clips) != 1 || domain.Number(original.Clips[0], "sourceInTick") != 1000 || domain.Number(original.Clips[0], "durationTick") != 4000 {
		t.Fatal("source not actual fixed range/editable captions")
	}
	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	part, e := form.CreateFormFile("file", "source.orafo.zip")
	if e != nil {
		t.Fatal(e)
	}
	part.Write(source)
	form.WriteField("name", "旁白独立源工程")
	form.Close()
	q := httptest.NewRequest("POST", "/api/v1/projects/import", &upload)
	q.AddCookie(f.cookie)
	q.Header.Set("X-CSRF-Token", f.csrf)
	q.Header.Set("Idempotency-Key", domain.ID())
	q.Header.Set("Content-Type", form.FormDataContentType())
	r := httptest.NewRecorder()
	f.api.ServeHTTP(r, q)
	asRow(t, r, 201)
	var imported data.ImportResult
	if e = json.Unmarshal(r.Body.Bytes(), &imported); e != nil {
		t.Fatal(e)
	}
	before, e := f.store.Snapshot(ctx, f.actor, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(before.Captions) != 3 || len(before.Clips) != 1 || len(before.Transcripts) != 1 {
		t.Fatal("import dropped source material")
	}
	for _, c := range before.Captions {
		style, e := domain.CaptionStyleFrom(c["style"])
		if e != nil || style == nil || style.FontSizeBP != 480 {
			t.Fatal("caption style lost")
		}
	}
	first := before.Captions[0]
	id := domain.String(first, "id")
	payload := domain.Row{"id": id, "startTick": first["startTick"], "endTick": first["endTick"], "timebase": 1000, "text": "只修改这一句字幕。", "style": first["style"]}
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.actor.WorkspaceID, ProjectID: imported.Project.ID, BranchID: imported.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Type: "caption.upsert", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{id: int64(domain.Number(first, "revision"))}, Payload: mustNarrationJSON(payload)}
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+imported.Project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, command), f.cookie, f.csrf), 200)
	after, e := f.store.Snapshot(ctx, f.actor, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before.Assets, after.Assets) || !reflect.DeepEqual(before.Clips, after.Clips) || !reflect.DeepEqual(before.Takes, after.Takes) {
		t.Fatal("caption edit changed original audio")
	}
	unchanged := 0
	for _, a := range after.Captions {
		for _, b := range before.Captions {
			if a["id"] == b["id"] && a["id"] != id {
				if !reflect.DeepEqual(a, b) {
					t.Fatal("other caption changed")
				}
				unchanged++
			}
		}
	}
	if unchanged != 2 {
		t.Fatal("did not preserve two other captions")
	}
	exported := request(f.api, "GET", "/api/v1/projects/"+imported.Project.ID+"/export?format=zip&branchId="+imported.Project.BranchID, nil, f.cookie, "")
	if exported.Code != 200 {
		t.Fatal(exported.Code, exported.Body.String())
	}
	z, e := zip.NewReader(bytes.NewReader(exported.Body.Bytes()), int64(exported.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	recoveredOriginal := false
	changedText := false
	for _, entry := range z.File {
		b, e := readArchiveFile(entry, 100<<20)
		if e != nil {
			t.Fatal(e)
		}
		if strings.HasPrefix(entry.Name, "assets/") && domain.ScriptHash(string(b)) == x.original.SHA256 {
			recoveredOriginal = true
		}
		if entry.Name == "project.orafo.json" {
			changedText = bytes.Contains(b, []byte("只修改这一句字幕。"))
		}
	}
	if !recoveredOriginal || !changedText {
		t.Fatal("re-export is not editable source")
	}
	if dir := os.Getenv("ORAFO_NARRATION_HTTP_WIRE"); dir != "" {
		dir = filepath.Join(dir, t.Name())
		os.MkdirAll(dir, 0755)
		for name, value := range map[string]any{"package-preview": p, "package-receipt": receipt, "source-snapshot": original, "import-result": imported, "imported-edited": after, "completed-invocation": v} {
			b, _ := json.MarshalIndent(value, "", "  ")
			os.WriteFile(filepath.Join(dir, name+".json"), b, 0644)
		}
		os.WriteFile(filepath.Join(dir, "source.orafo.zip"), source, 0644)
		os.WriteFile(filepath.Join(dir, "edited.orafo.zip"), exported.Body.Bytes(), 0644)
	}
}

func TestNarrationEditablePackageHTTPLegacyOriginalPlanRemainsExact(t *testing.T) {
	x := narrationPackageHTTP(t)
	f, v := x.f, x.read()
	ctx := f.api.narrationContext(context.Background())
	input := domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, BranchID: f.project.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest}
	legacy, e := f.store.PreviewNarrationPackage(ctx, f.actor, f.project.ID, input)
	if e != nil {
		t.Fatal(e)
	}
	if len(legacy.Files) != 11 || legacy.Manifest.SourceProject != nil {
		t.Fatal("legacy wire changed")
	}
	raw, _ := json.Marshal(legacy)
	if bytes.Contains(raw, []byte("sourceProject")) {
		t.Fatal("nil source changed legacy canonical")
	}
	staged, e := f.api.Assets.PrepareNarrationPackage(ctx, f.actor, legacy)
	if e != nil {
		t.Fatal(e)
	}
	op := domain.NarrationStepOperationV1{Kind: "package-publish", Package: &domain.NarrationPackageAcceptanceV1{PlanDigest: legacy.Digest, ArchiveSHA256: domain.String(staged.Asset, "sha256"), ArchiveSize: int64(domain.Number(staged.Asset, "size")), Confirmed: true}}
	receipt := x.step(op)
	var replay domain.NarrationStepReceiptV1
	x.call("POST", x.base+"steps", domain.NarrationExecuteStepV1{Plan: *receipt.Request}, &replay)
	if !reflect.DeepEqual(receipt, replay) {
		t.Fatal("legacy replay changed original receipt")
	}
	v = x.read()
	if len(v.Packages) != 1 || v.Packages[0].Plan.Manifest.SourceProject != nil || v.Packages[0].SHA256 != op.Package.ArchiveSHA256 || len(v.Packages[0].Plan.Files) != 11 {
		t.Fatal("legacy eleven-file package silently upgraded")
	}
}
func TestNarrationEditablePackageHTTPGuardsAndConcurrentOriginalPublish(t *testing.T) {
	x := narrationPackageHTTP(t)
	f, v := x.f, x.read()
	ctx := f.api.narrationContext(context.Background())
	input := domain.NarrationPackageRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, BranchID: f.project.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest}
	staged, e := f.api.prepareNarrationEditablePackage(ctx, f.actor, f.project.ID, input)
	if e != nil {
		t.Fatal(e)
	}
	req := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: input.BranchID, ExpectedRevision: input.ExpectedRevision, SourceDigest: input.SourceDigest, Operation: domain.NarrationStepOperationV1{Kind: "package-publish", Package: &domain.NarrationPackageAcceptanceV1{PlanDigest: staged.Plan.Digest, ArchiveSHA256: domain.String(staged.Asset, "sha256"), ArchiveSize: int64(domain.Number(staged.Asset, "size")), Confirmed: true}}}
	tampered := staged
	tampered.Source = nil // unmarshal must allocate an independent negative-test material
	raw, _ := json.Marshal(staged.Source)
	json.Unmarshal(raw, &tampered.Source)
	tampered.Source.Snapshot.Captions[0]["text"] = "forged source text"
	if _, e = f.store.PreviewNarrationMethodStep(data.WithNarrationPreparedPackage(ctx, tampered, f.api.Assets.VerifyNarrationPackageArchive), f.actor, f.project.ID, req); e == nil {
		t.Fatal("tampered server source accepted")
	}
	bad := req
	bad.Operation.Package = &domain.NarrationPackageAcceptanceV1{PlanDigest: req.Operation.Package.PlanDigest, ArchiveSHA256: strings.Repeat("a", 64), ArchiveSize: req.Operation.Package.ArchiveSize, Confirmed: true}
	badReply := request(f.api, "POST", x.base+"step-preview", bad, f.cookie, f.csrf)
	if badReply.Code < 400 {
		t.Fatal("tampered outer hash accepted")
	}
	var plan domain.NarrationStepPlanV1
	x.call("POST", x.base+"step-preview", req, &plan)
	// Persist the real received receipt before simulating a lost local continuation.
	reserved, e := f.store.ReserveNarrationMethodStep(data.WithNarrationPreparedPackage(ctx, staged, f.api.Assets.VerifyNarrationPackageArchive), f.actor, f.project.ID, plan)
	if e != nil || reserved.State != "received" {
		t.Fatal("failed to reserve original package", e)
	}
	var pending domain.NarrationStepReceiptV1
	x.call("GET", x.root+"/steps/"+req.MessageID+x.query, nil, &pending)
	if pending.State != "received" || pending.RequestHash != reserved.RequestHash {
		t.Fatal("GET did not preserve original pending identity")
	}
	// Concurrent identical explicit retries must converge on one original command.
	const n = 3
	results := make(chan *httptest.ResponseRecorder, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- request(f.api, "POST", x.base+"steps", domain.NarrationExecuteStepV1{Plan: plan}, f.cookie, f.csrf)
		}()
	}
	wg.Wait()
	close(results)
	accepted := 0
	for reply := range results {
		if reply.Code == 200 {
			accepted++
		} else if reply.Code != 409 {
			t.Fatal(reply.Code, reply.Body.String())
		}
	}
	if accepted == 0 {
		t.Fatal("no original publish accepted")
	}
	var receipt domain.NarrationStepReceiptV1
	x.call("GET", x.root+"/steps/"+req.MessageID+x.query, nil, &receipt)
	if receipt.State != "applied" {
		t.Fatal(receipt)
	}
	var commands, packages int
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, receipt.Result.CommandID).Scan(&commands); e != nil {
		t.Fatal(e)
	}
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM narration_method_packages WHERE invocation_id=$1`, v.InvocationID).Scan(&packages); e != nil {
		t.Fatal(e)
	}
	if commands != 1 || packages != 1 || x.asr.calls != 1 {
		t.Fatal("duplicate publication")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	reply := request(f.api, "GET", x.root+"/steps/"+req.MessageID+x.query, nil, f.cookie, "")
	if reply.Code != 401 && reply.Code != 403 {
		t.Fatal("revoked receipt exposed", reply.Code)
	}
}
