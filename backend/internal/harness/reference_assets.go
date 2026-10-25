package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/gateway"
)

// object is the general role accepted by ValidateImageReferenceBytes.
// identity would claim a person and scene would claim a place; this request
// does not classify each project image, and the provider receives ordered bytes.
const projectReferenceRole = "object"

func (s *Service) admitReferenceAssets(ctx context.Context, workspace, actor string, in CreateRunRequest) error {
	if in.ReferenceAssetIDs == nil {
		return nil
	}
	if in.Modality != "image" {
		return &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：只有出图可以带参考图"}
	}
	if in.ImageEdit != nil {
		return &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：不能和蒙版修改一起使用"}
	}
	if len(in.ReferenceInputs) > 0 {
		return &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：不能和另一组参考输入一起使用"}
	}
	if len(in.ReferenceAssetIDs) < 1 || len(in.ReferenceAssetIDs) > 3 {
		return &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：一次需要 1 到 3 张参考图"}
	}
	seen := map[string]bool{}
	for _, id := range in.ReferenceAssetIDs {
		if _, err := uuid.Parse(id); err != nil || seen[id] {
			if seen[id] {
				return &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：参考图不能重复"}
			}
			return &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：参考图必须是本项目的 PNG 或 JPEG 图片"}
		}
		seen[id] = true
	}
	if err := checkProjectReferenceTrash(ctx, s.Repo.Pool, workspace, in.ReferenceAssetIDs); err != nil {
		return err
	}
	if !gateway.SeedreamReferenceSizeAllowed(in.Size) {
		return &RuntimeError{"CONTROL_UNSUPPORTED", "这个画幅暂不支持出图"}
	}
	if s.Gateway == nil {
		return &RuntimeError{"CAPABILITY_UNAVAILABLE", "参考图出图还没有配置"}
	}
	if _, err := s.Gateway.ImageReferenceConfiguration(); err != nil {
		return &RuntimeError{"CAPABILITY_UNAVAILABLE", "参考图出图还没有配置"}
	}
	scope := Scope{WorkspaceID: workspace, ProjectID: in.ProjectID, BranchID: in.BranchID, ActorID: actor}
	if in.TargetObjectID != "" {
		scope.ObjectIDs = []string{in.TargetObjectID}
	}
	_, err := loadProjectReferenceImages(ctx, s.Repo.Pool, s.loadAsset, scope, in.ReferenceAssetIDs)
	return err
}

func loadProjectReferenceImages(ctx context.Context, pool *pgxpool.Pool, load AssetLoader, scope Scope, ids []string) (*gateway.ImageReferenceInputV1, error) {
	if load == nil {
		return nil, &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：参考图暂时读不出来"}
	}
	if err := checkProjectReferenceTrash(ctx, pool, scope.WorkspaceID, ids); err != nil {
		return nil, err
	}
	out := &gateway.ImageReferenceInputV1{Images: make([]gateway.ImageReferenceBytesV1, 0, len(ids))}
	for i, id := range ids {
		var mime, sum, project string
		var width, height int
		err := pool.QueryRow(ctx, `SELECT mime_type,sha256,width,height,project_id::text FROM assets WHERE id=$1 AND workspace_id=$2`, id, scope.WorkspaceID).Scan(&mime, &sum, &width, &height, &project)
		if err != nil || (mime != "image/png" && mime != "image/jpeg") {
			return nil, &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：参考图必须是本项目的 PNG 或 JPEG 图片"}
		}
		if project != scope.ProjectID {
			origin, err := AuthorizeShotPropAsset(ctx, pool, scope, id)
			if err != nil || origin != project {
				return nil, &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：跨工程原件需要本镜已采用道具及有效的原著交接"}
			}
		}
		raw, err := load(ctx, scope, id)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != sum {
			return nil, &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：参考图必须是本项目的 PNG 或 JPEG 图片"}
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || "image/"+format != mime || cfg.Width != width || cfg.Height != height {
			return nil, &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：参考图必须是本项目的 PNG 或 JPEG 图片"}
		}
		out.Images = append(out.Images, gateway.ImageReferenceBytesV1{Index: i + 1, Role: projectReferenceRole, SHA256: sum, MIME: mime, Width: width, Height: height, Orientation: 1, Data: raw})
	}
	if err := gateway.ValidateImageReferenceBytes(out); err != nil {
		return nil, referenceAssetError(err)
	}
	return out, nil
}

func referenceAssetError(err error) error {
	message := "参考图暂时读不出来"
	var ge *gateway.Error
	if errors.As(err, &ge) && ge.Message != "" && !containsAddress(ge.Message) {
		message = ge.Message
	}
	return &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：" + message}
}

func containsAddress(message string) bool {
	return bytes.Contains([]byte(message), []byte("://")) || bytes.Contains([]byte(message), []byte(`\`)) || bytes.Contains([]byte(message), []byte("/"))
}
