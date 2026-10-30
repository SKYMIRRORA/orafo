package gateway

// ComfyUI self-hosted image channel (R-1029-04 P2 pilot).
// The engine is an operator-hosted ComfyUI HTTP service. The adapter owns a
// fixed SDXL text-to-image workflow template; callers can only choose the
// prompt and an allowed size - workflow JSON is never caller-supplied.
// Results are polled from /history and downloaded from /view on the same
// host (https, or loopback http only), then validated as PNG/JPEG before
// they can enter an unselected candidate.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const comfyImageAdapter = "comfy-api-v1"
const comfyLocalModelID = "comfy-local"

// comfyMaxPoll bounds history polling when the request context has no deadline.
const comfyMaxPoll = 120 * time.Second

func comfyImageFromEnv() Channel {
	endpoint := strings.TrimSpace(os.Getenv("ORAFO_COMFY_BASE_URL"))
	model := strings.TrimSpace(os.Getenv("ORAFO_COMFY_MODEL"))
	if model == "" {
		model = comfyLocalModelID
	}
	key := strings.TrimSpace(os.Getenv("ORAFO_COMFY_API_KEY"))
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

// comfyImageValid is true only when the channel is configured, the model is
// the pilot id, and the endpoint is https or loopback http. Non-loopback http
// stays unavailable even if AllowHTTP was set by a test or misconfig.
func comfyImageValid(c Channel) bool {
	if c.Model != comfyLocalModelID || !channelValid(c) {
		return false
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	return u.Scheme == "http" && loopbackHost(u.Hostname())
}


// comfyWorkflowTemplate is the fixed SDXL text-to-image workflow. The adapter
// replaces the prompt text and latent size; every other node is constant.
var comfyWorkflowTemplate = map[string]any{
	"4": map[string]any{"class_type": "CheckpointLoaderSimple", "inputs": map[string]any{"ckpt_name": "sd_xl_base_1.0.safetensors"}},
	"6": map[string]any{"class_type": "CLIPTextEncode", "inputs": map[string]any{"text": "", "clip": []any{"4", 1}}},
	"7": map[string]any{"class_type": "CLIPTextEncode", "inputs": map[string]any{"text": "", "clip": []any{"4", 1}}},
	"5": map[string]any{"class_type": "EmptyLatentImage", "inputs": map[string]any{"width": 1024, "height": 1024, "batch_size": 1}},
	"3": map[string]any{"class_type": "KSampler", "inputs": map[string]any{"seed": 0, "steps": 20, "cfg": 7.0, "sampler_name": "euler", "scheduler": "normal", "denoise": 1.0, "model": []any{"4", 0}, "positive": []any{"6", 0}, "negative": []any{"7", 0}, "latent_image": []any{"5", 0}}},
	"8": map[string]any{"class_type": "VAEDecode", "inputs": map[string]any{"samples": []any{"3", 0}, "vae": []any{"4", 2}}},
	"9": map[string]any{"class_type": "SaveImage", "inputs": map[string]any{"filename_prefix": "orafo", "images": []any{"8", 0}}},
}

func comfyWorkflow(prompt string, width, height int) (map[string]any, error) {
	raw, err := json.Marshal(comfyWorkflowTemplate)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if enc, ok := out["6"].(map[string]any); ok {
		if inputs, ok := enc["inputs"].(map[string]any); ok {
			inputs["text"] = prompt
		}
	}
	if latent, ok := out["5"].(map[string]any); ok {
		if inputs, ok := latent["inputs"].(map[string]any); ok {
			inputs["width"] = width
			inputs["height"] = height
		}
	}
	return out, nil
}

func (g *Gateway) generateComfyImage(ctx context.Context, r Request) (Result, error) {
	route, ok := g.lookupImageProvider(r.ImageProvider)
	if !ok {
		return Result{}, &Error{"PROVIDER_NOT_CONFIGURED", "这个图像模型还没有配置。", "not_dispatched", false}
	}
	width, height := sizePair(r.Size)
	if width == 0 || height == 0 {
		width, height = 1024, 1024
	}
	workflow, err := comfyWorkflow(imagePrompt(r), width, height)
	if err != nil {
		return Result{}, &Error{"REQUEST_INVALID", "图像请求无法编码。", "not_dispatched", false}
	}
	payload, err := json.Marshal(map[string]any{"prompt": workflow, "client_id": r.OperationID})
	if err != nil {
		return Result{}, &Error{"REQUEST_INVALID", "图像请求无法编码。", "not_dispatched", false}
	}
	execution := &ExecutionSummary{SchemaVersion: 1, OperationID: r.OperationID, Modality: "image", ProviderModel: route.Model, ProviderAdapter: comfyImageAdapter, DispatchState: "attempted"}
	client, err := g.requestClient("image")
	if err != nil {
		return Result{Execution: execution}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiRoot(route.Channel.Endpoint)+"/prompt", strings.NewReader(string(payload)))
	if err != nil {
		return Result{Execution: execution}, &Error{"REQUEST_INVALID", "图像服务地址无效。", "not_dispatched", false}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+route.Channel.APIKey)
	req.Header.Set("X-Client-Request-Id", r.OperationID)
	res, err := client.Do(req)
	result := Result{Execution: execution, Outcome: "unknown_outcome", UsageCertainty: "unreported"}
	if err != nil {
		return result, &Error{"PROVIDER_OUTCOME_UNKNOWN", "图像请求在收到确认前中断。请核对原任务，不会自动重发。", "unknown_outcome", false}
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		certainty := "confirmed_failed"
		if res.StatusCode >= 500 {
			certainty = "unknown_outcome"
		}
		result.Outcome = certainty
		return result, &Error{fmt.Sprintf("PROVIDER_HTTP_%d", res.StatusCode), "ComfyUI 没有确认结果。请核对原任务，不会自动重发。", certainty, false}
	}
	var promptResp struct {
		PromptID string         `json:"prompt_id"`
		Error    map[string]any `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20+1)).Decode(&promptResp); err != nil {
		return result, &Error{"PROVIDER_RESPONSE_INCOMPLETE", "ComfyUI 响应无法读取。请核对原任务，不会自动重发。", "unknown_outcome", false}
	}
	if len(promptResp.Error) > 0 {
		result.Outcome = "confirmed_failed"
		return result, &Error{"PROVIDER_REJECTED", "ComfyUI 拒绝了这次请求。", "confirmed_failed", false}
	}
	if promptResp.PromptID == "" {
		return result, &Error{"PROVIDER_RESPONSE_INCOMPLETE", "ComfyUI 没有返回任务编号。请核对原任务，不会自动重发。", "unknown_outcome", false}
	}
	pollCtx := ctx
	if _, has := ctx.Deadline(); !has {
		var cancel context.CancelFunc
		pollCtx, cancel = context.WithTimeout(ctx, comfyMaxPoll)
		defer cancel()
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var misses int
	for {
		select {
		case <-pollCtx.Done():
			return result, &Error{"PROVIDER_OUTCOME_UNKNOWN", "ComfyUI 任务在确认完成前超时。请核对原任务，不会自动重发。", "unknown_outcome", false}
		case <-ticker.C:
		}
		filename, subfolder, failed, got := g.comfyPollOnce(pollCtx, client, route, promptResp.PromptID)
		if failed {
			result.Outcome = "confirmed_failed"
			return result, &Error{"PROVIDER_REJECTED", "ComfyUI 工作流执行失败。", "confirmed_failed", false}
		}
		if !got {
			misses++
			if misses >= 10 {
				return result, &Error{"PROVIDER_OUTCOME_UNKNOWN", "ComfyUI 未确认任务状态。请核对原任务，不会自动重发。", "unknown_outcome", false}
			}
			continue
		}
		view := apiRoot(route.Channel.Endpoint) + "/view?filename=" + url.QueryEscape(filename)
		if subfolder != "" {
			view += "&subfolder=" + url.QueryEscape(subfolder)
		}
		downloaded, downloadError := g.downloadNamedImage(pollCtx, route, view)
		if downloadError != nil {
			result.Outcome = "unknown_outcome"
			return result, &Error{"OUTPUT_DOWNLOAD_INCOMPLETE", "图像地址已返回，但原图没有完整下载。请核对原任务，不会自动重发。", "unknown_outcome", false}
		}
		artifact, artifactError := artifactFromImage(r, base64.StdEncoding.EncodeToString(downloaded))
		if artifactError != nil {
			result.Outcome = "confirmed_failed"
			return result, artifactError
		}
		result.Artifacts = []Artifact{artifact}
		result.Outcome, result.UsageCertainty = "confirmed_succeeded", "image_count_known_price_unknown"
		result = withImageExecutionProvenance(result, route.Model, comfyImageAdapter)
		result.Execution = execution
		return result, nil
	}
}

// comfyPollOnce reads one /history/{id} snapshot. got is true when the task
// completed with an output image filename; failed reports a confirmed engine
// error. Missing entries and transient non-2xx answers return got=false.
func (g *Gateway) comfyPollOnce(ctx context.Context, client *http.Client, route imageRoute, id string) (filename, subfolder string, failed, got bool) {
	endpoint := apiRoot(route.Channel.Endpoint) + "/history/" + url.PathEscape(id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", false, false
	}
	req.Header.Set("Authorization", "Bearer "+route.Channel.APIKey)
	res, err := client.Do(req)
	if err != nil || res.StatusCode < 200 || res.StatusCode >= 300 {
		if res != nil {
			res.Body.Close()
		}
		return "", "", false, false
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20+1))
	if err != nil {
		return "", "", false, false
	}
	var history map[string]any
	if json.Unmarshal(raw, &history) != nil {
		return "", "", false, false
	}
	entry, ok := history[id].(map[string]any)
	if !ok {
		return "", "", false, false
	}
	status, _ := entry["status"].(map[string]any)
	statusStr, _ := status["status_str"].(string)
	if statusStr == "error" {
		return "", "", true, false
	}
	completed, _ := status["completed"].(bool)
	if !completed {
		return "", "", false, false
	}
	outputs, _ := entry["outputs"].(map[string]any)
	node9, _ := outputs["9"].(map[string]any)
	images, _ := node9["images"].([]any)
	if len(images) == 0 {
		return "", "", false, false
	}
	first, _ := images[0].(map[string]any)
	filename, _ = first["filename"].(string)
	subfolder, _ = first["subfolder"].(string)
	if filename == "" {
		return "", "", false, false
	}
	return filename, subfolder, false, true
}
