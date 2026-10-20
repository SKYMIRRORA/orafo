package gateway

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"
)

// DomainMethodConfiguration is opt-in for the domain adapter. It does not widen
// the old text/image MethodConfiguration contract or claim worker availability.
// Local rendering and delivery are checked through their actual domain APIs.
func (g *Gateway) DomainMethodConfiguration(id string) (Capability, string, error) {
	if id == SeedreamReferenceCapability {
		p, e := g.ImageReferenceConfiguration()
		c := g.imageReferenceCapability()
		if e != nil {
			return c, "", e
		}
		return c, p.ConfigurationDigest, nil
	}
	if id == "text.generate" || id == "image.generate" {
		return g.MethodConfiguration(id)
	}
	var cap Capability
	for _, c := range g.Capabilities() {
		if c.ID == id {
			cap = c
			break
		}
	}
	var channel Channel
	var adapter string
	switch id {
	case "audio.tts":
		channel, adapter = g.Speech, "speech-segment:"+g.SpeechProtocol
		if _, _, e := g.SpeechConfiguration(); e != nil {
			return cap, "", e
		}
	case "audio.asr":
		channel, adapter = g.ASR, "minimax-asr-v1"
	case "video.first_frame":
		channel, adapter = g.Video, "first-frame:"+g.VideoProtocol
		if _, _, e := g.ReferenceConfiguration("video"); e != nil {
			return cap, "", e
		}
	case "image.reference":
		channel, adapter = g.Image, "identity-image:"+g.ImageProtocol
		if _, _, e := g.ReferenceConfiguration("image"); e != nil {
			return cap, "", e
		}
	default:
		return cap, "", &Error{"METHOD_DEPENDENCY_UNAVAILABLE", "此领域方法没有该能力适配器。", "not_dispatched", false}
	}
	if !cap.Available {
		return cap, "", &Error{"METHOD_DEPENDENCY_UNAVAILABLE", "本方法所需的制作服务尚未完整配置。", "not_dispatched", false}
	}
	route, e := url.Parse(channel.Endpoint)
	if e != nil {
		return cap, "", e
	}
	query, e := url.ParseQuery(route.RawQuery)
	if e != nil {
		return cap, "", &Error{"METHOD_ROUTE_UNCLASSIFIED", "方法服务路由无法核对。", "not_dispatched", false}
	}
	identity := url.Values{}
	for key, values := range query {
		switch strings.ToLower(key) {
		case "api-version", "deployment", "deployment_id", "model":
			identity[key] = values
		case "api-key", "api_key", "key", "token", "access_token", "authorization", "signature", "sig", "credential":
		default:
			return cap, "", &Error{"METHOD_ROUTE_UNCLASSIFIED", "方法服务包含未分类路由参数。", "not_dispatched", false}
		}
	}
	route.RawQuery = identity.Encode()
	route.Fragment = ""
	route.User = nil
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("domain-method-adapter-v1\x00"+route.String()+"\x00"+channel.Model+"\x00"+adapter)))
	return cap, digest, nil
}
