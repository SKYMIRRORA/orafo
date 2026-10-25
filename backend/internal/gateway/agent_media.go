package gateway

import (
	"crypto/sha256"
	"fmt"
)

// AgentMediaConfiguration exposes only an implemented, durable media route.
// The digest binds the account, adapter and actual model without revealing them.
func (g *Gateway) AgentMediaConfiguration(modality string) (Capability, string, error) {
	if g == nil {
		return Capability{}, "", &Error{Code: "MEDIA_UNAVAILABLE", Message: "媒体服务尚未配置", Certainty: "not_dispatched"}
	}
	id := map[string]string{"image": "image.generate", "speech": "audio.tts", "video": "video.generate"}[modality]
	var cap Capability
	for _, candidate := range g.Capabilities() {
		if candidate.ID == id {
			cap = candidate
			break
		}
	}
	if id == "" || !cap.Available {
		return cap, "", &Error{Code: "MEDIA_UNAVAILABLE", Message: "这个媒体制作通道尚未配置完整", Certainty: "not_dispatched"}
	}
	channel, adapter := g.Image, "image:"+g.ImageProtocol+":"+g.ImageResponseFormat
	switch modality {
	case "image":
		if _, _, err := g.MethodConfiguration(id); err != nil {
			return cap, "", err
		}
		sizes := []string{}
		for _, size := range []string{"1024x1024", "1536x1024", "1024x1536", "1536x864", "864x1536", "1152x864", "864x1152", "1024x1280", "1536x656"} {
			if ImageSizeAllowed(g.ImageProtocol, size) {
				sizes = append(sizes, size)
			}
		}
		cap.Parameters = map[string]Parameter{"size": {Type: "enum", Required: true, Options: sizes, Default: "1024x1024"}, "prompt": {Type: "string", Required: true, MaxLength: 32000}}
	case "speech":
		if _, _, err := g.SpeechConfiguration(); err != nil {
			return cap, "", err
		}
		channel, adapter = g.Speech, "speech:"+g.SpeechProtocol
	case "video":
		// These are the video tickets currently accepted by durable Runtime
		// checkpoint/recovery. Other adapters must earn their own full path.
		if g.VideoProtocol != "minimax" {
			return cap, "", &Error{Code: "MEDIA_RECEIPT_UNAVAILABLE", Message: "此视频供应商尚未接通岗位制作的持久票据恢复", Certainty: "not_dispatched"}
		}
		channel, adapter = g.Video, fmt.Sprintf("video:%s:draft=%t", g.VideoProtocol, g.VideoDraft)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("agent-media-route-v1\x00"+channelFingerprint(channel)+"\x00"+adapter)))
	return cap, digest, nil
}
