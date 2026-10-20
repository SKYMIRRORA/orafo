package media

import (
	"context"
	"errors"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

type referenceStoreFixture struct {
	snap     domain.Snapshot
	revoked  bool
	reads    int
	changeAt int
}

func (s *referenceStoreFixture) CheckProject(context.Context, data.Principal, string) error {
	if s.revoked {
		return domain.E("forbidden", "revoked")
	}
	return nil
}
func (s *referenceStoreFixture) SnapshotBranch(ctx context.Context, p data.Principal, project, branch string) (domain.Snapshot, error) {
	s.reads++
	if s.changeAt > 0 && s.reads >= s.changeAt {
		s.snap.Takes[0]["revision"] = int64(2)
	}
	return s.snap, s.CheckProject(ctx, p, project)
}

type referenceAssetFixture struct {
	path  string
	after func()
}

func (s referenceAssetFixture) Resolve(context.Context, data.Principal, string) (string, error) {
	if s.after != nil {
		s.after()
	}
	return s.path, nil
}
func referenceStoreFor(pin domain.ReferenceVideoSourceV1) *referenceStoreFixture {
	return &referenceStoreFixture{snap: domain.Snapshot{Project: domain.Project{ID: pin.ProjectID, WorkspaceID: pin.WorkspaceID, BranchID: pin.BranchID}, Entities: []domain.Row{{"id": pin.EntityID, "revision": pin.EntityRevision}}, Takes: []domain.Row{{"id": pin.TakeID, "revision": pin.TakeRevision, "entityId": pin.EntityID, "assetId": pin.AssetID}}, Assets: []domain.Row{{"id": pin.AssetID, "sha256": pin.SHA256, "size": pin.Size, "mimeType": pin.MIMEType}}}}
}
func TestReferenceVideoSourceBindingAndReadbackAuthority(t *testing.T) {
	referenceTestLinux(t)
	raw := referenceClip(t)
	in := referenceTestInput(raw)
	p := data.Principal{UserID: in.Source.ActorID, WorkspaceID: in.Source.WorkspaceID}
	file := filepath.Join(t.TempDir(), "asset.mp4")
	os.WriteFile(file, raw, 0600)
	t.Run("authorized unchanged original", func(t *testing.T) {
		s := referenceStoreFor(in.Source)
		out, e := AnalyzeReferenceVideoAsset(context.Background(), s, referenceAssetFixture{path: file}, p, in)
		if e != nil || out.Digest == "" || s.reads != 2 {
			t.Fatal("valid source failed or missing readback", e, s.reads)
		}
	})
	t.Run("current source rechecked after analysis", func(t *testing.T) {
		s := referenceStoreFor(in.Source)
		s.changeAt = 2
		out, e := AnalyzeReferenceVideoAsset(context.Background(), s, referenceAssetFixture{path: file}, p, in)
		if e == nil || out.Digest != "" {
			t.Fatal("changed Take leaked usable result")
		}
	})
	t.Run("revoked permission after bytes fetched", func(t *testing.T) {
		s := referenceStoreFor(in.Source)
		out, e := AnalyzeReferenceVideoAsset(context.Background(), s, referenceAssetFixture{path: file, after: func() { s.revoked = true }}, p, in)
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "forbidden" || out.Digest != "" {
			t.Fatal(e)
		}
	})
	t.Run("scope and exact binding", func(t *testing.T) {
		for _, change := range []func(*referenceStoreFixture){func(s *referenceStoreFixture) { s.snap.Project.BranchID = domain.ID() }, func(s *referenceStoreFixture) { s.snap.Takes[0]["assetId"] = domain.ID() }, func(s *referenceStoreFixture) { s.snap.Entities = nil }, func(s *referenceStoreFixture) { s.snap.Assets[0]["sha256"] = "bad" }} {
			s := referenceStoreFor(in.Source)
			change(s)
			if e := referenceSourceCurrent(context.Background(), s, p, in.Source); e == nil {
				t.Fatal("wrong source binding passed")
			}
		}
		other := p
		other.UserID = domain.ID()
		if e := referenceSourceCurrent(context.Background(), referenceStoreFor(in.Source), other, in.Source); e == nil {
			t.Fatal("wrong actor passed")
		}
	})
}
