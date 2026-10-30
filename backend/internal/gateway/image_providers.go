package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"
)

const (
	qwenImageAdapter  = "qwen-image-generation-json-v1"
	localImageAdapter = "local-image-generation-json-v1"
	qwenImagePixel2K  = 2_250_000
)

// imageRoute is one selectable text-to-image or image-to-image model.
// The default image.generate channel stays image-01 and is not listed here.
type imageRoute struct {
	ID, Protocol, Model, Adapter string
	Channel                      Channel
	MinRefs, MaxRefs             int
	PromptRunes                  int
}

func qwenImageFromEnv() Channel {
	endpoint := strings.TrimSpace(os.Getenv("ORAFO_QWEN_IMAGE_ENDPOINT"))
	key := strings.TrimSpace(os.Getenv("ORAFO_QWEN_IMAGE_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("ORAFO_TTS_API_KEY"))
	}
	if endpoint == "" || key == "" {
		return Channel{}
	}
	return Channel{Endpoint: endpoint, Model: "qwen-image-3.0-pro", APIKey: key, AllowHTTP: os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"}
}

func localImageFromEnv() Channel {
	endpoint := strings.TrimSpace(os.Getenv("ORAFO_LOCAL_IMAGE_ENDPOINT"))
	model := strings.TrimSpace(os.Getenv("ORAFO_LOCAL_IMAGE_MODEL"))
	key := strings.TrimSpace(os.Getenv("ORAFO_LOCAL_IMAGE_API_KEY"))
	if endpoint == "" || model == "" || key == "" {
		return Channel{}
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.User != nil || parsed.Hostname() == "" {
		return Channel{}
	}
	if parsed.Scheme == "https" {
		return Channel{Endpoint: endpoint, Model: model, APIKey: key}
	}
	if parsed.Scheme != "http" || !loopbackHost(parsed.Hostname()) {
		return Channel{}
	}
	return Channel{Endpoint: endpoint, Model: model, APIKey: key, AllowHTTP: true}
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (g *Gateway) imageRoutes() []imageRoute {
	if g == nil {
		return nil
	}
	routes := []imageRoute{}
	if channelValid(g.Image) && g.ImageProtocol == "minimax" {
		live := g.Image
		live.Model = "image-01-live"
		routes = append(routes, imageRoute{ID: "image-01-live", Protocol: "minimax", Model: "image-01-live", Adapter: miniMaxImageGenerationsAdapter, Channel: live, MinRefs: 1, MaxRefs: 1, PromptRunes: 1500})
	}
	if channelValid(g.QwenImage) {
		for _, model := range []string{"qwen-image-3.0-pro", "qwen-image-3.0"} {
			channel := g.QwenImage
			channel.Model = model
			routes = append(routes, imageRoute{ID: model, Protocol: "qwen", Model: model, Adapter: qwenImageAdapter, Channel: channel, MaxRefs: 3, PromptRunes: 4500})
		}
	}
	if channelValid(g.LocalImage) && g.LocalImage.Model == "qwen-image-2.1" {
		routes = append(routes, imageRoute{ID: "qwen-image-2.1", Protocol: "local", Model: g.LocalImage.Model, Adapter: localImageAdapter, Channel: g.LocalImage, MaxRefs: 1, PromptRunes: 2000})
	}
	if comfyImageValid(g.ComfyImage) {
		routes = append(routes, imageRoute{ID: "comfy-local", Protocol: "comfy", Model: g.ComfyImage.Model, Adapter: comfyImageAdapter, Channel: g.ComfyImage, MaxRefs: 0, PromptRunes: 2000})
	}
	return routes
}

// ImageProviderRoute is the public identity of a selectable image model.
// ConfigurationID changes when the model or endpoint path changes, not when the key rotates.
type ImageProviderRoute struct {
	ID, Model, ConfigurationID string
	MinRefs, MaxRefs           int
}

func (g *Gateway) OpenImageProvider(id string) (ImageProviderRoute, bool) {
	route, ok := g.lookupImageProvider(id)
	if !ok {
		return ImageProviderRoute{}, false
	}
	return ImageProviderRoute{ID: route.ID, Model: route.Model, ConfigurationID: route.configurationID(), MinRefs: route.MinRefs, MaxRefs: route.MaxRefs}, true
}

func (g *Gateway) NamedImageSizeAllowed(id, size string) bool {
	route, ok := g.lookupImageProvider(id)
	return ok && namedImageSizeAllowed(route, size)
}

func (g *Gateway) lookupImageProvider(id string) (imageRoute, bool) {
	for _, route := range g.imageRoutes() {
		if route.ID == id {
			return route, true
		}
	}
	return imageRoute{}, false
}

func (route imageRoute) configurationID() string {
	parsed, _ := url.Parse(route.Channel.Endpoint)
	identity := ""
	if parsed != nil {
		identity = parsed.Scheme + "://" + parsed.Host + parsed.Path
	}
	sum := sha256.Sum256([]byte("image-provider-v1\x00" + route.ID + "\x00" + route.Protocol + "\x00" + route.Model + "\x00" + identity))
	return fmt.Sprintf("%x", sum)
}

func (g *Gateway) namedImageCapabilities() []Capability {
	out := []Capability{}
	for _, route := range g.imageRoutes() {
		if route.ID == "comfy-local" {
			continue
		}
		id := "image.qwen"
		switch route.ID {
		case "image-01-live":
			id = "image.live"
		case "qwen-image-3.0-pro":
			id = "image.qwen-pro"
		case "qwen-image-2.1":
			id = "image.local"
		}
		out = append(out, Capability{ID: id, Modality: "image", Model: route.Model, Available: true, Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_request_only_remote_outcome_may_be_unknown", Controls: []string{"prompt", "size"}})
	}
	comfy := Capability{ID: "image.comfy", Modality: "image", Model: comfyLocalModelID, Available: comfyImageValid(g.ComfyImage), Verification: "adapter_implemented_live_unverified", MaxOutputs: 1, Cancellation: "local_request_only_remote_outcome_may_be_unknown", Controls: []string{"prompt", "size"}}
	if !comfy.Available {
		comfy.Reason = "Configure a self-hosted ComfyUI endpoint (ORAFO_COMFY_BASE_URL, ORAFO_COMFY_MODEL, ORAFO_COMFY_API_KEY); https or loopback http only."
	}
	out = append(out, comfy)
	return out
}

func (g *Gateway) validateNamedImage(r Request) error {
	route, ok := g.lookupImageProvider(r.ImageProvider)
	if !ok || !channelValid(route.Channel) {
		return &Error{"PROVIDER_NOT_CONFIGURED", "这个图像模型还没有配置。", "not_dispatched", false}
	}
	if r.ImageEdit != nil || r.ImageReferencePlan != nil || r.Reference != nil {
		return &Error{"CONTROL_UNSUPPORTED", "这个图像模型不接受蒙版或另一套参考输入。", "not_dispatched", false}
	}
	refs := 0
	if r.ImageReferences != nil {
		refs = len(r.ImageReferences.Images)
	}
	if refs < route.MinRefs || refs > route.MaxRefs {
		return &Error{"CONTROL_UNSUPPORTED", fmt.Sprintf("这个图像模型接受 %d 到 %d 张参考图。", route.MinRefs, route.MaxRefs), "not_dispatched", false}
	}
	if r.ImageReferences != nil {
		for _, item := range r.ImageReferences.Images {
			if (item.MIME != "image/png" && item.MIME != "image/jpeg") || len(item.Data) == 0 || len(item.Data) > 10<<20 {
				return &Error{"IMAGE_REFERENCE_INPUT_INVALID", "参考图必须是 10MB 以内的 PNG 或 JPEG。", "not_dispatched", false}
			}
		}
	}
	if !namedImageSizeAllowed(route, r.Size) {
		return &Error{"CONTROL_UNSUPPORTED", "这个图像模型不支持该画幅。", "not_dispatched", false}
	}
	if utf8.RuneCountInString(imagePrompt(r)) > route.PromptRunes {
		return &Error{"IMAGE_PROMPT_TOO_LONG", fmt.Sprintf("图像提示词超过这个模型的 %d 字上限。请缩短后再发送。", route.PromptRunes), "not_dispatched", false}
	}
	return nil
}

func namedImageSizeAllowed(route imageRoute, size string) bool {
	if size == "" {
		return true
	}
	switch route.Protocol {
	case "minimax":
		_, ok := liveAspect(size)
		return ok
	case "qwen", "local":
		width, height := sizePair(size)
		if width < 512 || height < 512 {
			return false
		}
		area := int64(width) * int64(height)
		if area < 512*512 || area > 2048*2048 {
			return false
		}
		return width*8 >= height && height*8 >= width
	case "comfy":
		switch size {
		case "1024x1024", "1536x1024", "1024x1536":
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func liveAspect(size string) (string, bool) {
	switch size {
	case "", "1024x1024":
		return "1:1", true
	case "1536x864":
		return "16:9", true
	case "864x1536":
		return "9:16", true
	case "1152x864":
		return "4:3", true
	case "864x1152":
		return "3:4", true
	case "1536x1024":
		return "3:2", true
	case "1024x1536":
		return "2:3", true
	default:
		return "", false
	}
}

func (g *Gateway) generateNamedImage(ctx context.Context, r Request) (Result, error) {
	route, ok := g.lookupImageProvider(r.ImageProvider)
	if !ok {
		return Result{}, &Error{"PROVIDER_NOT_CONFIGURED", "这个图像模型还没有配置。", "not_dispatched", false}
	}
	if route.Protocol == "comfy" {
		return g.generateComfyImage(ctx, r)
	}
	body := namedImageBody(route, r)
	payload, err := json.Marshal(body)
	if err != nil {
		return Result{}, &Error{"REQUEST_INVALID", "图像请求无法编码。", "not_dispatched", false}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, route.Channel.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return Result{}, &Error{"REQUEST_INVALID", "图像服务地址无效。", "not_dispatched", false}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+route.Channel.APIKey)
	req.Header.Set("X-Client-Request-Id", r.OperationID)
	execution := &ExecutionSummary{SchemaVersion: 1, OperationID: r.OperationID, Modality: "image", ProviderModel: route.Model, ProviderAdapter: route.Adapter, DispatchState: "attempted"}
	client, err := g.requestClient("image")
	if err != nil {
		return Result{Execution: execution}, err
	}
	res, err := client.Do(req)
	result := Result{Execution: execution, Outcome: "unknown_outcome", UsageCertainty: "unreported"}
	if err != nil {
		return result, &Error{"PROVIDER_OUTCOME_UNKNOWN", "图像请求在收到确认前中断。请核对原任务，不会自动重发。", "unknown_outcome", false}
	}
	defer res.Body.Close()
	result.ProviderRequestID = res.Header.Get("x-request-id")
	if res.StatusCode >= 300 {
		certainty := "confirmed_failed"
		retry := res.StatusCode == 429
		if res.StatusCode >= 500 {
			certainty = "unknown_outcome"
			retry = false
		}
		result.Outcome = certainty
		return result, &Error{fmt.Sprintf("PROVIDER_HTTP_%d", res.StatusCode), "图像服务没有确认结果。请核对原任务，不会自动重发。", certainty, retry}
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 40<<20+1))
	if err != nil || len(raw) > 40<<20 {
		return result, &Error{"PROVIDER_RESPONSE_INCOMPLETE", "图像响应中断或超出上限。请核对原任务，不会自动重发。", "unknown_outcome", false}
	}
	decoded, requestID, conversionError := decodeNamedImage(route, raw)
	if result.ProviderRequestID == "" {
		result.ProviderRequestID = requestID
	}
	if conversionError != nil {
		var providerError *Error
		if asProvider(conversionError, &providerError) {
			result.Outcome = providerError.Certainty
		}
		return result, conversionError
	}
	var encoded string
	if decoded.B64 != "" {
		encoded = decoded.B64
	} else if decoded.URL != "" {
		downloaded, downloadError := g.downloadNamedImage(ctx, route, decoded.URL)
		if downloadError != nil {
			result.Outcome = "unknown_outcome"
			return result, &Error{"OUTPUT_DOWNLOAD_INCOMPLETE", "图像地址已返回，但原图没有完整下载。请核对原任务，不会自动重发。", "unknown_outcome", false}
		}
		encoded = base64.StdEncoding.EncodeToString(downloaded)
	}
	artifact, artifactError := artifactFromImage(r, encoded)
	if artifactError != nil {
		result.Outcome = "confirmed_failed"
		return result, artifactError
	}
	result.Artifacts = []Artifact{artifact}
	result.Outcome, result.UsageCertainty = "confirmed_succeeded", "image_count_known_price_unknown"
	result = withImageExecutionProvenance(result, route.Model, route.Adapter)
	result.Execution = execution
	return result, nil
}

func asProvider(err error, target **Error) bool {
	value, ok := err.(*Error)
	if ok {
		*target = value
	}
	return ok
}

type namedImagePayload struct {
	B64, URL string
}

func namedImageBody(route imageRoute, r Request) map[string]any {
	prompt := imagePrompt(r)
	switch route.Protocol {
	case "minimax":
		aspect, _ := liveAspect(r.Size)
		body := map[string]any{"model": route.Model, "prompt": prompt, "n": 1, "response_format": "base64", "prompt_optimizer": false, "aspect_ratio": aspect}
		if r.ImageReferences != nil && len(r.ImageReferences.Images) == 1 {
			item := r.ImageReferences.Images[0]
			body["subject_reference"] = []map[string]string{{"type": "character", "image_file": "data:" + item.MIME + ";base64," + base64.StdEncoding.EncodeToString(item.Data)}}
		}
		return body
	default:
		body := map[string]any{"model": route.Model, "prompt": prompt, "n": 1, "prompt_extend": false, "enable_thinking": false, "watermark": false}
		if r.Size != "" {
			body["size"] = r.Size
		}
		if r.ImageReferences != nil && len(r.ImageReferences.Images) > 0 {
			images := make([]string, 0, len(r.ImageReferences.Images))
			for _, item := range r.ImageReferences.Images {
				images = append(images, "data:"+item.MIME+";base64,"+base64.StdEncoding.EncodeToString(item.Data))
			}
			if len(images) == 1 {
				body["image"] = images[0]
			} else {
				body["image"] = images
			}
		}
		return body
	}
}

func decodeNamedImage(route imageRoute, raw []byte) (namedImagePayload, string, error) {
	if route.Protocol == "minimax" {
		converted, requestID, err := decodeMiniMaxImages(raw, route.Channel.APIKey)
		if err != nil {
			return namedImagePayload{}, requestID, err
		}
		var wrapped struct {
			Data []struct {
				B64 string `json:"b64_json"`
			} `json:"data"`
		}
		if json.Unmarshal(converted, &wrapped) != nil || len(wrapped.Data) != 1 || wrapped.Data[0].B64 == "" {
			return namedImagePayload{}, requestID, &Error{"OUTPUT_INVALID", "图像服务没有返回一张完整图片。", "confirmed_failed", false}
		}
		return namedImagePayload{B64: wrapped.Data[0].B64}, requestID, nil
	}
	var response struct {
		ID   string `json:"id"`
		Data []struct {
			B64 string `json:"b64_json"`
			URL string `json:"url"`
		} `json:"data"`
		Error *struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &response) != nil {
		return namedImagePayload{}, "", &Error{"OUTPUT_INVALID", "图像响应无法读取。请核对原任务，不会自动重发。", "unknown_outcome", false}
	}
	if response.Error != nil && (response.Error.Code != "" || response.Error.Message != "") {
		return namedImagePayload{}, response.ID, &Error{"PROVIDER_REJECTED", "图像服务拒绝了这次请求。请核对提示词和参考图，不会自动重发。", "confirmed_failed", false}
	}
	if len(response.Data) != 1 || (response.Data[0].B64 == "" && response.Data[0].URL == "") {
		return namedImagePayload{}, response.ID, &Error{"OUTPUT_INVALID", "图像服务没有返回一张完整图片。", "confirmed_failed", false}
	}
	return namedImagePayload{B64: response.Data[0].B64, URL: response.Data[0].URL}, response.ID, nil
}

func (g *Gateway) downloadNamedImage(ctx context.Context, route imageRoute, raw string) ([]byte, error) {
	target, err := url.Parse(raw)
	if err != nil || target.Host == "" || target.User != nil || target.Fragment != "" || target.Scheme == "" {
		return nil, fmt.Errorf("invalid image url")
	}
	provider, err := url.Parse(route.Channel.Endpoint)
	if err != nil {
		return nil, err
	}
	sameHost := strings.EqualFold(target.Host, provider.Host)
	switch target.Scheme {
	case "https":
		if !sameHost && !qwenImageHost(target.Hostname()) {
			return nil, fmt.Errorf("untrusted image host")
		}
	case "http":
		if !(route.Channel.AllowHTTP && sameHost && loopbackHost(target.Hostname())) {
			return nil, fmt.Errorf("image download requires https")
		}
	default:
		return nil, fmt.Errorf("image download requires https")
	}
	client := g.DownloadClient
	if client == nil {
		client = g.Client
	}
	if client == nil {
		client = &http.Client{Timeout: DefaultImageRequestTimeout}
	}
	clone := *client
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return fmt.Errorf("redirect disabled") }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := clone.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("image download failed")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 40<<20+1))
	if err != nil || len(data) == 0 || len(data) > 40<<20 {
		return nil, fmt.Errorf("image download incomplete")
	}
	return data, nil
}

func qwenImageHost(host string) bool {
	host = strings.ToLower(host)
	return host == "dashscope.aliyuncs.com" || strings.HasSuffix(host, ".aliyuncs.com")
}

func artifactFromImage(r Request, encoded string) (Artifact, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return Artifact{}, &Error{"OUTPUT_DECODE_FAILED", "图像结果无法解码。", "confirmed_failed", false}
	}
	mime := http.DetectContentType(raw)
	if mime != "image/png" && mime != "image/jpeg" {
		return Artifact{}, &Error{"OUTPUT_TYPE_INVALID", "图像结果不是 PNG 或 JPEG。", "confirmed_failed", false}
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 16777216 {
		return Artifact{}, &Error{"OUTPUT_DECODE_FAILED", "图像损坏或超过 1600 万像素。", "confirmed_failed", false}
	}
	if _, _, err = image.Decode(bytes.NewReader(raw)); err != nil {
		return Artifact{}, &Error{"OUTPUT_DECODE_FAILED", "图像无法完整解码。", "confirmed_failed", false}
	}
	prompt := []rune(imagePrompt(r))
	if len(prompt) > 4000 {
		prompt = prompt[:4000]
	}
	return Artifact{MIME: mime, Data: raw, Name: fmt.Sprintf("generation-%s-1", r.OperationID), Provenance: map[string]any{"decodedWidth": config.Width, "decodedHeight": config.Height, "dimensionEvidence": "decoded-image-bytes", "prompt": string(prompt), "size": r.Size}}, nil
}

func sizePair(size string) (int, int) {
	parts := strings.Split(size, "x")
	if len(parts) != 2 {
		return 0, 0
	}
	return atoi(parts[0]), atoi(parts[1])
}

func atoi(raw string) int {
	n := 0
	if raw == "" {
		return 0
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}
