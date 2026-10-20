package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/google/uuid"
	"math"
	"strings"
	"unicode/utf8"
)

const ProjectRecipeCommand = "project.recipe.instantiate"
const ProjectRecipeCompiler = "orafo-product-card-v1"

type ProjectRecipeIdentity struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Digest  string `json:"digest"`
}
type ProjectRecipeOutputIDs struct {
	ArtboardID   string `json:"artboardId"`
	BoardItemID  string `json:"boardItemId"`
	ImageLayerID string `json:"imageLayerId"`
	TitleLayerID string `json:"titleLayerId"`
}
type ProjectRecipeRequest struct {
	SchemaVersion int                    `json:"schemaVersion"`
	BranchID      string                 `json:"branchId"`
	Recipe        ProjectRecipeIdentity  `json:"recipe"`
	Size          string                 `json:"size"`
	AssetID       string                 `json:"assetId"`
	Title         string                 `json:"title"`
	OutputIDs     ProjectRecipeOutputIDs `json:"outputIds"`
}
type ProjectRecipeScope struct {
	WorkspaceID     string `json:"workspaceId"`
	ProjectID       string `json:"projectId"`
	BranchID        string `json:"branchId"`
	ActorID         string `json:"actorId"`
	BoardID         string `json:"boardId"`
	ProjectRevision int64  `json:"projectRevision"`
	BranchRevision  int64  `json:"branchRevision"`
}
type ProjectRecipeSource struct {
	AssetID       string `json:"assetId"`
	SHA256        string `json:"sha256"`
	Size          int64  `json:"size"`
	MimeType      string `json:"mimeType"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	DisplayWidth  int    `json:"displayWidth"`
	DisplayHeight int    `json:"displayHeight"`
	Orientation   int    `json:"orientation"`
}
type ProjectRecipeFocus struct {
	View        string `json:"view"`
	EntityID    string `json:"entityId"`
	BoardItemID string `json:"boardItemId"`
}
type ProjectRecipeOutput struct {
	MimeType string `json:"mimeType"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}
