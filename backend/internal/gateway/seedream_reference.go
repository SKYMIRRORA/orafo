package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/http"
	"orafo/internal/assets"
	"reflect"
	"strings"
	"unicode/utf8"
)

const SeedreamReferenceAdapter = "seedream-5-pro-reference-json-v1"
const SeedreamReferenceCapability = "image.multireference"

// Separate from the pixel-preserving edit plan: these are semantic references,
// not a mask, an identity guarantee or permission to adopt a generated result.
type ImageReferenceProviderPlanV1 struct {
	SchemaVersion       int    `json:"schemaVersion"`
	Adapter             string `json:"adapter"`
	Model               string `json:"model"`
	ConfigurationDigest string `json:"configurationDigest"`
	MaxReferences       int    `json:"maxReferences"`
	Outputs             int    `json:"outputs"`
}
type ImageReferenceBytesV1 struct {
	Index       int    `json:"index"`
	Role        string `json:"role"`
	SHA256      string `json:"sha256"`
	MIME        string `json:"mimeType"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Orientation int    `json:"orientation"`
	Data        []byte `json:"-"`
}
type ImageReferenceInputV1 struct {
	Images []ImageReferenceBytesV1 `json:"images"`
}

func (p *ImageReferenceProviderPlanV1) Valid() bool {
	if p == nil || p.SchemaVersion != 1 || p.Adapter != SeedreamReferenceAdapter || p.Model != SeedreamEditModel || p.MaxReferences != 3 || p.Outputs != 1 || len(p.ConfigurationDigest) != 64 {
		return false
	}
	for _, c := range p.ConfigurationDigest {
		if !(c >= 'a' && c <= 'f' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
func (g *Gateway) ImageReferenceConfiguration() (*ImageReferenceProviderPlanV1, error) {
	if !g.dedicatedImageEdit() || g.ImageEditProtocol != SeedreamEditProtocol || g.ImageEditModel != SeedreamEditModel || !channelValid(g.imageEditChannel()) {
		return nil, imageError("IMAGE_REFERENCE_CONFIGURATION_INVALID", "多主体参考需已配置的 Seedream 5.0 Pro 固定通道；未使用普通图像通道代替。")
	}
	local := &Gateway{Image: g.imageEditChannel(), ImageProtocol: SeedreamReferenceAdapter, ImageResponseFormat: "b64_json"}
	_, digest, e := local.MethodConfiguration("image.generate")
	if e != nil {
		return nil, e
	}
	digest = fmt.Sprintf("%x", sha256.Sum256([]byte(digest+"\x00semantic-reference-set-v1\x00max3\x00single-png-original-bytes")))
	return &ImageReferenceProviderPlanV1{1, SeedreamReferenceAdapter, SeedreamEditModel, digest, 3, 1}, nil
}

// SeedreamReferenceSizeAllowed is the output list for reference generation.
// The original three reviewed sizes stay, and the seven project ratios are added.
func SeedreamReferenceSizeAllowed(size string) bool {
	for _, item := range seedreamReferenceSizes() {
		if item == size {
			return true
		}
	}
	return false
}
func seedreamReferenceSizes() []string {
	return []string{"1024x1024", "1536x1024", "1024x1536", "1536x864", "864x1536", "1152x864", "864x1152", "1024x1280", "1536x656"}
}
func (g *Gateway) imageReferenceCapability() Capability {
	c := Capability{ID: SeedreamReferenceCapability, Modality: "image", Model: SeedreamEditModel, MaxOutputs: 1, Verification: "implemented_adapter_not_quality_verified", Cancellation: "best_effort", Controls: []string{"identity", "scene", "object"}, Parameters: map[string]Parameter{"referenceImages": {Type: "integer", Minimum: 0, Maximum: 3}, "size": {Type: "enum", Required: true, Options: seedreamReferenceSizes()}}, Reason: "按固定顺序消费0至3份原图；一致性和画面质量仍须人工核对，不提供蒙版或像素保护。"}
	_, e := g.ImageReferenceConfiguration()
	c.Available = e == nil
	if e != nil {
		c.Reason = e.Error()
	}
	return c
}
func ValidateImageReferenceBytes(in *ImageReferenceInputV1) error {
	if in == nil || in.Images == nil || len(in.Images) > 3 {
		return imageError("IMAGE_REFERENCE_INPUT_INVALID", "参考集合必须明确包含0至3份原图。")
	}
	total := 0
	for i, v := range in.Images {
		if v.Index != i+1 || (v.Role != "identity" && v.Role != "scene" && v.Role != "object") || (v.MIME != "image/png" && v.MIME != "image/jpeg") || len(v.Data) == 0 || len(v.Data) > 10_000_000 || editBytesHash(v.Data) != v.SHA256 || v.Orientation != 1 {
			return imageError("IMAGE_REFERENCE_INPUT_INVALID", "参考顺序、用途或原件字节无法核对；未删去参考或修改图片。")
		}
		total += len(v.Data)
		if total > 30_000_000 {
			return imageError("IMAGE_REFERENCE_INPUT_INVALID", "本次参考原图总字节超过3000万。")
		}
		cfg, format, e := image.DecodeConfig(bytes.NewReader(v.Data))
		if e != nil || "image/"+format != v.MIME || cfg.Width != v.Width || cfg.Height != v.Height || cfg.Width <= 14 || cfg.Height <= 14 || int64(cfg.Width)*int64(cfg.Height) > 36_000_000 {
			return imageError("IMAGE_REFERENCE_INPUT_INVALID", "原图格式、尺寸或像素预算无法核对。")
		}
		orientation, e := assets.ImageOrientation(bytes.NewReader(v.Data), format)
		if e != nil || orientation != 1 {
			return imageError("IMAGE_REFERENCE_ORIENTATION_UNSUPPORTED", "本版本只消费显示方向为1的原图；请明确选择已摆正的原件，不会偷偷重编码。")
		}
		if _, _, e = image.Decode(bytes.NewReader(v.Data)); e != nil {
			return imageError("IMAGE_REFERENCE_INPUT_INVALID", "原图无法完整解码。")
		}
	}
	return nil
}
func (g *Gateway) validateSeedreamReference(r Request) error {
	p, e := g.ImageReferenceConfiguration()
	if e != nil {
		return e
	}
	if !r.ImageReferencePlan.Valid() || !reflect.DeepEqual(r.ImageReferencePlan, p) {
		return imageError("IMAGE_REFERENCE_CONFIGURATION_CHANGED", "原参考服务配置已变化；请保留原任务核对，未切换模型。")
	}
	if r.Modality != "image" || r.Count != 1 || r.ImageEdit != nil || r.Reference != nil || r.Speech != nil || r.Video != nil || len(r.Tools) != 0 || r.MaxOutputTokens < 1 || r.MaxOutputTokens > 16384 {
		return imageError("IMAGE_REFERENCE_INPUT_INVALID", "本次参考只授权一张图片，不能混用编辑、声音、视频或工具。")
	}
	if !SeedreamReferenceSizeAllowed(r.Size) {
		return imageError("IMAGE_REFERENCE_SIZE_UNSUPPORTED", "参考图出图只接受已经核对的画幅，不放大缩小原参考。")
	}
	if len(r.Messages) == 0 || !utf8.ValidString(imagePrompt(r)) || strings.TrimSpace(imagePrompt(r)) == "" || utf8.RuneCountInString(imagePrompt(r)) > 12000 {
		return imageError("IMAGE_REFERENCE_PROMPT_INVALID", "画面说明需完整有效且不超过12000字；未截断作者原文。")
	}
	for _, m := range r.Messages {
		if m.Role != "user" || len(m.ToolCalls) != 0 || m.ToolCallID != "" || len(m.ReasoningDetails) != 0 {
			return imageError("IMAGE_REFERENCE_INPUT_INVALID", "本次请求仅接收已核对的画面材料。")
		}
	}
	return ValidateImageReferenceBytes(r.ImageReferences)
}
func (g *Gateway) generateSeedreamReference(ctx context.Context, r Request) (Result, error) {
	body := map[string]any{"model": SeedreamEditModel, "prompt": imagePrompt(r), "size": r.Size, "output_format": "png", "response_format": "b64_json", "watermark": false}
	if len(r.ImageReferences.Images) > 0 {
		images := make([]string, len(r.ImageReferences.Images))
		for i, v := range r.ImageReferences.Images {
			images[i] = "data:" + v.MIME + ";base64," + base64.StdEncoding.EncodeToString(v.Data)
		}
		body["image"] = images
	}
	raw, e := json.Marshal(body)
	if e != nil {
		return Result{}, e
	}
	c := g.imageEditChannel()
	q, e := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(raw))
	if e != nil {
		return Result{}, imageError("REQUEST_INVALID", "参考图像服务地址无法核对。")
	}
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Authorization", "Bearer "+c.APIKey)
	q.Header.Set("X-Client-Request-Id", r.OperationID)
	local := *g
	client, e := g.requestClient("image")
	if e != nil {
		return Result{}, e
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("image reference redirects disabled") }
	local.Client = client
	return local.send(ctx, r, q)
}
func decodeSeedreamReferenceResponse(raw []byte, result Result, r Request) (Result, error) {
	result.Outcome = "confirmed_failed"
	var v struct {
		Model string `json:"model"`
		Data  []struct {
			B64   string          `json:"b64_json"`
			URL   string          `json:"url"`
			Error json.RawMessage `json:"error"`
		} `json:"data"`
		Error json.RawMessage `json:"error"`
		Usage *struct {
			GeneratedImages *int `json:"generated_images"`
			InputImages     *int `json:"input_images"`
			OutputTokens    *int `json:"output_tokens"`
			TotalTokens     *int `json:"total_tokens"`
		} `json:"usage"`
	}
	bad := func(code, msg string) (Result, error) {
		return result, &Error{Code: code, Message: msg, Certainty: "confirmed_failed"}
	}
	if json.Unmarshal(raw, &v) != nil {
		return bad("OUTPUT_INVALID", "参考生成响应无法核对；原操作未自动重发。")
	}
	usage := map[string]any{}
	if v.Usage != nil {
		for key, n := range map[string]*int{"generatedImages": v.Usage.GeneratedImages, "inputImages": v.Usage.InputImages, "outputTokens": v.Usage.OutputTokens, "totalTokens": v.Usage.TotalTokens} {
			if n != nil {
				if *n < 0 {
					return bad("OUTPUT_INVALID", "原服务用量字段无效。")
				}
				usage[key] = *n
			}
		}
		if v.Usage.OutputTokens != nil {
			result.OutputTokens = *v.Usage.OutputTokens
			result.UsageCertainty = "reported_image_tokens_price_unknown"
		}
	}
	if v.Model != "" && v.Model != SeedreamEditModel {
		return bad("OUTPUT_MODEL_MISMATCH", "返回模型与本次固定快照不同。")
	}
	if len(v.Error) > 0 && string(v.Error) != "null" || len(v.Data) != 1 {
		return bad("OUTPUT_INVALID", "原服务未返回约定的单张图片。")
	}
	d := v.Data[0]
	if d.B64 == "" || d.URL != "" || len(d.Error) > 0 && string(d.Error) != "null" {
		return bad("OUTPUT_URL_UNSUPPORTED", "只接受单张base64原图，不另行下载URL。")
	}
	b, e := base64.StdEncoding.DecodeString(d.B64)
	if e != nil || len(b) > 30_000_000 {
		return bad("OUTPUT_DECODE_FAILED", "返回图片字节无法核对。")
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || format != "png" || fmt.Sprintf("%dx%d", cfg.Width, cfg.Height) != r.Size {
		return bad("OUTPUT_SIZE_MISMATCH", "实际PNG尺寸与本次固定输出不一致；未缩放或截取。")
	}
	orientation, oe := assets.ImageOrientation(bytes.NewReader(b), format)
	if oe != nil || orientation != 1 {
		return bad("OUTPUT_ORIENTATION_UNSUPPORTED", "返回PNG显示方向无法核对；未重编码。")
	}
	if _, _, e = image.Decode(bytes.NewReader(b)); e != nil {
		return bad("OUTPUT_DECODE_FAILED", "返回PNG无法完整解码。")
	}
	refs := make([]map[string]any, len(r.ImageReferences.Images))
	for i, x := range r.ImageReferences.Images {
		refs[i] = map[string]any{"index": x.Index, "role": x.Role, "sha256": x.SHA256, "mimeType": x.MIME, "bytes": len(x.Data), "width": x.Width, "height": x.Height, "orientation": x.Orientation}
	}
	provenance := map[string]any{"providerAdapter": SeedreamReferenceAdapter, "providerModel": SeedreamEditModel, "providerPlan": r.ImageReferencePlan, "providerUsage": usage, "providerRawSHA256": editBytesHash(b), "providerRawBytes": len(b), "submittedReferences": refs, "localComposite": false, "adoption": "candidate_only", "quality": "requires_human_review", "prompt": imagePrompt(r), "size": r.Size, "runId": r.RunID}
	if r.ReferenceAssetIDs != nil {
		provenance["referenceAssetIds"] = append([]string(nil), r.ReferenceAssetIDs...)
	}
	result.Artifacts = []Artifact{{MIME: "image/png", Data: b, Name: "reference-" + r.OperationID + ".png", Provenance: provenance}}
	result.Outcome = "confirmed_succeeded"
	if result.UsageCertainty == "" || result.UsageCertainty == "unreported" {
		result.UsageCertainty = "image_count_known_price_unknown"
	}
	return result, nil
}
