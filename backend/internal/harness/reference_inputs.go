package harness

// Authorized reference pinning and binary preparation for the runtime adapter.
// The contract follows MiniMax official schemas checked on 2026-09-16.
import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"reflect"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type ReferenceInputSelection struct {
	BindingID        string `json:"bindingId"`
	ExpectedRevision int64  `json:"expectedRevision"`
}
type FrozenReferenceInput struct {
	BindingID            string `json:"bindingId"`
	BindingRevision      int64  `json:"bindingRevision"`
	Role                 string `json:"role"`
	VersionPolicy        string `json:"versionPolicy"`
	SourceEntityID       string `json:"sourceEntityId"`
	SourceEntityRevision int64  `json:"sourceEntityRevision"`
	TakeID               string `json:"takeId"`
	TakeRevision         int64  `json:"takeRevision"`
	AssetID              string `json:"assetId"`
	SHA256               string `json:"sha256"`
	MIME                 string `json:"mimeType"`
	Size                 int64  `json:"size"`
	Width                int    `json:"width"`
	Height               int    `json:"height"`
	ProviderPath         string `json:"providerPath"`
}

// Binary-derived request fragments are intentionally excluded from JSON. Only
// SourceMap is public; the adapter must not store or log a Data URI in events.
type PreparedReferenceInputs struct {
	Input            *gateway.ReferenceImage `json:"-"`
	SourceMap        []FrozenReferenceInput  `json:"sourceMap"`
	SubjectReference []map[string]string     `json:"-"`
	VideoContent     []map[string]any        `json:"-"`
	Ratio            string                  `json:"ratio,omitempty"`
}

func referenceContract(modality, model string, ref FrozenReferenceInput) error {
	if ref.MIME != "image/png" && ref.MIME != "image/jpeg" {
		return &RuntimeError{"REFERENCE_FORMAT_UNSUPPORTED", "本适配阶段只支持真实PNG/JPEG；未自动转换源图"}
	}
	if ref.Width <= 0 || ref.Height <= 0 || int64(ref.Width)*int64(ref.Height) > 33177600 || ref.Size <= 0 {
		return &RuntimeError{"REFERENCE_IMAGE_INVALID", "参考尺寸或字节数无效"}
	}
	switch modality {
	case "image":
		if model != "image-01" || ref.Role != "identity" {
			return &RuntimeError{"CONTROL_UNSUPPORTED", "image-01仅支持人物identity主体参考，不把商品/风格/构图/负向用途冒充character"}
		}
		if ref.Size >= 10_000_000 {
			return &RuntimeError{"REFERENCE_IMAGE_TOO_LARGE", "人物参考需小于10MB"}
		}
	case "video":
		if ref.Role != "firstFrame" {
			return &RuntimeError{"CONTROL_UNSUPPORTED", "此准备器只实现单张首帧，未实现尾帧或混合参考"}
		}
		switch model {
		case "MiniMax-H3", "MiniMax-H3-Max":
			if ref.Size > 30_000_000 || ref.Width < 256 || ref.Height < 256 || ref.Width > 5760 || ref.Height > 5760 || ref.Width*5 < ref.Height*2 || ref.Width*2 > ref.Height*5 {
				return &RuntimeError{"REFERENCE_IMAGE_LIMIT", "首帧需≤30MB，边长256–5760px，宽高比0.4–2.5"}
			}
		case "wan3.0-video", "wan3.0-video-prime", "doubao-seedance-2-5-260628", "doubao-seedance-2-0-260128":
			if ref.Size > 20_000_000 || ref.Width < 240 || ref.Height < 240 || ref.Width > 8000 || ref.Height > 8000 || ref.Width > ref.Height*8 || ref.Height > ref.Width*8 {
				return &RuntimeError{"REFERENCE_IMAGE_LIMIT", "首帧需≤20MB，边长240–8000px，宽高比不超过8:1"}
			}
		default:
			return &RuntimeError{"CONTROL_UNSUPPORTED", "此准备器只实现已接入视频模型的单张首帧"}
		}
	default:
		return &RuntimeError{"CONTROL_UNSUPPORTED", "当前模态没有已实现的图片参考控制"}
	}
	return nil
}

// PinReferenceInputs resolves existing confirmed bindings from the authoritative
// Brief resolver. Callers cannot supply URLs, arbitrary hashes or image bytes.
// Initial adapter intentionally supports exactly one image, a product limit
// rather than an invented provider-wide limit.
func (r *Repository) PinReferenceInputs(ctx context.Context, scope Scope, selections []ReferenceInputSelection, modality, model string) ([]FrozenReferenceInput, error) {
	return pinReferenceInputsWith(ctx, r.Pool, r.LoadBrief, scope, selections, modality, model)
}

