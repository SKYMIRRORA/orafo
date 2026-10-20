package gateway

import (
	"bytes"
	"encoding/base64"
	"image"
	"unicode/utf8"
)

// ReferenceImage is populated exclusively by the authorized server-side asset
// resolver. It is never accepted as part of an HTTP Run DTO or serialized.
type ReferenceImage struct {
	Role, MIME string
	Data       []byte
}

func (g *Gateway) ReferenceConfiguration(modality string) (string, string, error) {
	c := g.Image
	if modality == "video" {
		c = g.Video
	}
	if modality != "image" && modality != "video" || !channelValid(c) || modality == "image" && (g.ImageProtocol != "minimax" || c.Model != "image-01") || modality == "video" && !videoReferenceModel(g.VideoProtocol, c.Model) {
		return "", "", &Error{"CONTROL_UNSUPPORTED", "This provider/model has no implemented reference input adapter.", "not_dispatched", false}
	}
	return c.Model, channelFingerprint(c), nil
}
func (g *Gateway) referenceCapabilities() []Capability {
	result := []Capability{}
	for _, modality := range []string{"image", "video"} {
		model, _, err := g.ReferenceConfiguration(modality)
		cap := Capability{ID: "image.reference", Modality: modality, Model: model, Available: err == nil, Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_only_remote_outcome_may_be_unknown", Controls: []string{"prompt", "identity", "whole", "positive", "size"}, Parameters: map[string]Parameter{"prompt": {Type: "string", Required: true, MaxLength: 1500}, "size": {Type: "enum", Required: true, Options: []string{"1024x1024", "1536x1024", "1024x1536"}, Default: "1024x1024"}}}
		if modality == "video" {
			cap.ID = "video.first_frame"
			cap.Controls = []string{"prompt", "firstFrame", "whole", "positive", "durationSeconds", "resolution", "adaptive"}
			for _, m := range g.mediaCapabilities() {
				if m.Modality == "video" {
					cap.Parameters = m.Parameters
				}
			}
			if limits, ok := videoLimits(g.VideoProtocol, g.Video.Model, g.VideoDraft); ok && limits.firstFrame == "adaptive" {
				cap.Parameters["ratio"] = Parameter{Type: "enum", Required: true, Options: []string{"adaptive"}, Default: "adaptive"}
			}
			cap.Parameters["prompt"] = Parameter{Type: "string", Required: true, MaxLength: 7000}
		}
		if err != nil {
			cap.Reason = "当前模型未配置或不支持此引用用途。"
		}
		result = append(result, cap)
	}
	return result
}
func (g *Gateway) validateReference(r Request) error {
	if r.Reference == nil {
		return nil
	}
	bad := func(message string) error { return &Error{"CONTROL_UNSUPPORTED", message, "not_dispatched", false} }
	if _, _, err := g.ReferenceConfiguration(r.Modality); err != nil {
		return err
	}
	ref := r.Reference
	if r.ImageEdit != nil || len(r.Tools) > 0 || r.Speech != nil || r.Count != 1 {
		return bad("Reference inputs cannot be mixed with unsupported editing or tool controls.")
	}
	if ref.MIME != "image/png" && ref.MIME != "image/jpeg" {
		return bad("The implemented reference adapter supports PNG/JPEG originals only.")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(ref.Data))
	if err != nil || "image/"+format != ref.MIME {
		return bad("Reference bytes must match their actual image MIME.")
	}
	if r.Modality == "image" {
		if ref.Role != "identity" || len(ref.Data) >= 10_000_000 {
			return bad("image-01 accepts one character identity reference under 10MB.")
		}
	} else {
		limits, ok := videoLimits(g.VideoProtocol, g.Video.Model, g.VideoDraft)
		if ref.Role != "firstFrame" || r.Video == nil || !ok || utf8.RuneCountInString(mediaPrompt(r)) > 7000 {
			return bad("First-frame video requires a supported model and at most 7000 prompt characters.")
		}
		if limits.firstFrame == "adaptive" && r.Video.Ratio != "adaptive" || limits.firstFrame == "required" && (r.Video.Ratio == "adaptive" || !contains(limits.ratios, r.Video.Ratio)) {
			return bad("First-frame aspect ratio is not supported by this video model.")
		}
		if g.VideoProtocol == "minimax" {
			if len(ref.Data) > 30_000_000 || cfg.Width < 256 || cfg.Height < 256 || cfg.Width > 5760 || cfg.Height > 5760 || cfg.Width*5 < cfg.Height*2 || cfg.Width*2 > cfg.Height*5 {
				return bad("H3 first frame requires a PNG or JPEG within 30MB, edges 256–5760px and aspect 0.4–2.5.")
			}
		} else if len(ref.Data) > 20_000_000 || cfg.Width < 240 || cfg.Height < 240 || cfg.Width > 8000 || cfg.Height > 8000 || cfg.Width > cfg.Height*8 || cfg.Height > cfg.Width*8 {
			return bad("This first frame must be a PNG or JPEG within 20MB, edges 240–8000px and aspect at most 8:1.")
		}
	}
	return nil
}
func referenceDataURI(ref *ReferenceImage) string {
	return "data:" + ref.MIME + ";base64," + base64.StdEncoding.EncodeToString(ref.Data)
}
