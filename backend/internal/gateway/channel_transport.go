package gateway

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/url"
	"time"
)

// ChannelTransportCheck deliberately performs no HTTP request and sends no key.
// A successful TCP/TLS handshake proves network reachability, not authentication,
// quota, pricing, model support or provider execution.
type ChannelTransportCheck struct {
	Channel      string `json:"channel"`
	Status       string `json:"status"`
	Message      string `json:"message"`
	CheckedAt    string `json:"checkedAt"`
	Verification string `json:"verification"`
}

func (g *Gateway) CheckChannelTransport(ctx context.Context, id string) (ChannelTransportCheck, error) {
	var c Channel
	if g == nil {
		return ChannelTransportCheck{}, errors.New("通道配置尚未加载")
	}
	switch id {
	case "text":
		c = g.Text
	case "image":
		c = g.Image
	case "video":
		c = g.Video
	case "tts":
		c = g.Speech
	case "asr":
		c = g.ASR
	case "audio-minimax":
		c = g.AudioMinimax
	case "qwen-image":
		c = g.QwenImage
	case "decision":
		c = g.Decision
	default:
		return ChannelTransportCheck{}, errors.New("此通道没有可检查的运行配置")
	}
	return checkChannelTransport(ctx, id, c, nil), nil
}

func checkChannelTransport(ctx context.Context, id string, c Channel, tlsConfig *tls.Config) ChannelTransportCheck {
	result := ChannelTransportCheck{Channel: id, Status: "not_configured", Message: "请先配置端点、模型和钥匙。", CheckedAt: time.Now().UTC().Format(time.RFC3339), Verification: "transport_only_no_provider_request"}
	if !channelValid(c) {
		return result
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.User != nil || u.Fragment != "" {
		result.Status = "invalid_configuration"
		result.Message = "端点配置无效。"
		return result
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		result.Status = "unreachable"
		result.Message = "无法建立网络连接，请检查服务端网络和端点配置。"
		return result
	}
	defer conn.Close()
	if u.Scheme == "https" {
		config := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}
		if tlsConfig != nil {
			config = tlsConfig.Clone()
			config.ServerName = u.Hostname()
		}
		if err = tls.Client(conn, config).HandshakeContext(ctx); err != nil {
			result.Status = "tls_failed"
			result.Message = "TLS验证失败，请检查端点证书或网络代理。"
			return result
		}
	}
	result.Status = "reachable"
	result.Message = "网络连接正常。未发送钥匙或模型请求；鉴权、报价和实际生成仍需分别核对。"
	return result
}
