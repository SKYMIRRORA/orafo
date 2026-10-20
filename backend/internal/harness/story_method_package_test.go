package harness

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func TestStoryMethodPGRealFinalRenderFixedFilesHumanPackageAndGET(t *testing.T) {
	storyVisualEditChain(t, "voice", func(f *promptFixture, parent string) { storyVerifyActualPackage(t, f, parent) })
}
func storyVerifyActualPackage(t *testing.T, f *promptFixture, parent string) {
	t.Helper()
	ctx := context.Background()
	command := func(kind string, payload any, revs map[string]int64) domain.Command {
		return domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: kind, Payload: marshal(payload), Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: revs}
	}
	execute := func(c domain.Command) domain.Result {
		v, e := f.s.Execute(ctx, f.p, c)
		if e != nil {
			t.Fatalf("%s: %v", c.Type, e)
		}
		return v
	}
	snap, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	var brief domain.BriefDocument
	if e = json.Unmarshal(marshal(snap.Brief["document"]), &brief); e != nil {
		t.Fatal(e)
	}
	if brief.SchemaVersion == 0 {
		brief = domain.BriefDocument{SchemaVersion: 1, Goal: domain.String(snap.Brief, "goal"), OriginalStatement: domain.String(snap.Brief, "goal"), Audience: domain.String(snap.Brief, "audience"), Channel: domain.String(snap.Brief, "channel")}
	}
	brief.Deliverables = []domain.DeliverableRequirement{}
	for _, spec := range []struct{ role, format string }{{"video", "mp4"}, {"cover", "png"}, {"subtitles", "srt"}, {"source-project", "zip"}} {
		brief.Deliverables = append(brief.Deliverables, domain.DeliverableRequirement{ID: domain.ID(), Title: spec.role, Role: spec.role, Format: spec.format, Required: true, Quantity: 1, ApproverID: f.p.UserID, AssetIDs: []string{}})
	}
	briefID := domain.String(snap.Brief, "id")
	execute(command("brief.updateDocument", domain.Row{"id": briefID, "document": brief, "source": "隔离真实文件验收"}, map[string]int64{briefID: int64(domain.Number(snap.Brief, "revision"))}))
	snap, e = f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	// Real existing PlanCompiler/FFmpeg, no succeeded-row or byte-report fixture.
	root := t.TempDir()
	compiler := media.NewPlanCompiler()
	paths := map[string]string{}
	resolver := func(c context.Context, source domain.RenderSource) (string, error) {
		if p := paths[source.AssetID]; p != "" {
			return p, nil
		}
		b, e := f.svc.loadAsset(c, f.scope, source.AssetID)
		if e != nil {
			return "", e
		}
		p := filepath.Join(root, source.AssetID)
		e = os.WriteFile(p, b, 0600)
		paths[source.AssetID] = p
		return p, e
	}
	plan, e := compiler.Compile(ctx, snap, media.Options{Mode: "final", Width: 320, Height: 192}, resolver)
	if e != nil {
		t.Fatal("actual plan", e)
	}
	renderID, attempt := domain.ID(), domain.ID()
	_, e = f.s.AcceptRenderPlan(ctx, f.p, renderID, snap, plan, data.RenderRequestIdentity{BranchID: f.scope.BranchID, Mode: "final", Width: 320, Height: 192, ExpectedPlanDigest: plan.PlanDigest})
	if e != nil {
		t.Fatal(e)
	}
	if ok, e := f.s.ClaimRenderAttempt(ctx, renderID, attempt); e != nil || !ok {
		t.Fatal(ok, e)
	}
	output := filepath.Join(root, "actual-final.mp4")
	report, e := media.RenderFromPlan(ctx, plan, resolver, output, compiler)
	if e != nil {
		t.Fatal("actual render", e)
	}
	store := &assets.Service{Store: f.s, Root: t.TempDir()}
	file, e := os.Open(output)
	if e != nil {
		t.Fatal(e)
	}
	publication := data.WithRenderPublication(ctx, data.RenderPublication{ExportID: renderID, AttemptID: attempt, PlanDigest: plan.PlanDigest, SHA256: report.Output.SHA256, Size: report.Output.Size, Report: marshal(report)})
	video, _, e := store.RegisterOperationInBranch(publication, f.p, f.project.ID, f.scope.BranchID, "", "media-export:"+renderID, "真实固定成片.mp4", "video/mp4", file)
	file.Close()
	if e != nil {
		t.Fatal("actual original publication", e)
	}
	oldLoader := f.svc.loadAsset
	newAssets := map[string]bool{video.ID: true}
	f.svc.SetAssetLoader(func(c context.Context, sc Scope, id string) ([]byte, error) {
		if !newAssets[id] {
			return oldLoader(c, sc, id)
		}
		p, e := store.Resolve(c, data.Principal{WorkspaceID: sc.WorkspaceID, UserID: sc.ActorID}, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	})
	cover := ""
	for _, a := range snap.Assets {
		if domain.String(a, "mimeType") == "image/png" {
			cover = domain.String(a, "id")
			break
		}
	}
	if cover == "" {
		t.Fatal("no actual source cover")
	}
	bindings := []domain.DeliveryBinding{}
	for _, req := range brief.Deliverables {
		v := domain.DeliveryBinding{RequirementID: req.ID, Kind: req.Role, RenderID: renderID, Language: "中文"}
		if req.Role == "cover" {
			v.AssetID = cover
		}
		bindings = append(bindings, v)
	}
	draft, delivery, pack := domain.ID(), domain.ID(), domain.ID()
	current, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	execute(command("delivery.saveDraft", domain.Row{"id": draft, "briefId": briefID, "bindings": bindings}, map[string]int64{draft: 0, briefID: int64(domain.Number(current.Brief, "revision"))}))
	files, bodies, e := f.s.DeliveryPreparation(ctx, f.p, f.project.ID, f.scope.BranchID, draft)
	if e != nil {
		t.Fatal("original delivery preparation", e)
	}
	prepared := map[string]domain.Row{}
	for _, v := range files {
		if v.Kind == "video" || v.Kind == "cover" {
			raw, e := f.svc.loadAsset(ctx, f.scope, v.AssetID)
			if e != nil || imageHash(raw) != v.SHA256 || int64(len(raw)) != v.Size {
				t.Fatal("original file mismatch", e)
			}
			prepared["asset:"+v.AssetID] = domain.Row{"sha256": v.SHA256, "size": v.Size}
			continue
		}
		raw := bodies[v.RequirementID]
		name := "captions.srt"
		if v.Kind == "source-project" {
			source, summary, _, e := f.s.DeliverySourceSnapshot(ctx, f.p, f.project.ID, f.scope.BranchID, renderID)
			if e != nil {
				t.Fatal(e)
			}
			raw = storyTestSourceZIP(t, f, source)
			name = "source.zip"
			if v.Source == nil || !reflect.DeepEqual(*v.Source, summary) {
				t.Fatal("source summary")
			}
		}
		a, e := store.PrepareArchive(ctx, f.p, name, imageHash(raw), int64(len(raw)), bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		if v.Kind == "source-project" {
			a["sourceRenderId"] = renderID
			a["sourceSnapshotSha256"] = v.Source.SnapshotSHA256
			a["sourceUseRecordsDigest"] = v.Source.UseRecordsDigest
		}
		prepared[v.RequirementID] = a
	}
	current, e = f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	freeze := command("delivery.freeze", domain.Row{"id": delivery, "draftId": draft}, map[string]int64{draft: 1, briefID: int64(domain.Number(current.Brief, "revision")), f.project.ID: current.Project.Revision})
	if _, e = f.s.ExecuteDelivery(ctx, f.p, freeze, prepared); e != nil {
		t.Fatal("actual fixed delivery", e)
	}
	fixed, e := f.s.FixedDelivery(ctx, f.p, f.project.ID, f.scope.BranchID, delivery)
	if e != nil {
		t.Fatal(e)
	}
	round := domain.DecodeRow(fixed["round"])
	execute(command("review.decide", domain.Row{"roundId": round["id"], "decision": "approved", "note": "逐项核对实际本地渲染、字幕、原图和源工程；不声称模型质量"}, map[string]int64{domain.String(round, "id"): 1}))
	deliveryRow := domain.DecodeRow(fixed["delivery"])
	if deliveryRow == nil {
		t.Fatal("fixed shape", fixed)
	}
	var actualFiles []domain.DeliveryFile
	if e = json.Unmarshal(marshal(deliveryRow["files"]), &actualFiles); e != nil {
		t.Fatal(e)
	}
	for _, v := range actualFiles {
		if v.Kind == "source-project" || v.Kind == "subtitles" {
			newAssets[v.AssetID] = true
		}
		raw, e := f.svc.loadAsset(ctx, f.scope, v.AssetID)
		if e != nil || imageHash(raw) != v.SHA256 || int64(len(raw)) != v.Size {
			t.Fatal("fixed actual bytes", v.Kind, e)
		}
		prepared["asset:"+v.AssetID] = domain.Row{"sha256": v.SHA256, "size": v.Size}
	}
	seal := command("delivery.seal", domain.Row{"id": pack, "deliveryRevisionId": delivery}, map[string]int64{delivery: 1, domain.String(round, "id"): 2})
	if _, e = f.s.ExecuteDelivery(ctx, f.p, seal, prepared); e != nil {
		t.Fatal("actual seal", e)
	}
	request := StoryMethodPackageRequestV1{Action: storyGroupAction(t, f, parent, 5), Delivery: domain.StoryMethodDeliverySelectionV1{DeliveryID: delivery, PackageID: pack, RenderID: renderID}}
	check, e := f.svc.CheckStoryMethodPackage(ctx, f.scope, request)
	if e != nil || !check.Ready {
		t.Fatal("package check", check, e)
	}
	if len(check.Files) != 4 || check.Files[0].Video == nil || check.Files[0].Video.DecodedFrames != 100 || check.Files[0].Video.DecodedAudioSamples < 192000 {
		t.Fatal("actual decoding proof", check.Files)
	}
	// Corrupt only returned physical bytes: intact SQL hashes cannot green-light it.
	good := f.svc.loadAsset
	f.svc.SetAssetLoader(func(c context.Context, sc Scope, id string) ([]byte, error) {
		if id == video.ID {
			return []byte("damaged"), nil
		}
		return good(c, sc, id)
	})
	if _, e = f.svc.CheckStoryMethodPackage(ctx, f.scope, request); e == nil {
		t.Fatal("corrupt file passed")
	}
	f.svc.SetAssetLoader(good)
	accept := AcceptStoryMethodPackageV1{Request: request, ExpectedCheckerDigest: check.Digest, Reason: "已审看整片与完整结果包，明确接收全部六阶段"}
	before := storyCount(t, f.s, "commands")
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := f.svc.AcceptStoryMethodPackage(ctx, f.scope, accept); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal("concurrent acceptance", e)
		}
	}
	receipt, e := f.a.Repo.StoryMethodPackageReceipt(ctx, f.scope, parent, request.Action.MessageID)
	if e != nil || receipt.State != "applied" || storyCount(t, f.s, "commands") != before {
		t.Fatal("GET or acceptance extra domain commands", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: parent})
	if e != nil || !tick.Done {
		t.Fatal("real six groups not complete", tick, e)
	}
	projection, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, parent)
	if e != nil || projection.Package == nil || len(projection.Package.GroupResults) != 6 {
		t.Fatal("immutable result projection", e)
	}
	changed := accept
	changed.Reason = "other"
	if _, e = f.svc.AcceptStoryMethodPackage(ctx, f.scope, changed); e == nil {
		t.Fatal("same receipt identity replaced")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	read, e := f.a.Repo.StoryMethodPackageReceipt(ctx, f.scope, parent, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(receipt, read) {
		t.Fatal("viewer cannot read own original receipt", e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.StoryMethodPackageReceipt(ctx, f.scope, parent, request.Action.MessageID); e == nil {
		t.Fatal("revoked still reads original proof")
	}
}

// A test-only source ZIP producer uses the public fixed-source graph, actual
// original bytes and the same documented archive shape. HTTP tests exercise
// the original shared writer separately; this does not replace that writer.
func storyTestSourceZIP(t *testing.T, f *promptFixture, snap domain.Snapshot) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	write := func(name string, raw []byte) {
		w, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(raw); e != nil {
			t.Fatal(e)
		}
	}
	write("project.orafo.json", marshal(snap))
	write("audit.json", []byte(`{}`))
	entries := []domain.Row{}
	for _, a := range snap.Assets {
		id := domain.String(a, "id")
		raw, e := f.svc.loadAsset(context.Background(), f.scope, id)
		if e != nil {
			t.Fatal(e)
		}
		name := "assets/" + id + "-original"
		write(name, raw)
		entries = append(entries, domain.Row{"id": id, "path": name, "sha256": a["sha256"], "size": a["size"], "mimeType": a["mimeType"]})
	}
	write("manifest.json", marshal(domain.Row{"schemaVersion": 1, "product": "ORAFO", "projectId": snap.Project.ID, "branchId": snap.Project.BranchID, "assets": entries}))
	write("captions.srt", []byte(data.DeliverySRT(snap.Captions)))
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
