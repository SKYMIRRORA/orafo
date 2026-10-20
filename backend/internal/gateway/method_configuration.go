package gateway

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"
)

// MethodConfiguration pins the real adapter identity without exposing endpoint
// URLs or credentials. Model, endpoint routing and adapter changes require review.
// Credentials are checked for availability but are not fingerprint inputs.
func (g *Gateway) MethodConfiguration(capabilityID string) (Capability, string, error) {
	var cap Capability
	for _, c := range g.Capabilities() {
		if c.ID == capabilityID {
			cap = c
			break
		}
	}
	if !cap.Available || capabilityID != "text.generate" && capabilityID != "image.generate" {
		return cap, "", &Error{"METHOD_DEPENDENCY_UNAVAILABLE", "该方法所需的文字或图片服务尚未完整配置。", "not_dispatched", false}
	}
	channel := g.Text
	adapter := "chat-completions:" + g.TextTokenParameter
	if capabilityID == "text.generate" && g.TextThinking != "" {
		adapter += ":thinking=" + g.TextThinking
	}
	if capabilityID == "image.generate" {
		channel = g.Image
		adapter = "image:" + g.ImageProtocol + ":" + g.ImageResponseFormat
	}
	route, _ := url.Parse(channel.Endpoint)
	// Only declared routing parameters enter the identity. Known credentials are
	// excluded; an unclassified query must be resolved before a method is enabled.
	query, err := url.ParseQuery(route.RawQuery)
	if err != nil {
		return cap, "", &Error{"METHOD_ROUTE_UNCLASSIFIED", "方法服务的路由参数无法核对。", "not_dispatched", false}
	}
	identity := url.Values{}
	for key, values := range query {
		switch strings.ToLower(key) {
		case "api-version", "deployment", "deployment_id", "model":
			identity[key] = values
		case "api-key", "api_key", "key", "token", "access_token", "authorization", "signature", "sig", "credential":
			// Authentication rotation does not change the selected adapter.
		default:
			return cap, "", &Error{"METHOD_ROUTE_UNCLASSIFIED", "方法服务包含尚未分类的路由参数，请先核对服务配置。", "not_dispatched", false}
		}
	}
	route.RawQuery = identity.Encode()
	route.Fragment = ""
	route.User = nil
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("method-adapter-v1\x00"+route.String()+"\x00"+channel.Model+"\x00"+adapter)))
	return cap, digest, nil
}
