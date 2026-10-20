package harness

import (
	"context"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

// ConfigureSeriesAdaptationRuntime reuses the existing media and fixed Canvas
// engines. No public request can choose an executable or grant source access.
// Video remains available without Canvas; a board with missing fixed fonts is
// explicitly unavailable, rather than silently using system fallbacks.
func (a *Activities) ConfigureSeriesAdaptationRuntime(store *data.Store, originals *assets.Service, plans *media.PlanService) error {
	if a.Repo == nil || store == nil || originals == nil || plans == nil || plans.Compiler == nil {
		return invocationError("SERIES_RENDER_UNAVAILABLE", "原制作与媒体读取服务尚未配置")
	}
	local := &SeriesLocal{Repo: a.Repo, Compiler: plans.Compiler, Assets: originals}
	local.ResolveMedia = func(ctx context.Context, scope Scope, source domain.RenderSource) (string, error) {
		if source.ProjectID != scope.ProjectID {
			return "", invocationError("SERIES_RENDER_INVALID", "媒体不在原制作范围内")
		}
		return plans.Resolver(data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID})(ctx, source)
	}
	local.LoadScopedImage = func(ctx context.Context, scope Scope, pin domain.SeriesAssetPinV1) ([]byte, error) {
		if pin.ProjectID != scope.ProjectID {
			return nil, invocationError("SERIES_RENDER_INVALID", "图像不在原制作范围内")
		}
		return plans.LoadSeriesImageV1(data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID})(ctx, pin)
	}
	a.Repo.SeriesAssetVerifier = plans.VerifySeriesAssetV1
	a.Repo.SeriesFontVerifier = media.VerifySeriesFontV1
	if a.ProductVisualLocal != nil {
		local.Renderer = a.ProductVisualLocal.Renderer
		a.Repo.SeriesFontVerifier = func(ctx context.Context, id string) (domain.SeriesFontProofV1, error) {
			p, e := local.Renderer.Profile(ctx)
			if e != nil {
				return domain.SeriesFontProofV1{}, e
			}
			for _, f := range p.Fonts {
				if f.ID == id {
					return domain.SeriesFontProofV1{FontID: id, SHA256: f.SHA256}, nil
				}
			}
			return domain.SeriesFontProofV1{}, invocationError("SERIES_RENDER_UNAVAILABLE", "原字体不在固定本地渲染环境内")
		}
	}
	a.SeriesLocal = local
	return nil
}
