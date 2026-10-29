package media

import (
	"context"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strings"
)

func ugcLipsyncPin(p data.Principal, project, branch, assetID string, snap domain.Snapshot, audio bool) (UgcLipsyncSource, error) {
	var asset, take, entity domain.Row
	for _, row := range snap.Assets {
		if domain.String(row, "id") == assetID {
			asset = row
		}
	}
	for _, row := range snap.Takes {
		if domain.String(row, "assetId") == assetID {
			if take != nil {
				return UgcLipsyncSource{}, domain.E("invalid_argument", "原件关联多个Take，不能确定固定来源")
			}
			take = row
		}
	}
	if take != nil {
		for _, row := range snap.Entities {
			if domain.String(row, "id") == domain.String(take, "entityId") {
				entity = row
			}
		}
	}
	if asset == nil || take == nil || entity == nil {
		return UgcLipsyncSource{}, domain.E("not_found", "当前分支没有该原件与唯一Take")
	}
	pin := UgcLipsyncSource{ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, EntityID: domain.String(entity, "id"), EntityRevision: int64(domain.Number(entity, "revision")), TakeID: domain.String(take, "id"), TakeRevision: int64(domain.Number(take, "revision")), AssetID: assetID, SHA256: domain.String(asset, "sha256"), Size: int64(domain.Number(asset, "size")), MIMEType: domain.String(asset, "mimeType")}
	if err := pin.Validate(); err != nil {
		return pin, err
	}
	if strings.HasPrefix(pin.MIMEType, "audio/") != audio {
		return pin, domain.E("invalid_argument", "画面与声音的原件类型不匹配")
	}
	return pin, nil
}
func ugcLipsyncSourceCurrent(ctx context.Context, s UgcLipsyncStore, p data.Principal, pin UgcLipsyncSource) error {
	if err := pin.Validate(); err != nil {
		return err
	}
	if p.UserID != pin.ActorID || p.WorkspaceID != pin.WorkspaceID {
		return domain.E("forbidden", "固定来源不属于当前身份")
	}
	snap, err := s.SnapshotBranch(ctx, p, pin.ProjectID, pin.BranchID)
	if err != nil {
		return err
	}
	if snap.Project.ID != pin.ProjectID || snap.Project.BranchID != pin.BranchID || snap.Project.WorkspaceID != pin.WorkspaceID {
		return domain.E("forbidden", "固定来源不属于当前分支")
	}
	current, err := ugcLipsyncPin(p, pin.ProjectID, pin.BranchID, pin.AssetID, snap, strings.HasPrefix(pin.MIMEType, "audio/"))
	if err != nil {
		return err
	}
	if current != pin {
		return domain.E("conflict", "固定画面或声音的对象、Take、版本或原件已改变")
	}
	trash, err := s.AssetTrashState(ctx, p, pin.AssetID)
	if err != nil {
		return err
	}
	if trash.Trashed {
		return domain.E("asset_trashed", "固定画面或声音已移入回收站，不能继续口型同步")
	}
	return s.CheckProject(ctx, p, pin.ProjectID)
}
func (s *UgcLipsyncService) sourcesCurrent(ctx context.Context, p data.Principal, op UgcLipsyncOperation) error {
	for _, pin := range []UgcLipsyncSource{op.Video, op.Audio} {
		if err := ugcLipsyncSourceCurrent(ctx, s.Store, p, pin); err != nil {
			return err
		}
		if _, err := s.Assets.Resolve(ctx, p, pin.AssetID); err != nil {
			return err
		}
	}
	return nil
}
func (s *UgcLipsyncService) copySource(ctx context.Context, p data.Principal, pin UgcLipsyncSource, dir string) (string, error) {
	if err := ugcLipsyncSourceCurrent(ctx, s.Store, p, pin); err != nil {
		return "", err
	}
	path, err := s.Assets.Resolve(ctx, p, pin.AssetID)
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != pin.Size {
		return "", domain.E("conflict", "实际来源大小改变")
	}
	raw, err := io.ReadAll(io.LimitReader(f, pin.Size+1))
	if err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if int64(len(raw)) != pin.Size || referenceSHA(raw) != pin.SHA256 {
		return "", domain.E("conflict", "实际来源字节与固定SHA不一致")
	}
	name := "video.source"
	if strings.HasPrefix(pin.MIMEType, "audio/") {
		name = "audio.source"
	}
	out := filepath.Join(dir, name)
	return out, os.WriteFile(out, raw, 0600)
}
