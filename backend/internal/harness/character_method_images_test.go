package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
)

type characterImageFixture struct {
	f          *promptFixture
	in         CharacterMethodInvocationRequestV1
	calls      atomic.Int32
	references atomic.Int32
	store      *assets.Service
	first      []byte
	wrongSize  bool
	drop       bool
}

func characterImagesFixture(t *testing.T, wrongSize, drop bool) *characterImageFixture {
	return characterImagesFixtureSource(t, wrongSize, drop, false)
}
func characterImagesFixtureSource(t *testing.T, wrongSize, drop, sourceImage bool) *characterImageFixture {
	t.Helper()
	v := &characterImageFixture{wrongSize: wrongSize, drop: drop}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		number := v.calls.Add(1)
		if v.drop {
			conn, _, e := w.(http.Hijacker).Hijack()
			if e == nil {
				conn.Close()
			}
			return
		}
		var body struct {
			Width   int `json:"width"`
			Height  int `json:"height"`
			Subject []struct {
				Type string `json:"type"`
				File string `json:"image_file"`
			} `json:"subject_reference"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if body.Width != 1024 || body.Height != 1024 {
			t.Error("actual provider size missing", body.Width, body.Height)
		}
		if number > 1 {
			if len(body.Subject) != 1 || body.Subject[0].File != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(v.first) {
				t.Error("actual selected baseline bytes missing")
			}
			v.references.Add(1)
		}
		height := 1024
		if v.wrongSize {
			height = 512
		}
		im := image.NewRGBA(image.Rect(0, 0, 1024, height))
		for y := 0; y < height; y++ {
			for x := 0; x < 1024; x++ {
				im.SetRGBA(x, y, color.RGBA{uint8(20 * number), uint8((x + int(number)) % 255), uint8(y % 255), 255})
			}
		}
		var raw bytes.Buffer
		if e := png.Encode(&raw, im); e != nil {
			t.Error(e)
		}
		if number == 1 {
			v.first = append([]byte{}, raw.Bytes()...)
		}
		json.NewEncoder(w).Encode(map[string]any{"id": "explicit-synthetic-image-receipt", "base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(raw.Bytes())}}})
	}))
	t.Cleanup(server.Close)
	v.f, v.in = characterMethodPGFixtureConfigured(t, func(f *promptFixture) {
		f.a.Gateway.Image.Endpoint = server.URL
		f.a.Gateway.Client = server.Client()
		v.store = &assets.Service{Store: f.s, Root: t.TempDir()}
		f.a.Repo.CharacterImageVerifier = v.store.VerifyCharacterMethodImage
		f.svc.Repo.CharacterImageVerifier = v.store.VerifyCharacterMethodImage
		f.a.Sink = func(ctx context.Context, run Run, op string, file gateway.Artifact) (string, error) {
			_, take, e := v.store.RegisterOperationInBranchWithProvenance(ctx, f.p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
			return "take:" + take.ID, e
		}
		f.a.LoadAsset = func(ctx context.Context, scope Scope, id string) ([]byte, error) {
			p, e := v.store.Resolve(ctx, f.p, id)
			if e != nil {
				return nil, e
			}
			return os.ReadFile(p)
		}
		f.svc.SetAssetLoader(f.a.LoadAsset)
	})
	ctx := context.Background()
	if sourceImage {
		characterReferenceIdentityFixture(t, v)
	}
	preview, e := v.f.a.Repo.PreviewCharacterMethodInvocation(ctx, v.f.scope, v.in, v.f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := v.f.a.Repo.CreateCharacterMethodInvocation(ctx, v.f.scope, CreateCharacterMethodInvocationV1{Request: v.in, ExpectedPlanDigest: preview.PlanDigest}, v.f.a.Gateway)
	if e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
	}
	if !sourceImage {
		characterConfirmFixture(t, v.f, v.in.InvocationID)
	}
	return v
}
func (v *characterImageFixture) execute(t *testing.T, req CharacterMethodMediaRequestV1) (CharacterMethodMediaPreviewV1, StepResult, CharacterMethodMediaResultV1) {
	t.Helper()
	ctx := context.Background()
	f := v.f
	preview, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, CreateCharacterMethodMediaV1{Request: req, ExpectedPreviewDigest: preview.Digest})
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: preview.RunID, Step: 1})
	if e != nil {
		t.Fatal(e)
	}
	state := Succeeded
	if result.Outcome == "failed" {
		state = Failed
	} else if result.Outcome == "unknown_outcome" {
		state = WaitingExternal
	} else if result.Outcome != "completed" {
		t.Fatal("unexpected actual image outcome", result)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.RunID, state, result.Reason); e != nil {
		t.Fatal(e)
	}
	before, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || !reflect.DeepEqual(before.Result, after.Result) {
		t.Fatal("projection changed provider receipt", e)
	}
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT candidate FROM character_method_generations WHERE run_id=$1`, preview.RunID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var proof CharacterMethodMediaResultV1
	if e = json.Unmarshal(raw, &proof); e != nil {
		t.Fatal(e)
	}
	return preview, result, proof
}
func characterStageAction(t *testing.T, f *promptFixture, id string) domain.CharacterMethodActionV1 {
	r := characterCurrent(t, f, id)
	return domain.CharacterMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: f.project.BranchID, ExpectedRevision: r.Revision, SourceDigest: r.SourceDigest}
}
func (v *characterImageFixture) selectAndPlan(t *testing.T) domain.CharacterMethodViewPlanV1 {
	t.Helper()
	f := v.f
	ctx := context.Background()
	req := characterMediaRequest(t, f, v.in.InvocationID, "direction")
	_, result, proof := v.execute(t, req)
	if result.Outcome != "completed" || proof.Image == nil {
		t.Fatal(result, proof)
	}
	record := characterCurrent(t, f, v.in.InvocationID)
	if record.Stage != "direction" {
		t.Fatal("image HTTP success advanced manual stage", record.Stage)
	}
	selectReq := CharacterMethodStageRequestV1{Action: characterStageAction(t, f, v.in.InvocationID), Kind: "direction.select", ItemID: req.ItemID, Generation: req.Generation, ImageSHA256: proof.Image.SHA256, Reason: "合成接口测试声明的人工作品选择，不作为视觉质量证据"}
	selected, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, selectReq)
	if e != nil || selected.State != "applied" || selected.Direction == nil || selected.Stage != "view-plan" {
		t.Fatal(selected, e)
	}
	again, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, selectReq)
	if e != nil || !reflect.DeepEqual(selected, again) {
		t.Fatal("direction replay", e)
	}
	a := characterStageAction(t, f, v.in.InvocationID)
	plan, e := f.a.Repo.PreviewCharacterMethodViewPlan(ctx, f.scope, a)
	if e != nil {
		t.Fatal(e)
	}
	confirmed, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, CharacterMethodStageRequestV1{Action: a, Kind: "view-plan.confirm", ExpectedPlanDigest: plan.Digest, Reason: "确认初始声明过的五图槽、原尺寸和预算，没有扩容"})
	if e != nil || confirmed.State != "applied" || confirmed.Stage != "images" {
		t.Fatal(confirmed, e)
	}
	return plan
}
func TestCharacterMethodImagesActualBytesReferenceAndPerViewHumanChecks(t *testing.T) {
	for _, withSourceImage := range []bool{false, true} {
		name := "text-identity"
		if withSourceImage {
			name = "fixed-source-plate"
		}
		t.Run(name, func(t *testing.T) { characterImagesPackageExercise(t, withSourceImage) })
	}
}
func characterImagesPackageExercise(t *testing.T, withSourceImage bool) {
	v := characterImagesFixtureSource(t, false, false, withSourceImage)
	f := v.f
	ctx := context.Background()
	plan := v.selectAndPlan(t)
	// These are explicitly simulated human declarations over synthetic PNGs for
	// transaction testing, never evidence of a real model's visual consistency.
	for _, slot := range plan.Slots {
		req := characterMediaRequest(t, f, v.in.InvocationID, "view")
		req.ItemID = domain.CharacterMethodDerivedID(v.in.InvocationID, "item/view", slot.Slot.Key)
		req.Generation = 1
		_, result, proof := v.execute(t, req)
		if result.Outcome != "completed" || proof.Candidate == nil {
			t.Fatal(result, proof)
		}
		review := domain.CharacterMethodReviewV1{ID: domain.ID(), ReviewerID: f.p.UserID, Candidate: *proof.Candidate, IdentityVersionID: plan.Source.Identity.VersionID, IdentityContentHash: plan.Source.Identity.ContentHash, ComparedBaseline: plan.Request.Direction.Candidate, Decision: "accepted"}
		for _, key := range domain.CharacterMethodCheckKeysV1() {
			c := domain.CharacterMethodHumanCheckV1{Key: key, Visibility: "visible", State: "pass", Reason: "明确合成事务测试的模拟人工检查"}
			if key == "identity.bodyDescription" || key == "identity.identityDescription" {
				c.Visibility = "undeclared"
				c.State = "not_applicable"
				c.Reason = "原身份未声明此字段，不从画面推断"
			}
			review.Checks = append(review.Checks, c)
		}
		if slot.Slot.Key == "front" {
			wrong := review
			wrong.Checks = append([]domain.CharacterMethodHumanCheckV1{}, review.Checks...)
			wrong.Checks[0].State = "not_applicable"
			request := CharacterMethodStageRequestV1{Action: characterStageAction(t, f, v.in.InvocationID), Kind: "view.review", ItemID: req.ItemID, Generation: 1, Review: &wrong, Reason: "尝试跳过已知可见识别特征"}
			rejected, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, request)
			if e != nil || rejected.State != "rejected" {
				t.Fatal("visible trait bypass", rejected, e)
			}
		}
		input := CharacterMethodStageRequestV1{Action: characterStageAction(t, f, v.in.InvocationID), Kind: "view.review", ItemID: req.ItemID, Generation: 1, Review: &review, Reason: "明确合成数据测试的人审提交"}
		got, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, input)
		if e != nil || got.State != "applied" {
			t.Fatal(got, e)
		}
		again, e := f.a.Repo.ExecuteCharacterMethodStage(ctx, f.scope, input)
		if e != nil || !reflect.DeepEqual(again, got) {
			t.Fatal("human review replay", e)
		}
	}
	localBeforePublication := 15
	if withSourceImage {
		localBeforePublication = 13
	}
	record := characterCurrent(t, f, v.in.InvocationID)
	if record.Stage != "package" || record.UsedBudget.Images != 6 || record.UsedBudget.LocalOperations != localBeforePublication || v.calls.Load() != 6 || v.references.Load() != 5 {
		t.Fatal("image/reference/human action ledger mismatch", record.Stage, record.UsedBudget, v.calls.Load(), v.references.Load())
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.in.InvocationID})
	if e != nil || tick.Done {
		t.Fatal("reviewed images falsely published package", tick, e)
	}
	// Actual fixed ZIP is staged first; asset.import, package row, local budget
	// and the durable receipt must all commit or all roll back together.
	pubctx := data.WithCharacterMethodArchiveVerifier(data.WithCharacterMethodImageVerifier(ctx, v.store.VerifyCharacterMethodImage), v.store.VerifyCharacterMethodArchive)
	a := characterStageAction(t, f, v.in.InvocationID)
	preview, e := f.s.PreviewCharacterMethodPackage(pubctx, f.p, f.project.ID, a, "合成原图事务验收包", "1.0.0")
	if e != nil {
		t.Fatal(e)
	}
	prepared, e := v.store.PrepareCharacterMethodPackage(pubctx, f.p, preview.Plan, preview.Manifest)
	if e != nil {
		t.Fatal(e)
	}
	request := domain.CharacterMethodPackageRequestV1{Action: a, Name: preview.Manifest.Name, Version: preview.Manifest.Version, ExpectedManifestDigest: preview.Manifest.Digest}
	reserved, e := f.s.ReserveCharacterMethodPackage(pubctx, f.p, f.project.ID, request, prepared.Asset)
	if e != nil || reserved.State != "received" {
		t.Fatal(reserved, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `CREATE FUNCTION reject_character_package_fixture() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'explicit synthetic publication fault'; END $$; CREATE TRIGGER reject_character_package_fixture BEFORE INSERT ON character_method_packages FOR EACH ROW EXECUTE FUNCTION reject_character_package_fixture()`); e != nil {
		t.Fatal(e)
	}
	if failed, err := f.s.ExecuteCharacterMethodPackage(pubctx, f.p, f.project.ID, request, prepared.Asset, nil); err == nil {
		t.Fatal("injected publication failure not reached", failed.State, failed.Code, failed.Message)
	}
	var partiallyCommitted int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands WHERE id=$1) + (SELECT count(*) FROM assets WHERE id=$2) + (SELECT count(*) FROM character_method_packages WHERE invocation_id=$3)`, reserved.CommandID, domain.CharacterMethodDerivedID(reserved.CommandID, "asset", "zip"), v.in.InvocationID).Scan(&partiallyCommitted); e != nil || partiallyCommitted != 0 {
		t.Fatal("partial package publication survived rollback", partiallyCommitted, e)
	}
	if r := characterCurrent(t, f, v.in.InvocationID); r.Stage != "package" || r.UsedBudget.LocalOperations != localBeforePublication {
		t.Fatal("failed publication consumed budget", r.Stage, r.UsedBudget)
	}
	if _, e = f.s.Pool.Exec(ctx, `DROP TRIGGER reject_character_package_fixture ON character_method_packages; DROP FUNCTION reject_character_package_fixture()`); e != nil {
		t.Fatal(e)
	}
	published, e := f.s.ExecuteCharacterMethodPackage(pubctx, f.p, f.project.ID, request, prepared.Asset, nil)
	if e != nil || published.State != "applied" || published.AssetID == "" || published.SHA256 != domain.String(prepared.Asset, "sha256") {
		t.Fatal(published, e)
	}
	again, e := f.s.ExecuteCharacterMethodPackage(pubctx, f.p, f.project.ID, request, prepared.Asset, nil)
	if e != nil || !reflect.DeepEqual(again, published) {
		t.Fatal("publication replay changed original receipt", e)
	}
	archivePath, e := v.store.Resolve(ctx, f.p, published.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	zipBytes, e := os.ReadFile(archivePath)
	if e != nil || int64(len(zipBytes)) != published.Size {
		t.Fatal("registered ZIP not readable", e)
	}
	final, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.in.InvocationID})
	if e != nil || !final.Done {
		t.Fatal("original parent did not observe actual publication", final, e)
	}
	pack, e := f.s.CharacterMethodPublishedPackage(ctx, f.p, f.project.ID, f.project.BranchID, published.PackageID)
	if e != nil || pack.SHA256 != published.SHA256 || pack.ManifestDigest != preview.Manifest.Digest {
		t.Fatal("fixed package projection", pack, e)
	}
	beforeReuse := characterCurrent(t, f, v.in.InvocationID).UsedBudget
	target := domain.ID()
	if _, e = f.s.Execute(ctx, f.p, domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "entity.create", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(domain.Row{"id": target, "type": "shot", "title": "explicit package reuse target"})}); e != nil {
		t.Fatal(e)
	}
	var sourceRevision int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, pack.CharacterID).Scan(&sourceRevision); e != nil {
		t.Fatal(e)
	}
	reuse := data.CharacterMethodReuseRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, PackageID: pack.PackageID, ManifestDigest: pack.ManifestDigest, ImageTakeID: pack.Manifest.Entries[0].Candidate.Image.TakeID, SourceRevision: sourceRevision, TargetEntityID: target, TargetRevision: 1, Reason: "Explicit synthetic reuse of this fixed reviewed image"}
	reused, e := f.s.ReuseCharacterMethodPackage(pubctx, f.p, f.project.ID, reuse)
	if e != nil {
		t.Fatal("actual original reference.bind reuse", e)
	}
	replay, e := f.s.ReuseCharacterMethodPackage(pubctx, f.p, f.project.ID, reuse)
	if e != nil || !replay.Replayed || replay.CommandID != reused.CommandID {
		t.Fatal("reuse original id replay", e)
	}
	var take, policy, status string
	if e = f.s.Pool.QueryRow(ctx, `SELECT spec->>'takeId',spec->>'versionPolicy',spec->>'status' FROM reference_bindings WHERE id=$1`, domain.CharacterMethodDerivedID(reuse.CommandID, "reference", "fixed-package")).Scan(&take, &policy, &status); e != nil || take != reuse.ImageTakeID || policy != "fixed" || status != "confirmed" {
		t.Fatal("actual fixed reference missing", take, policy, status, e)
	}
	if got := characterCurrent(t, f, v.in.InvocationID).UsedBudget; got != beforeReuse || v.calls.Load() != 6 {
		t.Fatal("reuse changed completed generation budget", got)
	}
	bad := reuse
	bad.CommandID = domain.ID()
	bad.ImageTakeID = domain.ID()
	if _, e = f.s.ReuseCharacterMethodPackage(pubctx, f.p, f.project.ID, bad); e == nil {
		t.Fatal("foreign image reused as package member")
	}
	characterReferenceBoundaryChecks(t, v, pack, reuse)
	// Later authoring changes do not reinterpret this fixed publication.
	if _, e = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, pack.CharacterID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.CharacterMethodPublishedPackage(ctx, f.p, f.project.ID, f.project.BranchID, pack.PackageID); e != nil {
		t.Fatal("fixed package depended on current entity version", e)
	}
	view, e := f.a.Repo.CharacterMethodView(ctx, f.scope, v.in.InvocationID)
	if e != nil || view.PackageID != pack.PackageID || len(view.Items) != 6 || view.State != "succeeded" {
		t.Fatal("project readable final view", view.State, e)
	}
}
func TestCharacterMethodImagesWrongActualDimensionsAndUnknownBlockRedo(t *testing.T) {
	for _, unknown := range []bool{false, true} {
		name := "actual-size-mismatch"
		if unknown {
			name = "unknown-original-request"
		}
		t.Run(name, func(t *testing.T) {
			v := characterImagesFixture(t, !unknown, unknown)
			f := v.f
			req := characterMediaRequest(t, f, v.in.InvocationID, "direction")
			_, result, proof := v.execute(t, req)
			if proof.Image != nil {
				t.Fatal("invalid output became candidate")
			}
			if unknown && result.Outcome != "unknown_outcome" || !unknown && result.Outcome != "failed" {
				t.Fatal(result)
			}
			input := CharacterMethodStageRequestV1{Action: characterStageAction(t, f, v.in.InvocationID), Kind: "image.redo", ItemID: req.ItemID, Generation: 1, Reason: "核对原返回状态后申请本地重做", RedoNote: "保持原角色和方向，按已声明1024×1024输出"}
			got, e := f.a.Repo.ExecuteCharacterMethodStage(context.Background(), f.scope, input)
			if e != nil {
				t.Fatal(e)
			}
			if unknown {
				if got.State != "rejected" || got.Code != "CHARACTER_METHOD_OUTCOME_UNKNOWN" {
					t.Fatal(got)
				}
			} else {
				if got.State != "applied" || got.NextGeneration != 2 {
					t.Fatal(got)
				}
			}
			if v.calls.Load() != 1 {
				t.Fatal("redo action itself resent provider", v.calls.Load())
			}
		})
	}
}
func TestCharacterMethodUnavailableGatewayDoesNotCreateMedia(t *testing.T) {
	f, in := characterAdmitFixture(t, true)
	req := characterMediaRequest(t, f, in.InvocationID, "identity-proposal")
	f.svc.Gateway = nil
	if _, e := f.svc.PreviewCharacterMethodMedia(context.Background(), f.scope, req); e == nil {
		t.Fatal("unconfigured gateway accepted preview")
	}
	r := characterCurrent(t, f, in.InvocationID)
	if r.UsedBudget.ProviderOperations != 0 || f.calls.Load() != 0 {
		t.Fatal(r.UsedBudget, f.calls.Load())
	}
}
