package harness

import (
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// Renderer readiness is an observation of the fixed local renderer only. It
// grants no method installation, provider, budget, review, or dispatch authority.
type ProductVisualRendererReadinessV1 struct {
	Configured    bool            `json:"configured"`
	Ready         bool            `json:"ready"`
	ProfileDigest string          `json:"profileDigest,omitempty"`
	Fonts         []artboard.Font `json:"fonts"`
	Code          string          `json:"code"`
	Message       string          `json:"message"`
}

type ProductVisualReadinessV1 struct {
	SchemaVersion int                              `json:"schemaVersion"`
	Kind          string                           `json:"kind"`
	ProjectID     string                           `json:"projectId"`
	BranchID      string                           `json:"branchId"`
	CanEdit       bool                             `json:"canEdit"`
	Renderer      ProductVisualRendererReadinessV1 `json:"renderer"`
}

type ProductVisualDesignTemplateV1 struct {
	OutputSize        string                                  `json:"outputSize"`
	DesignID          string                                  `json:"designId"`
	ProductLayerID    string                                  `json:"productLayerId"`
	BackgroundLayerID string                                  `json:"backgroundLayerId"`
	InitialProperties *domain.ProductVisualDesignPropertiesV1 `json:"initialProperties,omitempty"`
	ExistingDesign    *domain.ProductVisualEntityV1           `json:"existingDesign,omitempty"`
	Code              string                                  `json:"code"`
	Message           string                                  `json:"message"`
}

func productVisualRendererObservation(configured bool, profile artboard.Profile, err error) ProductVisualRendererReadinessV1 {
	out := ProductVisualRendererReadinessV1{Configured: configured, Fonts: []artboard.Font{}, Code: "PRODUCT_VISUAL_RENDERER_NOT_CONFIGURED", Message: "当前未配置固定画板环境；可以读取来源和历史，制作仍不可用"}
	if !configured {
		return out
	}
	out.Code, out.Message = "PRODUCT_VISUAL_RENDERER_UNAVAILABLE", "固定画板环境当前未通过核对；保留原操作与请求，未派发制作"
	if err == nil && profile.SchemaVersion == 1 && domain.ValidSHA256(profile.Digest) {
		out.Ready, out.ProfileDigest = true, profile.Digest
		out.Fonts = append(out.Fonts, profile.Fonts...)
		out.Code, out.Message = "PRODUCT_VISUAL_RENDERER_READY", "固定画板环境当前可核对；执行仍须原方法、来源、预算与人工确认"
	}
	return out
}

func (s *ProductVisualLocal) rendererReadiness(ctx context.Context) ProductVisualRendererReadinessV1 {
	configured := s != nil && s.Renderer.NodePath != "" && s.Renderer.Directory != ""
	if !configured {
		return productVisualRendererObservation(false, artboard.Profile{}, nil)
	}
	// --profile inspects the already installed fixed environment; it never
	// creates a profile, renders a board, or accesses a generation provider.
	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	profile, err := s.ready(probe)
	return productVisualRendererObservation(true, profile, err)
}

func (s *ProductVisualLocal) readinessAuthority(ctx context.Context, p data.Principal, project, branch string) (bool, error) {
	tx, err := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if err = data.ProductVisualMethodAuthorityTx(ctx, tx, p, project, branch, false); err != nil {
		return false, err
	}
	var writable bool
	err = tx.QueryRow(ctx, `SELECT p.status='active' AND m.role IN('owner','editor') FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL`, project, p.WorkspaceID, p.UserID).Scan(&writable)
	if err != nil {
		return false, err
	}
	return writable && p.TokenScope != "read", tx.Commit(ctx)
}

func (s *ProductVisualLocal) ProductVisualReadiness(ctx context.Context, p data.Principal, project, branch string) (ProductVisualReadinessV1, error) {
	out := ProductVisualReadinessV1{SchemaVersion: 1, Kind: "product-visual-readiness", ProjectID: project, BranchID: branch}
	if !domain.ValidProjectRecipeID(project) || !domain.ValidProjectRecipeID(branch) {
		return out, domain.E("invalid_argument", "请明确当前项目与分支")
	}
	if s == nil || s.Repo == nil || s.Repo.Pool == nil {
		return out, domain.E("dependency_unavailable", "当前项目读取服务暂不可用")
	}
	if _, err := s.readinessAuthority(ctx, p, project, branch); err != nil {
		return out, err
	}
	out.Renderer = s.rendererReadiness(ctx)
	// Release the read transaction before the probe, then observe authority
	// again. A revoked reader receives no profile or project response.
	var err error
	out.CanEdit, err = s.readinessAuthority(ctx, p, project, branch)
	return out, err
}

// Initial layer values are a derived editing aid, never a second saved design.
// Original design-preview/CAS validates the complete edited request again.
func productVisualDesignTemplates(record data.ProductVisualMethodRecordV1, renderer ProductVisualRendererReadinessV1, designs []ProductVisualDesignViewV1) []ProductVisualDesignTemplateV1 {
	out := []ProductVisualDesignTemplateV1{}
	for _, output := range record.Plan.Outputs {
		v := ProductVisualDesignTemplateV1{OutputSize: output.Size, DesignID: domain.ProductVisualDerivedID(record.InvocationID, "design", output.Size), ProductLayerID: domain.ProductVisualDerivedID(record.InvocationID, "product-layer", output.Size), BackgroundLayerID: domain.ProductVisualDerivedID(record.InvocationID, "background-layer", output.Size), Code: "PRODUCT_VISUAL_BACKGROUND_REQUIRED", Message: "先明确选择一张实际背景，再核对原构图"}
		for _, design := range designs {
			if design.OutputSize == output.Size {
				v.ExistingDesign = &domain.ProductVisualEntityV1{EntityID: design.EntityID, Revision: design.Revision}
			}
		}
		if v.ExistingDesign != nil {
			v.Code, v.Message = "PRODUCT_VISUAL_DESIGN_EXISTS", "读取当前已保存设计，沿其修订号明确修改；不要重新建立初始图层"
		} else if record.SelectedBackground != nil {
			v.InitialProperties, v.Code, v.Message = productVisualInitialProperties(record, output, v, renderer)
		}
		out = append(out, v)
	}
	return out
}

func productVisualInitialProperties(record data.ProductVisualMethodRecordV1, output domain.ProductVisualOutputPlanV1, ids ProductVisualDesignTemplateV1, renderer ProductVisualRendererReadinessV1) (*domain.ProductVisualDesignPropertiesV1, string, string) {
	if record.Plan.Input.BrandUse != nil && record.Plan.Input.BrandUse.LogoVariantID != "" {
		return nil, "PRODUCT_VISUAL_BRAND_LAYOUT_REQUIRED", "所选品牌标识需要明确符合原品牌几何约束的完整图层，当前初始排版不猜测标识位置"
	}
	font := ""
	if renderer.Ready && renderer.ProfileDigest == record.RendererProfileDigest && len(renderer.Fonts) > 0 {
		font = renderer.Fonts[0].ID
		if use := record.Plan.Input.BrandUse; use != nil && use.FontID != "" {
			font = ""
			for _, allowed := range renderer.Fonts {
				if allowed.ID == use.FontID {
					font = allowed.ID
				}
			}
		}
	}
	if len(record.Plan.Input.Copy) > 0 && font == "" {
		return nil, "PRODUCT_VISUAL_FONT_UNAVAILABLE", "原文案需要可核对的固定环境字体；来源和已保存设计仍可读取"
	}
	bg := record.SelectedBackground
	scale := math.Max(float64(output.Width)/float64(bg.Width), float64(output.Height)/float64(bg.Height))
	w, h := float64(bg.Width)*scale, float64(bg.Height)*scale
	p := &domain.ProductVisualDesignPropertiesV1{Width: output.Width, Height: output.Height, Background: "#ffffff", Elements: []domain.ProductVisualDesignLayerV1{
		{ID: ids.BackgroundLayerID, Type: "image", AssetID: bg.AssetID, X: (float64(output.Width) - w) / 2, Y: (float64(output.Height) - h) / 2, Width: w, Height: h, Opacity: 1},
		{ID: ids.ProductLayerID, Type: "image", AssetID: record.Source.Original.AssetID, X: output.ProductRect.X, Y: output.ProductRect.Y, Width: output.ProductRect.Width, Height: output.ProductRect.Height, Opacity: 1},
	}}
	for i, literal := range record.Plan.Input.Copy {
		rect := output.CopyRect
		lineHeight := rect.Height / float64(len(record.Plan.Input.Copy))
		p.Elements = append(p.Elements, domain.ProductVisualDesignLayerV1{ID: literal.ID, Type: "text", Text: literal.Text, X: rect.X, Y: rect.Y + float64(i)*lineHeight, Width: rect.Width, Height: lineHeight, Opacity: 1, FontFamily: font, FontSize: math.Max(1, math.Min(32, lineHeight/2)), FontWeight: 400, LineHeight: 1.2, Color: "#111111"})
	}
	if err := p.Validate(); err != nil {
		return nil, "PRODUCT_VISUAL_LAYOUT_UNAVAILABLE", "当前冻结计划没有可安全使用的初始图层；请保留原记录核对"
	}
	return p, "PRODUCT_VISUAL_INITIAL_DESIGN", "仅为原冻结计划的可编辑初始图层，需经原构图预览与明确保存才写入"
}
