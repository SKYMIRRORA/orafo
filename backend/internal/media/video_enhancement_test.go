package media

import (
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type videoEnhancementTestStore struct {
	snapshot domain.Snapshot
	denied   bool
}

func (s *videoEnhancementTestStore) CheckProject(context.Context, data.Principal, string) error {
	if s.denied {
		return domain.E("forbidden", "revoked")
	}
	return nil
}
func (s *videoEnhancementTestStore) SnapshotBranch(context.Context, data.Principal, string, string) (domain.Snapshot, error) {
	if s.denied {
		return domain.Snapshot{}, domain.E("forbidden", "revoked")
	}
	return s.snapshot, nil
}
func (s *videoEnhancementTestStore) CheckVideoEnhancementWrite(_ context.Context, p data.Principal, _ string) error {
	if s.denied || !data.CanEdit(p) {
		return domain.E("forbidden", "revoked")
	}
	return nil
}

type videoEnhancementTestAssets struct {
	file    string
	imports int
}

func (s *videoEnhancementTestAssets) Resolve(context.Context, data.Principal, string) (string, error) {
	return s.file, nil
}
func (s *videoEnhancementTestAssets) RegisterOperationInBranchWithProvenance(context.Context, data.Principal, string, string, string, string, string, string, io.Reader, domain.Row) (domain.Asset, domain.Take, error) {
	s.imports++
	return domain.Asset{}, domain.Take{}, errors.New("test registrar not configured")
}

func videoEnhancementFixture(t *testing.T) (*VideoEnhancementService, data.Principal, VideoEnhancementOperation) {
	t.Helper()
	p := data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), Role: "owner"}
	project, branch := domain.ID(), domain.ID()
	source := domain.ReferenceVideoSourceV1{ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, EntityID: domain.ID(), EntityRevision: 1, TakeID: domain.ID(), TakeRevision: 1, AssetID: domain.ID(), SHA256: strings.Repeat("a", 64), Size: 4, MIMEType: "video/mp4"}
	store := &videoEnhancementTestStore{snapshot: domain.Snapshot{Project: domain.Project{ID: project, BranchID: branch, WorkspaceID: p.WorkspaceID}}}
	store.snapshot.Entities = []domain.Row{{"id": source.EntityID, "revision": 1}}
	store.snapshot.Takes = []domain.Row{{"id": source.TakeID, "revision": 1, "entityId": source.EntityID, "assetId": source.AssetID}}
	store.snapshot.Assets = []domain.Row{{"id": source.AssetID, "sha256": source.SHA256, "size": source.Size, "mimeType": source.MIMEType}}
	s := &VideoEnhancementService{Store: store, Assets: &videoEnhancementTestAssets{}, Root: t.TempDir()}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	op := VideoEnhancementOperation{ID: domain.ID(), ProjectID: project, BranchID: branch, ActorID: p.UserID, WorkspaceID: p.WorkspaceID, Source: source, Kind: VideoSmoothing, State: "prepared", TargetFPS: 60, Engine: "rife-ncnn-vulkan", ProfileDigest: strings.Repeat("b", 64), SourceFacts: VideoEnhancementFacts{Width: 128, Height: 72, Frames: 24, FPSNumerator: 24, FPSDenominator: 1, DurationMS: 1000}, CreatedAt: now, UpdatedAt: now}
	op.Digest = videoEnhancementDigest(op)
	dir, e := s.jobDir(p, op.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = videoEnhancementWrite(dir, op, true); e != nil {
		t.Fatal(e)
	}
	return s, p, op
}

func TestVideoEnhancementParameterAdmission(t *testing.T) {
	valid := VideoEnhancementPrepare{OperationID: domain.ID(), BranchID: domain.ID(), SourceAssetID: domain.ID(), Kind: VideoSmoothing, TargetFPS: 60}
	if e := valid.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*VideoEnhancementPrepare){func(v *VideoEnhancementPrepare) { v.OperationID = "../escape" }, func(v *VideoEnhancementPrepare) { v.TargetFPS = 120 }, func(v *VideoEnhancementPrepare) { v.Scale = 2 }, func(v *VideoEnhancementPrepare) { v.Kind = "shell" }, func(v *VideoEnhancementPrepare) { v.Kind = VideoUpscaler; v.Scale = 2 }} {
		v := valid
		change(&v)
		if v.Validate() == nil {
			t.Fatalf("accepted invalid parameters: %+v", v)
		}
	}
	valid.Kind = VideoUpscaler
	valid.TargetFPS = 0
	valid.Scale = 4
	if e := valid.Validate(); e != nil {
		t.Fatal(e)
	}
}

