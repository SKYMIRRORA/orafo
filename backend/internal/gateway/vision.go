package gateway

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"strings"
)

// Only asset identity and immutable source facts survive durable JSON. The
// scoped harness loader supplies bytes immediately before the normal dispatch.
type VisionImageV1 struct {
	AssetID     string `json:"assetId"`
	SHA256      string `json:"sha256"`
	MIME        string `json:"mime"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Detail      string `json:"detail"`
	UseRevision int64  `json:"useRevision"`
	Generation  int64  `json:"generation"`
	Data        []byte `json:"-"`
}

const VisionMaxImages = 3
const VisionMaxImageBytes = 4 << 20
const VisionImageTokenEstimate = 1024

func (g *Gateway) VisionAvailable() bool {
	return g != nil && g.Text.Model == "MiniMax-M3" && channelValid(g.Text)
}

func (g *Gateway) visionCapability() Capability {
	c := Capability{ID: "text.image.input", Modality: "text", Model: g.Text.Model, Available: g.VisionAvailable(), Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Controls: []string{"project_image_pixels", "detail_low", "max_3_images", "max_4_mib_each", "max_long_side_1024"}}
	if !c.Available {
		c.Reason = "当前文字通道未启用已实现的 MiniMax-M3 图片输入；素材信息不能代替图片像素。"
	}
	return c
}

func HasVisionImages(messages []Message) bool {
	for _, m := range messages {
		if len(m.Images) > 0 {
			return true
		}
	}
	return false
}

func ValidateVisionImage(im VisionImageV1) error {
	bad := func() error {
		return &Error{"VISION_SOURCE_INVALID", "图片来源、摘要、格式或尺寸不符，未发送图片。", "not_dispatched", false}
	}
	if im.AssetID == "" || len(im.SHA256) != 64 || im.Detail != "low" || (im.MIME != "image/png" && im.MIME != "image/jpeg") || im.Width < 1 || im.Height < 1 || int64(im.Width)*int64(im.Height) > 16000000 || len(im.Data) == 0 || len(im.Data) > VisionMaxImageBytes {
		return bad()
	}
	if fmt.Sprintf("%x", sha256.Sum256(im.Data)) != im.SHA256 {
		return bad()
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(im.Data))
	if e != nil || "image/"+format != im.MIME || cfg.Width != im.Width || cfg.Height != im.Height {
		return bad()
	}
	return nil
}

func (g *Gateway) validateVision(r Request) error {
	if !HasVisionImages(r.Messages) {
		return nil
	}
	if r.Modality != "text" || !g.VisionAvailable() {
		return &Error{"VISION_UNAVAILABLE", "当前模型或执行入口没有图片输入能力，未发送图片。", "not_dispatched", false}
	}
	count := 0
	for _, m := range r.Messages {
		if len(m.Images) > 0 && m.Role != "user" {
			return &Error{"VISION_SOURCE_INVALID", "图片只能作为已核验的用户材料输入。", "not_dispatched", false}
		}
		for _, im := range m.Images {
			count++
			if count > VisionMaxImages {
				return &Error{"VISION_LIMIT_EXCEEDED", "一次最多观察三张图片，请缩小范围。", "not_dispatched", false}
			}
			if e := ValidateVisionImage(im); e != nil {
				return e
			}
		}
	}
	return nil
}

// Tool receipts stay ordinary text. The harness adds a separate user message
// after the complete tool batch; this adapter only encodes that typed input.
func visionWireMessages(messages []Message) []any {
	out := make([]any, 0, len(messages))
	for _, m := range messages {
		if len(m.Images) == 0 {
			out = append(out, m)
			continue
		}
		parts := []any{map[string]any{"type": "text", "text": m.Content}}
		for _, im := range m.Images {
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:" + im.MIME + ";base64," + base64.StdEncoding.EncodeToString(im.Data), "detail": "low", "max_long_side_pixel": 1024}})
		}
		out = append(out, map[string]any{"role": strings.TrimSpace(m.Role), "content": parts})
	}
	return out
}
