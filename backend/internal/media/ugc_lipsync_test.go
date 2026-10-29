package media

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (s *videoEnhancementTestStore) AssetTrashState(_ context.Context, _ data.Principal, id string) (data.AssetTrashState, error) {
	return data.AssetTrashState{AssetID: id}, nil
}

type ugcLipsyncTrashStore struct {
	*videoEnhancementTestStore
	trash string
}

func (s *ugcLipsyncTrashStore) AssetTrashState(_ context.Context, _ data.Principal, id string) (data.AssetTrashState, error) {
	return data.AssetTrashState{AssetID: id, Trashed: id == s.trash}, nil
}

func TestUgcLipsyncTrashBothOriginals(t *testing.T) {
	s, p, op := ugcLipsyncFixture(t)
	for _, pin := range []UgcLipsyncSource{op.Video, op.Audio} {
		store := &ugcLipsyncTrashStore{videoEnhancementTestStore: s.Store.(*videoEnhancementTestStore), trash: pin.AssetID}
		if e := ugcLipsyncSourceCurrent(context.Background(), store, p, pin); e == nil {
			t.Fatal("trashed source admitted")
		}
	}
}

func ugcLipsyncFixture(t *testing.T) (*UgcLipsyncService, data.Principal, UgcLipsyncOperation) {
	t.Helper()
	p := data.Principal{UserID: domain.ID(), WorkspaceID: domain.ID(), Role: "owner"}
	project, branch := domain.ID(), domain.ID()
	pin := func(mime string) UgcLipsyncSource {
		return UgcLipsyncSource{ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, EntityID: domain.ID(), EntityRevision: 1, TakeID: domain.ID(), TakeRevision: 1, AssetID: domain.ID(), SHA256: referenceSHA([]byte(mime)), Size: int64(len(mime)), MIMEType: mime}
	}
	video, audio := pin("video/mp4"), pin("audio/wav")
	store := &videoEnhancementTestStore{snapshot: domain.Snapshot{Project: domain.Project{ID: project, BranchID: branch, WorkspaceID: p.WorkspaceID}}}
	for _, source := range []UgcLipsyncSource{video, audio} {
		store.snapshot.Entities = append(store.snapshot.Entities, domain.Row{"id": source.EntityID, "revision": 1})
		store.snapshot.Takes = append(store.snapshot.Takes, domain.Row{"id": source.TakeID, "revision": 1, "assetId": source.AssetID, "entityId": source.EntityID})
		store.snapshot.Assets = append(store.snapshot.Assets, domain.Row{"id": source.AssetID, "sha256": source.SHA256, "size": source.Size, "mimeType": source.MIMEType})
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	op := UgcLipsyncOperation{ID: domain.ID(), ProjectID: project, BranchID: branch, ActorID: p.UserID, WorkspaceID: p.WorkspaceID, State: "prepared", Video: video, Audio: audio, VideoFacts: VideoEnhancementFacts{Width: 256, Height: 256, Frames: 10, FPSNumerator: 10, FPSDenominator: 1, DurationMS: 1000}, AudioFacts: UgcLipsyncAudioFacts{DurationMS: 1000, SampleRate: 16000, Channels: 1}, Engine: ugcLipsyncEngine, ProfileDigest: strings.Repeat("b", 64), CreatedAt: now, UpdatedAt: now}
	op.Digest = ugcLipsyncDigest(op)
	s := &UgcLipsyncService{Store: store, Assets: &videoEnhancementTestAssets{}, Root: t.TempDir()}
	dir, e := s.jobDir(p, op.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = ugcLipsyncWrite(dir, op, true); e != nil {
		t.Fatal(e)
	}
	return s, p, op
}
func TestUgcLipsyncAdmission(t *testing.T) {
	valid := UgcLipsyncPrepare{OperationID: domain.ID(), BranchID: domain.ID(), VideoAssetID: domain.ID(), AudioAssetID: domain.ID()}
	if e := valid.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*UgcLipsyncPrepare){func(v *UgcLipsyncPrepare) { v.AudioAssetID = v.VideoAssetID }, func(v *UgcLipsyncPrepare) { v.BranchID = "../" }, func(v *UgcLipsyncPrepare) { v.OperationID = "https://external" }} {
		v := valid
		mutate(&v)
		if v.Validate() == nil {
			t.Fatal("invalid request admitted")
		}
	}
	s, p, op := ugcLipsyncFixture(t)
	if e := ugcLipsyncTarget(op); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*UgcLipsyncOperation){func(v *UgcLipsyncOperation) { v.AudioFacts.DurationMS += 101 }, func(v *UgcLipsyncOperation) { v.VideoFacts.DurationMS = 10001 }, func(v *UgcLipsyncOperation) { v.VideoFacts.Width = 4096 }, func(v *UgcLipsyncOperation) { v.VideoFacts.FPSDenominator = 1001 }, func(v *UgcLipsyncOperation) { v.VideoFacts.Frames = 301 }} {
		v := op
		mutate(&v)
		if ugcLipsyncTarget(v) == nil {
			t.Fatal("oversized or mismatched media admitted")
		}
	}
	snap := s.Store.(*videoEnhancementTestStore).snapshot
	if _, e := ugcLipsyncPin(p, op.ProjectID, op.BranchID, op.Audio.AssetID, snap, false); e == nil {
		t.Fatal("audio used as video")
	}
	snap.Takes = append(snap.Takes, snap.Takes[1])
	if _, e := ugcLipsyncPin(p, op.ProjectID, op.BranchID, op.Audio.AssetID, snap, true); e == nil {
		t.Fatal("ambiguous audio Take admitted")
	}
}
func TestUgcLipsyncBothSourceRevisionsBytesAndWithdrawal(t *testing.T) {
	for _, index := range []int{0, 1} {
		t.Run([]string{"video", "audio"}[index], func(t *testing.T) {
			s, p, op := ugcLipsyncFixture(t)
			pin := []UgcLipsyncSource{op.Video, op.Audio}[index]
			store := s.Store.(*videoEnhancementTestStore)
			if e := ugcLipsyncSourceCurrent(context.Background(), store, p, pin); e != nil {
				t.Fatal(e)
			}
			file := filepath.Join(t.TempDir(), "original")
			os.WriteFile(file, []byte(pin.MIMEType), 0600)
			s.Assets.(*videoEnhancementTestAssets).file = file
			if _, e := s.copySource(context.Background(), p, pin, t.TempDir()); e != nil {
				t.Fatal(e)
			}
			os.WriteFile(file, []byte(strings.Repeat("x", int(pin.Size))), 0600)
			if _, e := s.copySource(context.Background(), p, pin, t.TempDir()); e == nil {
				t.Fatal("changed actual bytes admitted")
			}
			store.snapshot.Takes[index]["revision"] = 2
			if e := ugcLipsyncSourceCurrent(context.Background(), store, p, pin); e == nil {
				t.Fatal("changed Take revision admitted")
			}
			store.snapshot.Takes[index]["revision"] = 1
			store.snapshot.Assets = store.snapshot.Assets[:index]
			if e := ugcLipsyncSourceCurrent(context.Background(), store, p, pin); e == nil {
				t.Fatal("withdrawn source admitted")
			}
		})
	}
}
func TestUgcLipsyncIdentityDigestCancellationAndMissingGET(t *testing.T) {
	s, p, op := ugcLipsyncFixture(t)
	ctx := context.Background()
	changed := op
	changed.Audio.SHA256 = strings.Repeat("c", 64)
	if ugcLipsyncDigest(changed) == op.Digest {
		t.Fatal("audio omitted from approval")
	}
	changed = op
	changed.VideoFacts.DurationMS++
	if ugcLipsyncDigest(changed) == op.Digest {
		t.Fatal("media facts omitted from approval")
	}
	if _, e := s.Execute(ctx, p, op.ProjectID, op.BranchID, op.ID, strings.Repeat("0", 64)); e == nil {
		t.Fatal("wrong approval admitted")
	}
	foreign := p
	foreign.UserID = domain.ID()
	if _, e := s.Get(ctx, foreign, op.ProjectID, op.BranchID, op.ID); e == nil {
		t.Fatal("foreign actor read receipt")
	}
	unknown := domain.ID()
	if _, e := s.Get(ctx, p, op.ProjectID, op.BranchID, unknown); e == nil {
		t.Fatal("missing ID accepted")
	}
	if _, e := os.Stat(filepath.Join(s.Root, "operations", "ugc-lipsync", p.WorkspaceID, p.UserID, unknown)); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("GET created directory")
	}
	got, e := s.Cancel(ctx, p, op.ProjectID, op.BranchID, op.ID)
	if e != nil || got.State != "cancelled" {
		t.Fatalf("cancel: %+v %v", got, e)
	}
	got, e = s.Execute(ctx, p, op.ProjectID, op.BranchID, op.ID, op.Digest)
	if e != nil || got.State != "cancelled" || s.Assets.(*videoEnhancementTestAssets).imports != 0 {
		t.Fatalf("terminal redispatch: %+v %v", got, e)
	}
}
func TestUgcLipsyncUnknownNeverRedispatches(t *testing.T) {
	s, p, op := ugcLipsyncFixture(t)
	dir, _ := s.jobDir(p, op.ID)
	os.WriteFile(filepath.Join(dir, "execute.lock"), []byte("claimed"), 0600)
	old := time.Now().Add(-time.Minute)
	os.Chtimes(filepath.Join(dir, "execute.lock"), old, old)
	got, e := s.Execute(context.Background(), p, op.ProjectID, op.BranchID, op.ID, op.Digest)
	if e != nil || got.State != "unknown" || s.Assets.(*videoEnhancementTestAssets).imports != 0 {
		t.Fatalf("lost claim: %+v %v", got, e)
	}
}
func TestUgcLipsyncImportedCandidateCrashRecoveryPinsBothSources(t *testing.T) {
	s, p, op := ugcLipsyncFixture(t)
	dir, _ := s.jobDir(p, op.ID)
	op.State = "unknown"
	ugcLipsyncWrite(dir, op, false)
	command := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+p.WorkspaceID+":"+op.ProjectID+":"+op.ID)).String()
	assetID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":asset")).String()
	takeID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":take")).String()
	facts := op.VideoFacts
	facts.AudioStreams = 1
	raw := []byte("unit fixture is not real inference")
	file := filepath.Join(t.TempDir(), "candidate.mp4")
	os.WriteFile(file, raw, 0600)
	s.Assets.(*videoEnhancementTestAssets).file = file
	store := s.Store.(*videoEnhancementTestStore)
	store.snapshot.Assets = append(store.snapshot.Assets, domain.Row{"id": assetID, "sha256": referenceSHA(raw), "size": len(raw), "mimeType": "video/mp4", "width": facts.Width, "height": facts.Height})
	provenance := domain.Row{"operationId": op.ID, "operationDigest": op.Digest, "tool": "ugc-lipsync", "engine": op.Engine, "profileDigest": op.ProfileDigest, "ugcLipsyncVideo": op.Video, "ugcLipsyncAudio": op.Audio, "facts": facts, "automaticallyAdopted": false}
	store.snapshot.Takes = append(store.snapshot.Takes, domain.Row{"id": takeID, "assetId": assetID, "entityId": op.Video.EntityID, "selected": false, "provenance": provenance})
	got, e := s.Get(context.Background(), p, op.ProjectID, op.BranchID, op.ID)
	if e != nil || got.State != "succeeded" || got.Output == nil || got.Output.AssetID != assetID || s.Assets.(*videoEnhancementTestAssets).imports != 0 {
		t.Fatalf("read-only recovery: %+v %v", got, e)
	}
	wrong := op.Audio
	wrong.SHA256 = strings.Repeat("d", 64)
	provenance["ugcLipsyncAudio"] = wrong
	if _, e = s.Get(context.Background(), p, op.ProjectID, op.BranchID, op.ID); e == nil {
		t.Fatal("foreign audio accepted in recovery")
	}
}
func TestUgcLipsyncMissingEngineDoesNotPretendSync(t *testing.T) {
	cap := UgcLipsyncCapabilities(context.Background(), UgcLipsyncConfig{})
	if cap.Available || cap.Reason == "" || cap.Engine != ugcLipsyncEngine {
		t.Fatalf("not real ready: %+v", cap)
	}
}
