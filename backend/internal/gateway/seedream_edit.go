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
	"reflect"
	"strings"
	"unicode/utf8"
)

const SeedreamEditProtocol = "seedream-5-pro"
const SeedreamEditModel = "doubao-seedream-5-0-pro-260628"
const SeedreamEditAdapter = "seedream-5-pro-json-v1"

type ImageEditProviderPlanV1 struct {
	SchemaVersion       int    `json:"schemaVersion"`
	Adapter             string `json:"adapter"`
	Model               string `json:"model"`
	ConfigurationDigest string `json:"configurationDigest"`
	Preservation        string `json:"preservation"`
}
type ImageEditBoundsV1 struct {
	Left   int `json:"left"`
	Top    int `json:"top"`
	Right  int `json:"right"`
	Bottom int `json:"bottom"`
}

func (p *ImageEditProviderPlanV1) Valid() bool {
	if p == nil {
		return true
	}
	if p.SchemaVersion != 1 || p.Adapter != SeedreamEditAdapter || p.Model != SeedreamEditModel || p.Preservation != "local-mask-composite-v1" || len(p.ConfigurationDigest) != 64 {
		return false
	}
	for _, c := range p.ConfigurationDigest {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func (g *Gateway) dedicatedImageEdit() bool {
	return g.ImageEditProtocol != "" || g.ImageEditModel != "" || g.ImageEditAPIKey != ""
}
func (g *Gateway) DedicatedImageEdit() bool { return g.dedicatedImageEdit() }
func (g *Gateway) ImageEditConfiguration() (*ImageEditProviderPlanV1, error) {
	if !g.dedicatedImageEdit() {
		return nil, nil
	}
	if g.ImageEditProtocol != SeedreamEditProtocol || g.ImageEditModel != SeedreamEditModel || !channelValid(g.imageEditChannel()) {
		return nil, imageError("IMAGE_EDIT_CONFIGURATION_INVALID", "独立编辑通道需完整配置 Seedream 5.0 Pro 固定模型、协议、地址和密钥；未使用普通图像通道代替。")
	}
	c := &Gateway{Image: g.imageEditChannel(), ImageProtocol: SeedreamEditAdapter, ImageResponseFormat: "b64_json"}
	_, digest, e := c.MethodConfiguration("image.generate")
	if e != nil {
		return nil, e
	}
	digest = fmt.Sprintf("%x", sha256.Sum256([]byte(digest+"\x00"+ImageEditRecipe+"\x00local-mask-composite-v1")))
	return &ImageEditProviderPlanV1{1, SeedreamEditAdapter, SeedreamEditModel, digest, "local-mask-composite-v1"}, nil
}
func (g *Gateway) describeDedicatedEdit(cap *Capability) {
	if !g.dedicatedImageEdit() {
		return
	}
	p, e := g.ImageEditConfiguration()
	cap.Available = e == nil
	cap.Controls = append(cap.Controls, "local_mask_composite")
	cap.Parameters = map[string]Parameter{"totalPixels": {Type: "integer", Required: true, Minimum: 921600, Maximum: 4624220}, "outputs": {Type: "integer", Required: true, Minimum: 1, Maximum: 1}}
	cap.Reason = "模型参考原图生成；严格保护由本地蒙版合成并逐像素核验。供应商不原生接收蒙版。"
	if e != nil {
		cap.Reason = e.Error()
	} else {
		cap.Model = p.Model
	}
}
func editBytesHash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// Coordinates only guide the model. The exact non-rectangular original mask is
// enforced later by CompositeProtected; this rectangle is never its substitute.
func providerEditBounds(in *ImageEditInput) (*ImageEditBoundsV1, error) {
	mask, _, e := image.Decode(bytes.NewReader(in.ProviderMaskPNG))
	if e != nil || mask.Bounds().Dx() != in.Width || mask.Bounds().Dy() != in.Height {
		return nil, imageError("IMAGE_EDIT_INPUT_INVALID", "原蒙版无法完整核对。")
	}
	b := &ImageEditBoundsV1{Left: in.Width, Top: in.Height}
	for y := 0; y < in.Height; y++ {
		for x := 0; x < in.Width; x++ {
			_, _, _, a := mask.At(x, y).RGBA()
			if a < 65535 {
				if x < b.Left {
					b.Left = x
				}
				if y < b.Top {
					b.Top = y
				}
				if x+1 > b.Right {
					b.Right = x + 1
				}
				if y+1 > b.Bottom {
					b.Bottom = y + 1
				}
			}
		}
	}
	if b.Right <= b.Left || b.Bottom <= b.Top {
		return nil, imageError("IMAGE_EDIT_INPUT_INVALID", "原蒙版没有明确可编辑区域。")
	}
	return b, nil
}
func (g *Gateway) BindImageEditProvider(in *ImageEditInput) error {
	p, e := g.ImageEditConfiguration()
	if e != nil {
		return e
	}
	if p == nil {
		return nil
	}
	in.ProviderPlan = p
	in.SubmittedSourceSHA256 = editBytesHash(in.SourcePNG)
	in.EditableBounds, e = providerEditBounds(in)
	return e
}
func (g *Gateway) validateDedicatedEdit(r Request) error {
	p, e := g.ImageEditConfiguration()
	if e != nil {
		return e
	}
	if p == nil {
		if r.ImageEdit.ProviderPlan != nil {
			return imageError("IMAGE_EDIT_CONFIGURATION_CHANGED", "原编辑通道已变化，请核对原任务；未改用其他供应商。")
		}
		return nil
	}
	in := r.ImageEdit
	if r.Size != fmt.Sprintf("%dx%d", in.Width, in.Height) || r.Modality != "image" || r.Count != 1 || len(r.Tools) > 0 || r.Reference != nil || r.Speech != nil || r.Video != nil || !reflect.DeepEqual(in.ProviderPlan, p) || in.SubmittedSourceSHA256 != editBytesHash(in.SourcePNG) {
		return imageError("IMAGE_EDIT_INPUT_INVALID", "编辑请求必须保持固定通道、完整原图和单个输出。")
	}
	pixels := int64(in.Width) * int64(in.Height)
	if in.Width <= 14 || in.Height <= 14 || pixels < 921600 || pixels > 4624220 || int64(in.Width) > 16*int64(in.Height) || int64(in.Height) > 16*int64(in.Width) || len(in.SourcePNG) == 0 || len(in.SourcePNG) > 30_000_000 {
		return imageError("IMAGE_EDIT_SIZE_UNSUPPORTED", "Seedream Pro要求原图总像素921600至4624220且宽高比1:16至16:1；不会放大或缩小原件绕过限制。")
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(in.SourcePNG))
	if e != nil || format != "png" || cfg.Width != in.Width || cfg.Height != in.Height {
		return imageError("IMAGE_EDIT_INPUT_INVALID", "实际提交PNG尺寸与固定原图不一致。")
	}
	if _, _, e = image.Decode(bytes.NewReader(in.SourcePNG)); e != nil {
		return imageError("IMAGE_EDIT_INPUT_INVALID", "实际提交PNG无法完整解码。")
	}
	b, e := providerEditBounds(in)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(b, in.EditableBounds) {
		return imageError("IMAGE_EDIT_INPUT_INVALID", "蒙版提示范围与实际像素不一致。")
	}
	if strings.TrimSpace(imagePrompt(r)) == "" || !utf8.ValidString(imagePrompt(r)) || utf8.RuneCountInString(imagePrompt(r)) > 12000 {
		return imageError("IMAGE_EDIT_PROMPT_INVALID", "请使用完整有效且不超过12000字的编辑说明，未截断原文。")
	}
	return nil
}
func seedreamEditPrompt(r Request) string {
	b := r.ImageEdit.EditableBounds
	return imagePrompt(r) + fmt.Sprintf("\n\n编辑位置提示：原图为%d×%d像素，以左上角为原点；可编辑区域位于左%d、上%d、右%d、下%d的像素包围矩形内，右/下边界不含。只按本次编辑说明修改相关内容；不要改变整幅构图、尺寸或其他主体。", r.ImageEdit.Width, r.ImageEdit.Height, b.Left, b.Top, b.Right, b.Bottom)
}
func (g *Gateway) generateSeedreamEdit(ctx context.Context, r Request) (Result, error) {
	// Validate is repeated at Generate before entering this private adapter.
	body := map[string]any{"model": SeedreamEditModel, "prompt": seedreamEditPrompt(r), "image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(r.ImageEdit.SourcePNG), "size": fmt.Sprintf("%dx%d", r.ImageEdit.Width, r.ImageEdit.Height), "output_format": "png", "response_format": "b64_json", "watermark": false}
	raw, e := json.Marshal(body)
	if e != nil {
		return Result{}, e
	}
	c := g.imageEditChannel()
	q, e := http.NewRequestWithContext(ctx, "POST", c.Endpoint, bytes.NewReader(raw))
	if e != nil {
		return Result{}, imageError("REQUEST_INVALID", "独立编辑地址无效。")
	}
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Authorization", "Bearer "+c.APIKey)
	q.Header.Set("X-Client-Request-Id", r.OperationID)
	local := *g
	cl, e := g.requestClient("image")
	if e != nil {
		return Result{}, e
	}
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("image edit redirects disabled") }
	local.Client = cl
	return local.send(ctx, r, q)
}
func decodeSeedreamEditResponse(raw []byte, result Result, r Request) (Result, error) {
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
		return bad("OUTPUT_INVALID", "编辑响应无法核对；未自动重发。")
	}
	usage := map[string]any{}
	if v.Usage != nil {
		for key, n := range map[string]*int{"generatedImages": v.Usage.GeneratedImages, "inputImages": v.Usage.InputImages, "outputTokens": v.Usage.OutputTokens, "totalTokens": v.Usage.TotalTokens} {
			if n != nil {
				if *n < 0 {
					return bad("OUTPUT_INVALID", "编辑服务用量字段无效；原操作未重发。")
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
		return bad("OUTPUT_MODEL_MISMATCH", "编辑响应模型与固定快照不一致。")
	}
	if len(v.Error) > 0 && string(v.Error) != "null" || len(v.Data) != 1 {
		return bad("OUTPUT_INVALID", "编辑服务未返回约定的单张图片。")
	}
	d := v.Data[0]
	if len(d.Error) > 0 && string(d.Error) != "null" || d.B64 == "" || d.URL != "" {
		return bad("OUTPUT_URL_UNSUPPORTED", "只接受单张base64原图，未下载URL或自动重发。")
	}
	b, e := base64.StdEncoding.DecodeString(d.B64)
	if e != nil || len(b) > 48<<20 {
		return bad("OUTPUT_DECODE_FAILED", "编辑服务原图编码无效。")
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || format != "png" || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 16777216 {
		return bad("OUTPUT_DECODE_FAILED", "编辑返回须为可完整核对的PNG。")
	}
	if _, _, e = image.Decode(bytes.NewReader(b)); e != nil {
		return bad("OUTPUT_DECODE_FAILED", "编辑返回PNG无法完整解码。")
	}
	result.Artifacts = []Artifact{{MIME: "image/png", Data: b, Name: "provider-edit-" + r.OperationID + ".png", Provenance: map[string]any{"providerAdapter": SeedreamEditAdapter, "providerModel": SeedreamEditModel, "providerPlan": r.ImageEdit.ProviderPlan, "providerUsage": usage, "providerMaskSupported": false, "providerRawSHA256": editBytesHash(b), "providerRawBytes": len(b), "submittedSourceSHA256": r.ImageEdit.SubmittedSourceSHA256, "editableBounds": r.ImageEdit.EditableBounds, "decodedWidth": cfg.Width, "decodedHeight": cfg.Height}}}
	result.Outcome = "confirmed_succeeded"
	if result.UsageCertainty == "unreported" || result.UsageCertainty == "" {
		result.UsageCertainty = "image_count_known_price_unknown"
	}
	return result, nil
}
