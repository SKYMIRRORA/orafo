package assets

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"strings"
)

func (s *Service) RegisterAuxiliary(ctx context.Context, p data.Principal, projectID, sourceAssetID, operationID, name string, reader io.Reader) (domain.Asset, error) {
	return s.RegisterAuxiliaryInBranch(ctx, p, projectID, "", sourceAssetID, operationID, name, reader)
}
func (s *Service) RegisterAuxiliaryInBranch(ctx context.Context, p data.Principal, projectID, branchID, sourceAssetID, operationID, name string, reader io.Reader) (domain.Asset, error) {
	out := domain.Asset{}
	if !data.CanEdit(p) {
		return out, domain.E("forbidden", "需要蒙版上传权限")
	}
	if e := s.Store.CheckProject(ctx, p, projectID); e != nil {
		return out, e
	}
	source, e := s.Store.Asset(ctx, p, sourceAssetID)
	if e != nil {
		return out, e
	}
	if source["project_id"] != projectID || !strings.HasPrefix(domain.String(source, "mime_type"), "image/") || domain.DecodeRow(source["metadata"])["purpose"] == "mask" {
		return out, domain.E("scope_mismatch", "蒙版需要绑定当前项目的原始图片资产")
	}
	if e = os.MkdirAll(s.Root, 0700); e != nil {
		return out, e
	}
	temp, e := os.CreateTemp(s.Root, "auxiliary-*")
	if e != nil {
		return out, e
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	size, e := io.Copy(temp, io.LimitReader(reader, MaxUpload+1))
	if e != nil {
		return out, e
	}
	if size <= 0 || size > MaxUpload {
		return out, domain.E("file_too_large", "蒙版文件需要为 1 字节至 100 MB")
	}
	sum, _, e := objectstore.HashFile(temp.Name())
	if e != nil {
		return out, e
	}
	if _, e = temp.Seek(0, 0); e != nil {
		return out, e
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "" || name == "." {
		name = "原件像素蒙版.png"
	}
	if len(name) > 300 {
		return out, domain.E("invalid_argument", "蒙版名称过长")
	}
	var row domain.Row
	var stage *StagedArchive
	if quotaPublication(ctx) {
		stage, e = s.StageArchive(ctx, p, name, sum, size, temp)
		if e == nil {
			defer stage.Discard()
			row = stage.Metadata()
		}
	} else {
		row, e = s.PrepareArchive(ctx, p, name, sum, size, temp)
	}
	if e != nil {
		return out, e
	}
	if row["mime_type"] != "image/png" || domain.Number(row, "width") != domain.Number(source, "width") || domain.Number(row, "height") != domain.Number(source, "height") {
		return out, domain.E("invalid_argument", "蒙版必须是与原始图片像素尺寸相同的 PNG")
	}
	meta := domain.DecodeRow(row["metadata"])
	meta["purpose"], meta["sourceAssetId"] = "mask", sourceAssetID
	row["metadata"] = meta
	snap, e := s.Store.SnapshotBranch(ctx, p, projectID, branchID)
	if e != nil {
		return out, e
	}
	commandID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:auxiliary:"+p.WorkspaceID+":"+projectID+":"+operationID)).String()
	assetID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(commandID+":asset")).String()
	row["id"] = assetID
	payload, _ := json.Marshal(domain.Row{"asset": row})
	command := domain.Command{CommandID: commandID, Type: "asset.auxiliary", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: snap.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: payload, CorrelationID: operationID}
	if stage != nil {
		_, e = s.Store.ExecuteAssetUploadWithPublisher(ctx, p, command, stage.Publish)
	} else {
		_, e = s.Store.Execute(ctx, p, command)
	}
	if e != nil {
		return out, e
	}
	stored, e := s.Store.Asset(ctx, p, assetID)
	if e != nil {
		return out, e
	}
	b, _ := json.Marshal(data.API(stored))
	json.Unmarshal(b, &out)
	out.StorageKey = domain.String(stored, "storage_key")
	return out, nil
}
