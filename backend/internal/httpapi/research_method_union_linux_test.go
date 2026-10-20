package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/media"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResearchUnionHTTPActualReferenceVideoSourceAndCrossAdmissionIDs(t *testing.T) {
	f, in, p, saved := researchUnionSavedText(t)
	ctx := context.Background()
	svc := f.api.DomainMethods
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	local := &harness.ReferenceVideoLocal{Repo: svc.Repo, Store: f.store, Assets: f.api.Assets}
	file := filepath.Join(t.TempDir(), "source.mp4")
	if out, e := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=64x48:rate=4:duration=2", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-y", file).CombinedOutput(); e != nil {
		t.Fatalf("actual video: %v %s", e, out)
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	entity := saved.Plan.Section.EntityID
	asset, take, e := f.api.Assets.Register(ctx, f.actor, f.project.ID, entity, "fixed-research-source.mp4", "video/mp4", bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	var revision int64
	if e = f.store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	budget := domain.ReferenceVideoBudgetV1{MaxInputBytes: 1 << 20, MaxFrames: 20, MaxDecodedPixels: 1000000, MaxOutputBytes: 1 << 20, MaxSegments: 8, CPUSeconds: 20, WallSeconds: 30}
	selection := domain.ReferenceVideoSourceSelectionV1{SchemaVersion: 1, BranchID: scope.BranchID, EntityID: entity, EntityRevision: revision, TakeID: take.ID, TakeRevision: take.Revision, Budget: budget}
	preview, e := local.Preview(ctx, scope, selection)
	if e != nil {
		t.Fatal(e)
	}
	if preview.Source.AssetID != asset.ID || preview.Source.SHA256 != domain.ScriptHash(string(raw)) || preview.FrameCount != 8 {
		t.Fatal("not the actual original video")
	}
	requestBody := harness.CreateReferenceVideoAnalysisV1{SchemaVersion: 1, OperationID: domain.ID(), Request: domain.ReferenceVideoAnalysisRequestV1{SchemaVersion: 1, Source: preview.Source, Range: domain.ReferenceVideoRangeV1{TimeBase: preview.TimeBase, StartPTS: preview.StartPTS, EndPTS: preview.EndPTS}, Budget: budget, CutThresholdPPM: 1, MinimumSegmentTicks: 4096}, ExpectedProfileDigest: preview.Profile.Digest, MaxDurationSeconds: 180}
	// A valid original Research admission must occupy the exact same root ID.
	occupied := requestBody
	occupied.OperationID = in.InvocationID
	if _, e = local.Admit(ctx, scope, occupied); e == nil || !strings.Contains(e.Error(), "REFERENCE_VIDEO_ID_OCCUPIED") {
		t.Fatal("Research identity entered Reference", e)
	}
	base := "/api/v1/projects/" + scope.ProjectID + "/reference-video-methods/analyses"
	response := request(f.api, "POST", base, requestBody, f.cookie, f.csrf)
	var ad harness.ReferenceVideoAdmissionV1
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &ad) != nil || ad.State != "accepted" {
		t.Fatal(response.Code, response.Body.String())
	}
	var binding []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT binding FROM reference_video_bindings WHERE plan_id=$1`, ad.PlanID).Scan(&binding); e != nil {
		t.Fatal(e)
	}
	var bindingWire struct {
		Admission harness.CreateReferenceVideoAnalysisV1 `json:"admission"`
	}
	if e = json.Unmarshal(binding, &bindingWire); e != nil || !reflect.DeepEqual(bindingWire.Admission, requestBody) {
		t.Fatal("actual server binding differs", e)
	}
	// The public undo path resolves the persisted source, not client-supplied JSON.
	undo := domain.ResearchMethodTextUndoRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: p.Record.Revision, SourcesDigest: p.Record.CurrentPlan.SourcesDigest}, OriginalMessageID: saved.MessageID, BeforeWorkingDigest: p.Record.WorkingDigest, Confirmed: true, Reason: "核对已固定视频来源"}
	before := researchHTTPHashes(t, f)
	_, e = f.store.PreviewResearchMethodTextUndo(ctx, f.actor, f.project.ID, undo)
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "undo_conflict" || domain.DecodeRow(de.Details)["methodKind"] != "reference-video" {
		t.Fatal("actual method source not fenced", e)
	}
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("reference undo preview changed source or history")
	}
	// Accepted and rejected Reference admissions both fence Research roots.
	for _, state := range []string{"accepted", "rejected"} {
		rid := ad.OperationID
		if state == "rejected" {
			bad := requestBody
			bad.OperationID = domain.ID()
			bad.ExpectedProfileDigest = strings.Repeat("f", 64)
			reject, e := local.Admit(ctx, scope, bad)
			if e != nil || reject.State != "rejected" {
				t.Fatal("expected durable actual Reference rejection", e, reject)
			}
			rid = bad.OperationID
		}
		next := in
		next.InvocationID = rid
		_, e = svc.Repo.CreateResearchMethodInvocation(ctx, scope, harness.CreateResearchMethodInvocationV1{Request: next, ExpectedPlanDigest: strings.Repeat("f", 64)}, svc.Gateway)
		if e == nil || !strings.Contains(e.Error(), "RESEARCH_METHOD_ID_CONFLICT") {
			t.Fatal("Reference identity entered Research", state, e)
		}
	}
	var actual media.ReferenceVideoInspectionV1 = preview
	researchSourceWire(t, "union-reference-actual-preview", actual)
	researchSourceWire(t, "union-reference-admission", ad)
	researchSourceWire(t, "union-reference-binding", json.RawMessage(binding))
	var still []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT binding FROM reference_video_bindings WHERE plan_id=$1`, ad.PlanID).Scan(&still); e != nil || !bytes.Equal(binding, still) {
		t.Fatal("fixed binding changed", e)
	}
}