// Only an explicitly paired transaction loader opts into caller-transaction
// pinning. Legacy/custom pool callbacks retain their original behavior.
func (r *Repository) pinReferenceInputsTx(ctx context.Context, tx pgx.Tx, scope Scope, selections []ReferenceInputSelection, modality, model string) ([]FrozenReferenceInput, error) {
	loadTx := r.LoadBriefTx
	if loadTx == nil {
		return r.PinReferenceInputs(ctx, scope, selections, modality, model)
	}
	return pinReferenceInputsWith(ctx, tx, func(c context.Context, s Scope) (domain.BriefInputSnapshot, error) { return loadTx(c, tx, s) }, scope, selections, modality, model)
}

func pinReferenceInputsWith(ctx context.Context, query branchQuery, load BriefLoader, scope Scope, selections []ReferenceInputSelection, modality, model string) ([]FrozenReferenceInput, error) {
	if len(selections) != 1 {
		return nil, &RuntimeError{"REFERENCE_COUNT_UNSUPPORTED", "本次适配只接受一张明确角色的参考图"}
	}
	if load == nil {
		return nil, &RuntimeError{"BRIEF_LOADER_UNAVAILABLE", "参考来源核对不可用"}
	}
	if e := validateBranch(ctx, query, scope, false); e != nil {
		return nil, e
	}
	brief, e := load(ctx, scope)
	if e != nil {
		return nil, e
	}
	if !brief.Ready {
		return nil, &RuntimeError{"BRIEF_INPUT_REQUIRED", "需求仍有必需缺项，不派发参考制作"}
	}
	choice := selections[0]
	if _, e = uuid.Parse(choice.BindingID); e != nil || choice.ExpectedRevision < 1 {
		return nil, &RuntimeError{"REFERENCE_BINDING_INVALID", "选择已确认参考及其核对版本"}
	}
	var selected domain.Row
	for _, row := range brief.References {
		if domain.String(row, "bindingId") == choice.BindingID {
			selected = row
			break
		}
	}
	if selected == nil {
		return nil, &RuntimeError{"REFERENCE_UNAVAILABLE", "参考不属于已授权且已确认的冻结作用域"}
	}
	if int64(domain.Number(selected, "revision")) != choice.ExpectedRevision {
		return nil, &RuntimeError{"REFERENCE_REVISION_CONFLICT", "参考用途或来源已变化，保留草稿并重新核对"}
	}
	var spec domain.ReferenceSpec
	json.Unmarshal(marshal(selected["spec"]), &spec)
	if spec.Status != "confirmed" || spec.Polarity != "include" || spec.Range.Kind != "whole" {
		return nil, &RuntimeError{"CONTROL_UNSUPPORTED", "当前人物/首帧适配只接受已确认整体正向引用，不忽略排除或局部约束"}
	}
	var source domain.Row
	json.Unmarshal(marshal(selected["source"]), &source)
	var asset domain.Row
	json.Unmarshal(marshal(source["asset"]), &asset)
	out := FrozenReferenceInput{BindingID: choice.BindingID, BindingRevision: choice.ExpectedRevision, Role: spec.Role, VersionPolicy: spec.VersionPolicy, SourceEntityID: spec.SourceEntityID, SourceEntityRevision: int64(domain.Number(source, "entityRevision")), TakeID: domain.String(source, "takeId"), TakeRevision: int64(domain.Number(source, "takeRevision")), AssetID: domain.String(asset, "id"), SHA256: domain.String(asset, "sha256"), MIME: domain.String(asset, "mimeType"), Size: int64(domain.Number(asset, "size")), Width: int(domain.Number(asset, "width")), Height: int(domain.Number(asset, "height"))}
	// Confirm actual scope/ownership even for a fixed historical source snapshot.
	var actualHash, mime, entityType string
	var size int64
	var width, height int
	e = query.QueryRow(ctx, `SELECT a.sha256,a.mime_type,a.size,a.width,a.height,e.type FROM assets a JOIN takes t ON t.asset_id=a.id JOIN creative_entities e ON e.id=t.entity_id WHERE a.id::text=$1 AND t.id::text=$2 AND e.id::text=$3 AND a.workspace_id::text=$4 AND a.project_id::text=$5 AND e.branch_id::text=$6`, out.AssetID, out.TakeID, out.SourceEntityID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actualHash, &mime, &size, &width, &height, &entityType)
	if e != nil {
		return nil, &RuntimeError{"REFERENCE_UNAVAILABLE", "原件、Take或源对象不在当前可访问方案中"}
	}
	if out.SHA256 != actualHash || out.MIME != mime || out.Width != width || out.Height != height || out.Size != size {
		return nil, &RuntimeError{"REFERENCE_SOURCE_CHANGED", "来源元数据与不可变素材不匹配"}
	}
	if modality == "image" && entityType != "character" {
		return nil, &RuntimeError{"REFERENCE_SUBJECT_UNSUPPORTED", "人物主体参考需绑定人物对象，商品或通用图片不能标作已支持的人物控制"}
	}
	if e = referenceContract(modality, model, out); e != nil {
		return nil, e
	}
	out.ProviderPath = "subject_reference[0].image_file"
	if modality == "video" {
		out.ProviderPath = "content[1].image_url.url"
		if model == "wan3.0-video" || model == "wan3.0-video-prime" {
			out.ProviderPath = "input.media[0].url"
		}
	}
	return []FrozenReferenceInput{out}, nil
}
func (a *Activities) PreparePinnedReferenceInputs(ctx context.Context, run Run, pinned []FrozenReferenceInput, model string) (PreparedReferenceInputs, error) {
	if e := a.guard(ctx, run); e != nil {
		return PreparedReferenceInputs{}, e
	}
	if a.LoadAsset == nil {
		return PreparedReferenceInputs{}, &RuntimeError{"REFERENCE_RESOLVER_UNAVAILABLE", "授权素材读取不可用"}
	}
	if run.StoryMethodMedia != nil {
		return a.prepareStoryMethodReference(ctx, run, pinned, model)
	}
	if run.FilmSelection != nil {
		return a.prepareFilmReference(ctx, run, pinned, model)
	}
	if run.CharacterMethodMedia != nil {
		return a.prepareCharacterMethodReference(ctx, run, pinned, model)
	}
	choices := make([]ReferenceInputSelection, len(pinned))
	for i, ref := range pinned {
		choices[i] = ReferenceInputSelection{ref.BindingID, ref.BindingRevision}
	}
	current, e := a.Repo.PinReferenceInputs(ctx, run.Scope, choices, run.Modality, model)
	if e != nil {
		return PreparedReferenceInputs{}, e
	}
	if !reflect.DeepEqual(current, pinned) {
		return PreparedReferenceInputs{}, &RuntimeError{"REFERENCE_SOURCE_CHANGED", "原件或采用版本已变化，未重新解释已经冻结的参考"}
	}
	data, e := a.LoadAsset(ctx, run.Scope, pinned[0].AssetID)
	if e != nil {
		return PreparedReferenceInputs{}, e
	}
	return BuildReferenceFragments(run.Modality, model, pinned, data)
}
func BuildReferenceFragments(modality, model string, pinned []FrozenReferenceInput, data []byte) (PreparedReferenceInputs, error) {
	if len(pinned) != 1 {
		return PreparedReferenceInputs{}, &RuntimeError{"REFERENCE_COUNT_UNSUPPORTED", "准备器只接受一张冻结的参考图"}
	}
	ref := pinned[0]
	if e := referenceContract(modality, model, ref); e != nil {
		return PreparedReferenceInputs{}, e
	}
	if int64(len(data)) != ref.Size || imageHash(data) != ref.SHA256 {
		return PreparedReferenceInputs{}, &RuntimeError{"REFERENCE_SOURCE_CORRUPT", "读取字节与冻结原件不匹配"}
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || cfg.Width != ref.Width || cfg.Height != ref.Height || "image/"+format != ref.MIME {
		return PreparedReferenceInputs{}, &RuntimeError{"REFERENCE_SOURCE_CORRUPT", "真实图像格式或尺寸与冻结元数据不匹配"}
	}
	decoded, _, e := image.Decode(bytes.NewReader(data))
	if e != nil || decoded.Bounds().Dx() != ref.Width || decoded.Bounds().Dy() != ref.Height {
		return PreparedReferenceInputs{}, &RuntimeError{"REFERENCE_SOURCE_CORRUPT", "图像无法完整解码"}
	}
	if ref.MIME == "image/jpeg" {
		if e := validateReferenceJPEGOrientation(data); e != nil {
			return PreparedReferenceInputs{}, e
		}
	}
	uri := fmt.Sprintf("data:%s;base64,%s", strings.ToLower(ref.MIME), base64.StdEncoding.EncodeToString(data))
	out := PreparedReferenceInputs{SourceMap: append([]FrozenReferenceInput{}, pinned...), Input: &gateway.ReferenceImage{Role: ref.Role, MIME: ref.MIME, Data: append([]byte{}, data...)}}
	if modality == "image" {
		out.SubjectReference = []map[string]string{{"type": "character", "image_file": uri}}
	} else {
		out.VideoContent = []map[string]any{{"type": "image_url", "role": "first_frame", "image_url": map[string]string{"url": uri}}}
		out.Ratio = "adaptive"
	}
	return out, nil
}
