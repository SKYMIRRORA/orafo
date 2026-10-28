package harness

import (
	"context"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"path/filepath"
)

const productVisualRenderRecipe = "product-visual.render-fixed-v1"

// Internal admission only. No HTTP route or generic Production role exposes it.
// Layers are always read from the saved design revision, never from this input.
type ProductVisualRenderAdmissionV1 struct {
	PlanID               string                       `json:"planId"`
	Design               domain.ProductVisualEntityV1 `json:"design"`
	Input                domain.ProductVisualInputV1  `json:"input"`
	ExpectedSourceDigest string                       `json:"expectedSourceDigest"`
	ExpectedPlanDigest   string                       `json:"expectedPlanDigest"`
	OutputSize           string                       `json:"outputSize"`
	ProductLayerID       string                       `json:"productLayerId"`
	ProfileDigest        string                       `json:"profileDigest"`
}
type productVisualRenderImage struct {
	Original domain.ProductVisualImageV1 `json:"original"`
}
type productVisualRenderBinding struct {
	Method            *productVisualMethodRenderParent   `json:"method,omitempty"`
	SchemaVersion     int                                `json:"schemaVersion"`
	Scope             domain.ProductVisualScopeV1        `json:"scope"`
	Admission         ProductVisualRenderAdmissionV1     `json:"admission"`
	Source            domain.FrozenProductVisualSourceV1 `json:"source"`
	Plan              domain.ProductVisualPlanV1         `json:"plan"`
	TaskID            string                             `json:"taskId"`
	RunID             string                             `json:"runId"`
	Generation        int                                `json:"generation"`
	SavedDesignSHA256 string                             `json:"savedDesignSha256"`
	// Canonical typed request has no binary media. Actual bytes are reloaded.
	RequestJSON string                     `json:"requestJson"`
	Images      []productVisualRenderImage `json:"images"`
	Digest      string                     `json:"digest"`
}
type ProductVisualLocal struct {
	SourceArchiveBuilder ProductVisualSourceArchiveBuilder
	Repo                 *Repository
	Store                *data.Store
	Assets               *assets.Service
	Renderer             artboard.Renderer
}

func (a *Activities) ConfigureProductVisualLocal(store *data.Store, originals *assets.Service, renderer artboard.Renderer) {
	a.Repo.ProductVisualAssetVerifier = originals.VerifyProductVisualAsset
	a.ProductVisualLocal = &ProductVisualLocal{Repo: a.Repo, Store: store, Assets: originals, Renderer: renderer}
}

// ConfigureProductVisualRuntime is an explicit worker-only capability. Empty
// settings preserve the previous worker exactly; no public role is registered.
func (a *Activities) ConfigureProductVisualRuntime(ctx context.Context, store *data.Store, originals *assets.Service, directory, profileDigest string) error {
	if directory == "" && profileDigest == "" {
		return nil
	}
	if !filepath.IsAbs(directory) || !domain.ValidSHA256(profileDigest) {
		return productVisualLocalError("本地画板环境必须同时配置绝对目录与固定环境摘要")
	}
	renderer, e := artboard.FixedNodeRenderer(directory)
	if e != nil {
		return e
	}
	candidate := &ProductVisualLocal{Repo: a.Repo, Store: store, Assets: originals, Renderer: renderer}
	profile, e := candidate.ready(ctx)
	if e != nil {
		return e
	}
	if profile.Digest != profileDigest {
		return productVisualLocalError("本地画板环境与部署声明不一致")
	}
	a.Repo.ProductVisualAssetVerifier = originals.VerifyProductVisualAsset
	a.ProductVisualLocal = candidate
	return nil
}
func productVisualLocalError(message string) error {
	return invocationError("PRODUCT_VISUAL_RENDER_BLOCKED", message)
}
func (s *ProductVisualLocal) ready(ctx context.Context) (artboard.Profile, error) {
	if s == nil || s.Repo == nil || s.Store == nil || s.Assets == nil {
		return artboard.Profile{}, productVisualLocalError("固定渲染服务未配置")
	}
	return s.Renderer.Profile(ctx)
}
