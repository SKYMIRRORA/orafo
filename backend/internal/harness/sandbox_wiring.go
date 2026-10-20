package harness

import (
	"context"
	"io"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

func SandboxAssetLoader(store *data.Store, service *assets.Service) SandboxLoader {
	return func(ctx context.Context, scope Scope, id string) ([]byte, error) {
		p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
		if e := store.CheckProject(ctx, p, scope.ProjectID); e != nil {
			return nil, e
		}
		asset, e := store.Asset(ctx, p, id)
		if e != nil {
			return nil, e
		}
		if domain.String(asset, "project_id") != scope.ProjectID {
			return nil, sandboxError("SANDBOX_SOURCE_UNAVAILABLE", "素材不属于固定项目")
		}
		path, e := service.Resolve(ctx, p, id)
		if e != nil {
			return nil, e
		}
		file, e := os.Open(path)
		if e != nil {
			return nil, e
		}
		defer file.Close()
		b, e := io.ReadAll(io.LimitReader(file, (64<<20)+1))
		if e != nil {
			return nil, e
		}
		if len(b) > 64<<20 {
			return nil, sandboxError("SANDBOX_INPUT_TOO_LARGE", "单项素材超过64 MiB")
		}
		return b, nil
	}
}