func TestVideoEnhancementPrivateScopeAndRevocation(t *testing.T) {
	s, p, op := videoEnhancementFixture(t)
	ctx := context.Background()
	if got, e := s.Get(ctx, p, op.ProjectID, op.BranchID, op.ID); e != nil || got.ID != op.ID {
		t.Fatalf("read original: %v", e)
	}
	for _, kind := range []string{"actor", "workspace", "branch", "project"} {
		pp := p
		project, branch := op.ProjectID, op.BranchID
		switch kind {
		case "actor":
			pp.UserID = domain.ID()
		case "workspace":
			pp.WorkspaceID = domain.ID()
		case "branch":
			branch = domain.ID()
		case "project":
			project = domain.ID()
		}
		if _, e := s.Get(ctx, pp, project, branch, op.ID); e == nil {
			t.Fatal("scope accepted: " + kind)
		}
	}
	s.Store.(*videoEnhancementTestStore).denied = true
	if _, e := s.Get(ctx, p, op.ProjectID, op.BranchID, op.ID); e == nil {
		t.Fatal("revoked source accessible")
	}
}

func TestVideoEnhancementFixedReceiptAndNoRedispatch(t *testing.T) {
	s, p, op := videoEnhancementFixture(t)
	ctx := context.Background()
	dir, _ := s.jobDir(p, op.ID)
	op.State = "succeeded"
	if e := videoEnhancementWrite(dir, op, false); e != nil {
		t.Fatal(e)
	}
	got, e := s.Execute(ctx, p, op.ProjectID, op.BranchID, op.ID, op.Digest)
	if e != nil || got.State != "succeeded" {
		t.Fatalf("terminal replay: %+v %v", got, e)
	}
	if s.Assets.(*videoEnhancementTestAssets).imports != 0 {
		t.Fatal("replay imported again")
	}
	if _, e = s.Execute(ctx, p, op.ProjectID, op.BranchID, op.ID, strings.Repeat("0", 64)); e == nil {
		t.Fatal("tampered approval accepted")
	}
	op.Scale = 4
	if e = videoEnhancementWrite(dir, op, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Get(ctx, p, op.ProjectID, op.BranchID, op.ID); e == nil {
		t.Fatal("tampered receipt accepted")
	}
}

func TestVideoEnhancementLostClaimIsUnknown(t *testing.T) {
	for _, state := range []string{"prepared", "running"} {
		t.Run(state, func(t *testing.T) {
			s, p, op := videoEnhancementFixture(t)
			dir, _ := s.jobDir(p, op.ID)
			op.State = state
			if e := videoEnhancementWrite(dir, op, false); e != nil {
				t.Fatal(e)
			}
			lock := filepath.Join(dir, "execute.lock")
			if e := os.WriteFile(lock, []byte("claimed"), 0600); e != nil {
				t.Fatal(e)
			}
			old := time.Now().Add(-time.Minute)
			os.Chtimes(lock, old, old)
			got, e := s.Get(context.Background(), p, op.ProjectID, op.BranchID, op.ID)
			if e != nil || got.State != "unknown" {
				t.Fatalf("lost claim: %+v %v", got, e)
			}
			if s.Assets.(*videoEnhancementTestAssets).imports != 0 {
				t.Fatal("recovery imported output")
			}
		})
	}
}

func TestVideoEnhancementCancelIsOriginalOperationOnly(t *testing.T) {
	s, p, op := videoEnhancementFixture(t)
	got, e := s.Cancel(context.Background(), p, op.ProjectID, op.BranchID, op.ID)
	if e != nil || got.State != "cancelled" {
		t.Fatalf("cancel: %+v %v", got, e)
	}
	got, e = s.Execute(context.Background(), p, op.ProjectID, op.BranchID, op.ID, op.Digest)
	if e != nil || got.State != "cancelled" {
		t.Fatalf("cancelled replay: %+v %v", got, e)
	}
	p.Role = "viewer"
	if _, e = s.Cancel(context.Background(), p, op.ProjectID, op.BranchID, op.ID); e == nil {
		t.Fatal("viewer cancellation accepted")
	}
}

func TestVideoEnhancementTargetLimits(t *testing.T) {
	_, _, op := videoEnhancementFixture(t)
	target, e := videoEnhancementTarget(op)
	if e != nil || target.Frames != 60 {
		t.Fatalf("target: %+v %v", target, e)
	}
	op.Kind = VideoUpscaler
	op.TargetFPS = 0
	op.Scale = 4
	target, e = videoEnhancementTarget(op)
	if e != nil || target.Width != 512 || target.Height != 288 {
		t.Fatalf("scale: %+v %v", target, e)
	}
	op.SourceFacts.Width = 1920
	op.SourceFacts.Height = 1080
	if _, e = videoEnhancementTarget(op); e == nil {
		t.Fatal("8K accepted")
	}
	op.Kind = VideoSmoothing
	op.Scale = 0
	op.TargetFPS = 30
	op.SourceFacts.FPSNumerator = 60
	if _, e = videoEnhancementTarget(op); e == nil {
		t.Fatal("downsample presented as interpolation")
	}
}

func TestVideoEnhancementAISequenceMustBeCompleteAndMeasured(t *testing.T) {
	dir := t.TempDir()
	facts := VideoEnhancementFacts{Width: 16, Height: 16, Frames: 2}
	write := func(name string, width int) {
		f, e := os.Create(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, image.NewRGBA(image.Rect(0, 0, width, 16))); e != nil {
			t.Fatal(e)
		}
		f.Close()
	}
	write("00000000.png", 16)
	if _, e := videoEnhancementFrames(dir, facts); e == nil {
		t.Fatal("missing frame accepted")
	}
	write("00000001.png", 32)
	if _, e := videoEnhancementFrames(dir, facts); e == nil {
		t.Fatal("wrong output size accepted")
	}
	write("00000001.png", 16)
	if first, e := videoEnhancementFrames(dir, facts); e != nil || first != 0 {
		t.Fatalf("valid sequence: %d %v", first, e)
	}
	write("00000003.png", 16)
	if _, e := videoEnhancementFrames(dir, facts); e == nil {
		t.Fatal("extra frame accepted")
	}
}

func TestVideoEnhancementUnavailableDoesNotFallback(t *testing.T) {
	items := VideoEnhancementCapabilities(context.Background(), VideoEnhancementConfig{})
	if len(items) != 2 {
		t.Fatal(items)
	}
	for _, item := range items {
		if item.Available || item.Reason == "" {
			t.Fatalf("missing AI engine enabled: %+v", item)
		}
	}
	_, e := videoEnhancementSecureDir(t.TempDir(), "operations", "..", "video-enhancement")
	if e == nil {
		t.Fatal("path traversal accepted")
	}
}

func TestVideoEnhancementMissingGETDoesNotCreateJobDirectories(t *testing.T) {
	s, p, op := videoEnhancementFixture(t)
	unknown := domain.ID()
	if _, e := s.Get(context.Background(), p, op.ProjectID, op.BranchID, unknown); e == nil {
		t.Fatal("missing operation returned success")
	}
	if _, e := os.Stat(filepath.Join(s.Root, "operations", "video-enhancement", p.WorkspaceID, p.UserID, unknown)); !errors.Is(e, os.ErrNotExist) {
		t.Fatalf("GET created an empty job directory: %v", e)
	}
}

func TestVideoEnhancementImportedCandidateCrashRecovery(t *testing.T) {
	s, p, op := videoEnhancementFixture(t)
	dir, _ := s.jobDir(p, op.ID)
	op.State = "unknown"
	if e := videoEnhancementWrite(dir, op, false); e != nil {
		t.Fatal(e)
	}
	command := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+p.WorkspaceID+":"+op.ProjectID+":"+op.ID)).String()
	assetID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":asset")).String()
	takeID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":take")).String()
	facts, e := videoEnhancementTarget(op)
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "already-imported.mp4")
	raw := []byte("test the original import identity and immutable receipt recovery")
	if e = os.WriteFile(file, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s.Assets.(*videoEnhancementTestAssets).file = file
	store := s.Store.(*videoEnhancementTestStore)
	store.snapshot.Assets = append(store.snapshot.Assets, domain.Row{"id": assetID, "sha256": referenceSHA(raw), "size": int64(len(raw)), "mimeType": "video/mp4", "width": facts.Width, "height": facts.Height})
	store.snapshot.Takes = append(store.snapshot.Takes, domain.Row{"id": takeID, "entityId": op.Source.EntityID, "assetId": assetID, "selected": false, "provenance": domain.Row{"operationId": op.ID, "operationDigest": op.Digest, "tool": op.Kind, "profileDigest": op.ProfileDigest, "engine": op.Engine, "source": "import_or_provider", "videoEnhancementSource": op.Source, "facts": facts, "automaticallyAdopted": false}})
	got, e := s.Get(context.Background(), p, op.ProjectID, op.BranchID, op.ID)
	if e != nil || got.State != "succeeded" || got.Output == nil || got.Output.AssetID != assetID || s.Assets.(*videoEnhancementTestAssets).imports != 0 {
		t.Fatalf("read-only original import recovery: %+v %v", got, e)
	}
	store.snapshot.Takes[1]["provenance"].(domain.Row)["operationDigest"] = strings.Repeat("0", 64)
	if _, e = s.Get(context.Background(), p, op.ProjectID, op.BranchID, op.ID); e == nil {
		t.Fatal("foreign result adopted as recovered output")
	}
}

func TestVideoEnhancementExactWeightsAndLaunchReadiness(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux resource-limited engine profiles")
	}
	root := t.TempDir()
	models := filepath.Join(root, "rife-v4.6")
	if e := os.Mkdir(models, 0700); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"unrelated.param", "unrelated.bin"} {
		if e := os.WriteFile(filepath.Join(models, name), []byte("not a RIFE weight"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	config := VideoEnhancementConfig{FFmpeg: "/bin/true", FFprobe: "/bin/true", Limiter: "/usr/bin/prlimit", RIFEBinary: "/bin/true", RIFEModels: models}
	if _, e := config.profile(context.Background(), VideoSmoothing); e == nil || !strings.Contains(e.Error(), "flownet") {
		t.Fatalf("unrelated model files admitted: %v", e)
	}
	for _, name := range []string{"flownet.param", "flownet.bin"} {
		if e := os.WriteFile(filepath.Join(models, name), []byte("invalid weights"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := config.profile(context.Background(), VideoSmoothing); e == nil {
		t.Fatal("unlaunchable/non-engine executable declared ready")
	}
}