type ProjectRecipeDiagnostic struct {
	Code     string `json:"code"`
	Slot     string `json:"slot"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}
type ProjectRecipePlan struct {
	Kind            string                    `json:"kind"`
	SchemaVersion   int                       `json:"schemaVersion"`
	CompilerVersion string                    `json:"compilerVersion"`
	Scope           ProjectRecipeScope        `json:"scope"`
	Request         ProjectRecipeRequest      `json:"request"`
	Source          ProjectRecipeSource       `json:"source"`
	InputDigest     string                    `json:"inputDigest"`
	Design          Row                       `json:"design"`
	Output          ProjectRecipeOutput       `json:"output"`
	DefaultFocus    ProjectRecipeFocus        `json:"defaultFocus"`
	Diagnostics     []ProjectRecipeDiagnostic `json:"diagnostics"`
	Digest          string                    `json:"digest"`
}
type ProjectRecipeDescriptor struct {
	Recipe             ProjectRecipeIdentity `json:"recipe"`
	CompilerVersion    string                `json:"compilerVersion"`
	Name               string                `json:"name"`
	RequiresProvider   bool                  `json:"requiresProvider"`
	Sizes              []string              `json:"sizes"`
	MimeTypes          []string              `json:"mimeTypes"`
	MaxTitleCharacters int                   `json:"maxTitleCharacters"`
}

func recipeHash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func ProductCardRecipe() ProjectRecipeDescriptor {
	// This canonical definition is the fixed recipe version. Changes require a new compiler/version.
	definition := Row{"id": "product-card", "version": 1, "compiler": ProjectRecipeCompiler, "sizes": []string{"square", "portrait", "landscape"}, "mimeTypes": []string{"image/png", "image/jpeg"}, "fit": "contain", "marginRatio": 0.055, "titleHeightRatio": 0.21, "titleGapRatio": 0.025, "fontSizeRatio": 0.048, "fontFamily": "Microsoft YaHei", "fontWeight": 500, "lineHeight": 1.3, "letterSpacing": 0, "color": "#19372f", "maxTitleCharacters": 120, "background": "#ffffff", "requiresProvider": false}
	return ProjectRecipeDescriptor{ProjectRecipeIdentity{"product-card", 1, recipeHash(definition)}, ProjectRecipeCompiler, "商品图文卡片", false, []string{"square", "portrait", "landscape"}, []string{"image/png", "image/jpeg"}, 120}
}
func ValidProjectRecipeID(id string) bool {
	u, e := uuid.Parse(id)
	return e == nil && u.String() == id && u.Variant() == uuid.RFC4122 && u.Version() >= 1 && u.Version() <= 8
}
func ValidateProjectRecipeRequest(r ProjectRecipeRequest) error {
	if r.SchemaVersion != 1 || r.Recipe != ProductCardRecipe().Recipe {
		return E("recipe_changed", "配方版本不匹配，请重新查看固定配方")
	}
	seen := map[string]bool{}
	for _, id := range []string{r.BranchID, r.AssetID, r.OutputIDs.ArtboardID, r.OutputIDs.BoardItemID, r.OutputIDs.ImageLayerID, r.OutputIDs.TitleLayerID} {
		if !ValidProjectRecipeID(id) || seen[id] {
			return E("invalid_argument", "配方身份必须为互不重复的规范 UUID")
		}
		seen[id] = true
	}
	if r.Size != "square" && r.Size != "portrait" && r.Size != "landscape" {
		return E("invalid_argument", "请选择 1:1、4:5 或 16:9 画板")
	}
	if !utf8.ValidString(r.Title) || utf8.RuneCountInString(r.Title) > 120 || strings.ContainsRune(r.Title, 0) {
		return E("invalid_argument", "标题需为有效文字，最多 120 个字符；留空可稍后填写")
	}
	return nil
}
func CompileProjectRecipe(scope ProjectRecipeScope, r ProjectRecipeRequest, source ProjectRecipeSource) (ProjectRecipePlan, error) {
	var p ProjectRecipePlan
	if e := ValidateProjectRecipeRequest(r); e != nil {
		return p, e
	}
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, scope.BoardID} {
		if !ValidProjectRecipeID(id) {
			return p, E("invalid_argument", "配方作用域身份无效")
		}
	}
	if scope.BranchID != r.BranchID || scope.ProjectRevision < 1 || scope.BranchRevision < 1 {
		return p, E("scope_mismatch", "配方作用域或修订无效")
	}
	if source.AssetID != r.AssetID || len(source.SHA256) != 64 || strings.ToLower(source.SHA256) != source.SHA256 {
		return p, E("recipe_source_changed", "主图身份无效")
	}
	if _, e := hex.DecodeString(source.SHA256); e != nil {
		return p, E("recipe_source_changed", "主图校验值无效")
	}
	if source.Size < 1 || source.Size > 9007199254740991 || source.Width < 1 || source.Height < 1 || source.Width > 30000 || source.Height > 30000 || int64(source.Width)*int64(source.Height) > 32000000 || (source.MimeType != "image/png" && source.MimeType != "image/jpeg") {
		return p, E("invalid_argument", "主图需要已登记的有效 PNG 或 JPEG 图片")
	}
	dw, dh := source.Width, source.Height
	if source.Orientation < 1 || source.Orientation > 8 {
		return p, E("recipe_source_changed", "主图方向未核验")
	}
	if source.Orientation >= 5 {
		dw, dh = dh, dw
	}
	if source.DisplayWidth != dw || source.DisplayHeight != dh {
		return p, E("recipe_source_changed", "主图显示尺寸与方向不符")
	}
	width, height := 1080, 1080
	if r.Size == "portrait" {
		height = 1350
	}
	if r.Size == "landscape" {
		width, height = 1920, 1080
	}
	hasTitle := strings.TrimFunc(r.Title, projectRecipeJSWhitespace) != ""
	margin := math.Round(math.Min(float64(width), float64(height)) * 0.055)
	gap := math.Round(float64(height) * 0.025)
	titleHeight := float64(0)
	if hasTitle {
		titleHeight = math.Round(float64(height) * 0.21)
	}
	imageWidth, imageHeight := float64(width)-margin*2, float64(height)-margin*2-titleHeight
	if hasTitle {
		imageHeight -= gap
	}
	scale := math.Min(imageWidth/float64(source.DisplayWidth), imageHeight/float64(source.DisplayHeight))
	w, h := float64(source.DisplayWidth)*scale, float64(source.DisplayHeight)*scale
	elements := []any{map[string]any{"id": r.OutputIDs.ImageLayerID, "type": "image", "assetId": source.AssetID, "url": "/api/v1/assets/" + source.AssetID + "/file", "x": margin + (imageWidth-w)/2, "y": margin + (imageHeight-h)/2, "width": w, "height": h, "opacity": 1, "rotation": 0}}
	if hasTitle {
		elements = append(elements, map[string]any{"id": r.OutputIDs.TitleLayerID, "type": "text", "text": r.Title, "x": margin, "y": float64(height) - margin - titleHeight, "width": float64(width) - margin*2, "height": titleHeight, "fontSize": math.Round(math.Min(float64(width), float64(height)) * 0.048), "fontFamily": "Microsoft YaHei", "fontWeight": 500, "lineHeight": 1.3, "letterSpacing": 0, "color": "#19372f", "opacity": 1, "rotation": 0})
	}
	design := Row{"width": width, "height": height, "background": "#ffffff", "elements": elements}
	if e := ValidateEntityProperties("design", design); e != nil {
		return p, e
	}
	p = ProjectRecipePlan{Kind: "project-recipe-plan", SchemaVersion: 1, CompilerVersion: ProjectRecipeCompiler, Scope: scope, Request: r, Source: source, Design: design, Output: ProjectRecipeOutput{"image/png", width, height}, DefaultFocus: ProjectRecipeFocus{"board", r.OutputIDs.ArtboardID, r.OutputIDs.BoardItemID}, Diagnostics: []ProjectRecipeDiagnostic{}}
	p.InputDigest = recipeHash(struct {
		Scope   ProjectRecipeScope   `json:"scope"`
		Request ProjectRecipeRequest `json:"request"`
		Source  ProjectRecipeSource  `json:"source"`
	}{scope, r, source})
	p.Digest = recipeHash(p)
	return p, nil
}

// ECMAScript String.trim, including BOM and excluding NEL, matches the local preview.
func projectRecipeJSWhitespace(r rune) bool {
	return r == 0x9 || r == 0xa || r == 0xb || r == 0xc || r == 0xd || r == 0x20 || r == 0xa0 || r == 0x1680 || (r >= 0x2000 && r <= 0x200a) || r == 0x2028 || r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000 || r == 0xfeff
}
