package gateway

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
)

// videoLimits is the control surface each official API actually accepts.
// Resolutions keep the provider's own spelling. Draft mode is Seedance 2.5 only.
type videoControl struct {
	min, max          int
	resolutions       []string
	defaultResolution string
	ratios            []string
	defaultRatio      string
	firstFrame        string
}

func standardRatios() []string {
	return []string{"21:9", "16:9", "4:3", "1:1", "3:4", "9:16"}
}

func videoLimits(protocol, model string, draft bool) (videoControl, bool) {
	switch protocol {
	case "minimax-hailuo":
		if model == "MiniMax-Hailuo-2.3" || model == "MiniMax-Hailuo-02" {
			return videoControl{6, 10, []string{"768P", "1080P"}, "768P", []string{"adaptive"}, "adaptive", "adaptive"}, true
		}
		if model == "MiniMax-Hailuo-2.3-Fast" {
			return videoControl{6, 10, []string{"768P", "1080P"}, "768P", []string{"adaptive"}, "adaptive", "required"}, true
		}
	case "minimax":
		if model == "MiniMax-H3" {
			return videoControl{4, 15, []string{"768P", "2K"}, "768P", standardRatios(), "16:9", "adaptive"}, true
		}
		if model == "MiniMax-H3-Highspeed" {
			return videoControl{4, 15, []string{"768P"}, "768P", standardRatios(), "16:9", "adaptive"}, true
		}
		if model == "MiniMax-H3-Lite" {
			return videoControl{4, 15, []string{"480P", "768P"}, "768P", standardRatios(), "16:9", "adaptive"}, true
		}
		if model == "MiniMax-H3-Max" {
			return videoControl{5, 15, []string{"480P", "768P"}, "768P", standardRatios(), "16:9", "adaptive"}, true
		}
	case "wan":
		if model == "wan3.0-video" || model == "wan3.0-video-prime" {
			return videoControl{2, 30, []string{"480P", "720P", "1080P"}, "720P", append(standardRatios(), "adaptive"), "16:9", "adaptive"}, true
		}
	case "seedance":
		if model == "doubao-seedance-2-5-260628" {
			resolutions := []string{"480p", "720p", "1080p"}
			def := "720p"
			if draft {
				resolutions, def = []string{"480p"}, "480p"
			}
			return videoControl{4, 30, resolutions, def, append(standardRatios(), "adaptive"), "16:9", "adaptive"}, true
		}
		if model == "doubao-seedance-2-0-260128" {
			return videoControl{4, 15, []string{"480p", "720p", "1080p"}, "720p", append(standardRatios(), "adaptive"), "16:9", "adaptive"}, true
		}
	case "vidu":
		if model == "viduq4-preview" {
			return videoControl{3, 16, []string{"540p", "720p", "1080p", "2K", "4K"}, "720p", []string{"16:9", "9:16", "1:1", "4:3", "3:4"}, "16:9", "required"}, true
		}
	}
	return videoControl{}, false
}

func videoReceipt(kind string) bool {
	return kind == "minimax-video-v2" || kind == "minimax-hailuo-video-v1" || kind == "wan-video" || kind == "seedance-video" || kind == "vidu-video"
}

func videoReferenceModel(protocol, model string) bool {
	limits, ok := videoLimits(protocol, model, false)
	return ok && (limits.firstFrame == "adaptive" || limits.firstFrame == "required")
}

type videoState struct {
	ID, Status, URL string
	Seconds         int
	FailureDetail   string
}

func protocolVideoModels(protocol string) []string {
	switch protocol {
	case "minimax-hailuo":
		return []string{"MiniMax-Hailuo-2.3", "MiniMax-Hailuo-02", "MiniMax-Hailuo-2.3-Fast"}
	case "minimax":
		return []string{"MiniMax-H3", "MiniMax-H3-Highspeed", "MiniMax-H3-Lite", "MiniMax-H3-Max"}
	case "wan":
		return []string{"wan3.0-video", "wan3.0-video-prime"}
	case "seedance":
		return []string{"doubao-seedance-2-5-260628", "doubao-seedance-2-0-260128"}
	case "vidu":
		return []string{"viduq4-preview"}
	default:
		return nil
	}
}

// videoChannelModels lists every upstream name this configured adapter can call.
// The environment model remains the default when a request does not name one.
func (g *Gateway) videoChannelModels() []string {
	if g == nil || !channelValid(g.Video) {
		return nil
	}
	models := []string{}
	for _, model := range protocolVideoModels(g.VideoProtocol) {
		if _, ok := videoLimits(g.VideoProtocol, model, g.VideoDraft); ok {
			models = append(models, model)
		}
	}
	if g.Video.Model != "" && !contains(models, g.Video.Model) {
		if _, ok := videoLimits(g.VideoProtocol, g.Video.Model, g.VideoDraft); ok {
			models = append(models, g.Video.Model)
		}
	}
	return models
}

func (g *Gateway) selectedVideoModel(r Request) (string, error) {
	if r.Video != nil {
		name := strings.TrimSpace(r.Video.Model)
		if name != "" {
			if !contains(g.videoChannelModels(), name) {
				return "", &Error{"CONTROL_UNSUPPORTED", "这个视频模型不在当前通道上。", "not_dispatched", false}
			}
			return name, nil
		}
	}
	return g.Video.Model, nil
}

// SelectedVideoModel is the channel model used for a video quote and dispatch.
func (g *Gateway) SelectedVideoModel(r Request) (string, error) {
	return g.selectedVideoModel(r)
}

func (g *Gateway) createVideo(ctx context.Context, r Request) (ProviderJob, error) {
	switch g.VideoProtocol {
	case "minimax-hailuo":
		return g.createHailuoVideo(ctx, r)
	case "minimax":
		return g.createMinimaxVideo(ctx, r)
	case "wan":
		return g.createWanVideo(ctx, r)
	case "seedance":
		return g.createSeedanceVideo(ctx, r)
	case "vidu":
		return g.createViduVideo(ctx, r)
	default:
		return ProviderJob{}, &Error{"CONTROL_UNSUPPORTED", "This video provider has no implemented adapter.", "not_dispatched", false}
	}
}

func (g *Gateway) createMinimaxVideo(ctx context.Context, r Request) (ProviderJob, error) {
	model, err := g.selectedVideoModel(r)
	if err != nil {
		return ProviderJob{}, err
	}
	body := map[string]any{"model": model, "content": []any{map[string]any{"type": "text", "text": mediaPrompt(r)}}, "duration": r.Video.DurationSeconds, "resolution": r.Video.Resolution, "ratio": r.Video.Ratio}
	if r.Reference != nil {
		body["content"] = append(body["content"].([]any), map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]string{"url": referenceDataURI(r.Reference)}})
	}
	var v struct {
		TaskID   string `json:"task_id"`
		BaseResp struct {
			StatusCode int `json:"status_code"`
		} `json:"base_resp"`
	}
	if err := g.providerJSON(ctx, g.Video, "POST", apiRoot(g.Video.Endpoint)+"/v2/video_generation", body, r.OperationID, &v); err != nil {
		return ProviderJob{}, err
	}
	if v.BaseResp.StatusCode != 0 {
		return ProviderJob{}, &Error{"PROVIDER_VIDEO_REJECTED", "Video provider rejected this request.", "confirmed_failed", false}
	}
	if v.TaskID == "" {
		return ProviderJob{}, &Error{"PROVIDER_RESPONSE_INVALID", "Video provider did not return a task receipt.", "unknown_outcome", false}
	}
	return ProviderJob{Kind: "minimax-video-v2", ID: v.TaskID}, nil
}

func (g *Gateway) createWanVideo(ctx context.Context, r Request) (ProviderJob, error) {
	input := map[string]any{"prompt": mediaPrompt(r)}
	if r.Reference != nil {
		input["media"] = []any{map[string]any{"type": "first_frame", "url": referenceDataURI(r.Reference)}}
	}
	model, err := g.selectedVideoModel(r)
	if err != nil {
		return ProviderJob{}, err
	}
	body := map[string]any{"model": model, "input": input, "parameters": map[string]any{"resolution": r.Video.Resolution, "ratio": r.Video.Ratio, "duration": r.Video.DurationSeconds, "audio": true}}
	var v struct {
		Code   string `json:"code"`
		Output struct {
			TaskID string `json:"task_id"`
		} `json:"output"`
	}
	headers := map[string]string{"X-DashScope-Async": "enable"}
	if err := g.providerJSONWith(ctx, g.Video, "POST", strings.TrimRight(g.Video.Endpoint, "/")+"/api/v1/services/aigc/video-generation/video-synthesis", body, r.OperationID, &v, headers); err != nil {
		return ProviderJob{}, err
	}
	if v.Code != "" {
		return ProviderJob{}, &Error{"PROVIDER_VIDEO_REJECTED", "Video provider rejected this request.", "confirmed_failed", false}
	}
	if v.Output.TaskID == "" {
		return ProviderJob{}, &Error{"PROVIDER_RESPONSE_INVALID", "Video provider did not return a task receipt.", "unknown_outcome", false}
	}
	return ProviderJob{Kind: "wan-video", ID: v.Output.TaskID}, nil
}

func (g *Gateway) createSeedanceVideo(ctx context.Context, r Request) (ProviderJob, error) {
	content := []any{map[string]any{"type": "text", "text": mediaPrompt(r)}}
	if r.Reference != nil {
		content = append(content, map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]string{"url": referenceDataURI(r.Reference)}})
	}
	model, err := g.selectedVideoModel(r)
	if err != nil {
		return ProviderJob{}, err
	}
	body := map[string]any{"model": model, "content": content, "resolution": r.Video.Resolution, "ratio": r.Video.Ratio, "duration": r.Video.DurationSeconds, "generate_audio": true}
	if g.VideoDraft && model == "doubao-seedance-2-5-260628" {
		body["draft"] = true
	}
	var v struct {
		ID string `json:"id"`
	}
	if err := g.providerJSON(ctx, g.Video, "POST", strings.TrimRight(g.Video.Endpoint, "/")+"/contents/generations/tasks", body, r.OperationID, &v); err != nil {
		return ProviderJob{}, err
	}
	if v.ID == "" {
		return ProviderJob{}, &Error{"PROVIDER_RESPONSE_INVALID", "Video provider did not return a task receipt.", "unknown_outcome", false}
	}
	return ProviderJob{Kind: "seedance-video", ID: v.ID}, nil
}

func (g *Gateway) createViduVideo(ctx context.Context, r Request) (ProviderJob, error) {
	if r.Reference == nil {
		return ProviderJob{}, &Error{"CONTROL_UNSUPPORTED", "Vidu Q4 Preview requires one first-frame image.", "not_dispatched", false}
	}
	model, err := g.selectedVideoModel(r)
	if err != nil {
		return ProviderJob{}, err
	}
	body := map[string]any{"model": model, "images": []string{referenceDataURI(r.Reference)}, "prompt": mediaPrompt(r), "duration": r.Video.DurationSeconds, "resolution": r.Video.Resolution, "aspect_ratio": r.Video.Ratio, "audio": true}
	var v struct {
		ID     string `json:"id"`
		TaskID string `json:"task_id"`
	}
	headers := map[string]string{"Authorization": "Token " + g.Video.APIKey}
	if err := g.providerJSONWith(ctx, g.Video, "POST", strings.TrimRight(g.Video.Endpoint, "/")+"/ent/v2/img2video", body, r.OperationID, &v, headers); err != nil {
		return ProviderJob{}, err
	}
	id := v.TaskID
	if id == "" {
		id = v.ID
	}
	if id == "" {
		return ProviderJob{}, &Error{"PROVIDER_RESPONSE_INVALID", "Video provider did not return a task receipt.", "unknown_outcome", false}
	}
	return ProviderJob{Kind: "vidu-video", ID: id}, nil
}

func (g *Gateway) queryVideo(ctx context.Context, r Request, job ProviderJob) (videoState, error) {
	switch job.Kind {
	case "minimax-hailuo-video-v1":
		return g.queryHailuoVideo(ctx, r, job)
	case "minimax-video-v2":
		var v struct {
			Task struct {
				ID      string          `json:"id"`
				Status  string          `json:"status"`
				Error   json.RawMessage `json:"error"`
				Content struct {
					URL string `json:"url"`
				} `json:"content"`
				Usage struct {
					OutputSeconds int `json:"output_seconds"`
				} `json:"usage"`
			} `json:"task"`
		}
		if err := g.providerJSON(ctx, g.Video, "GET", apiRoot(g.Video.Endpoint)+"/v2/query/video_generation/"+url.PathEscape(job.ID), nil, r.OperationID, &v); err != nil {
			return videoState{}, err
		}
		state := videoState{ID: v.Task.ID, Status: minimaxVideoStatus(v.Task.Status), URL: v.Task.Content.URL, Seconds: v.Task.Usage.OutputSeconds}
		if state.Status == "failed" {
			state.FailureDetail = safeVideoFailureDetail(v.Task.Error, g.Video.APIKey)
		}
		return state, nil
	case "wan-video":
		var v struct {
			Output struct {
				TaskID     string `json:"task_id"`
				TaskStatus string `json:"task_status"`
				VideoURL   string `json:"video_url"`
			} `json:"output"`
			Usage struct {
				OutputVideoDuration float64 `json:"output_video_duration"`
			} `json:"usage"`
		}
		if err := g.providerJSON(ctx, g.Video, "GET", strings.TrimRight(g.Video.Endpoint, "/")+"/api/v1/tasks/"+url.PathEscape(job.ID), nil, r.OperationID, &v); err != nil {
			return videoState{}, err
		}
		return videoState{ID: v.Output.TaskID, Status: wanVideoStatus(v.Output.TaskStatus), URL: v.Output.VideoURL, Seconds: int(v.Usage.OutputVideoDuration)}, nil
	case "seedance-video":
		var v struct {
			ID      string `json:"id"`
			Status  string `json:"status"`
			Content struct {
				VideoURL string `json:"video_url"`
			} `json:"content"`
			Duration int `json:"duration"`
		}
		if err := g.providerJSON(ctx, g.Video, "GET", strings.TrimRight(g.Video.Endpoint, "/")+"/contents/generations/tasks/"+url.PathEscape(job.ID), nil, r.OperationID, &v); err != nil {
			return videoState{}, err
		}
		return videoState{ID: v.ID, Status: seedanceVideoStatus(v.Status), URL: v.Content.VideoURL, Seconds: v.Duration}, nil
	case "vidu-video":
		var v struct {
			ID        string `json:"id"`
			State     string `json:"state"`
			Creations []struct {
				URL string `json:"url"`
			} `json:"creations"`
		}
		headers := map[string]string{"Authorization": "Token " + g.Video.APIKey}
		if err := g.providerJSONWith(ctx, g.Video, "GET", strings.TrimRight(g.Video.Endpoint, "/")+"/ent/v2/tasks/"+url.PathEscape(job.ID)+"/creations", nil, r.OperationID, &v, headers); err != nil {
			return videoState{}, err
		}
		address := ""
		if len(v.Creations) > 0 {
			address = v.Creations[0].URL
		}
		return videoState{ID: v.ID, Status: viduVideoStatus(v.State), URL: address}, nil
	default:
		return videoState{Status: "unrecognized"}, nil
	}
}

func minimaxVideoStatus(status string) string {
	switch status {
	case "succeeded":
		return "succeeded"
	case "failed", "cancelled":
		return "failed"
	case "queued", "running":
		return "pending"
	default:
		return "unrecognized"
	}
}

func wanVideoStatus(status string) string {
	switch status {
	case "SUCCEEDED":
		return "succeeded"
	case "FAILED", "CANCELED", "UNKNOWN":
		return "failed"
	case "PENDING", "RUNNING":
		return "pending"
	default:
		return "unrecognized"
	}
}

func seedanceVideoStatus(status string) string {
	switch status {
	case "succeeded":
		return "succeeded"
	case "failed", "cancelled", "expired":
		return "failed"
	case "queued", "running":
		return "pending"
	default:
		return "unrecognized"
	}
}

func viduVideoStatus(status string) string {
	switch status {
	case "success":
		return "succeeded"
	case "failed":
		return "failed"
	case "created", "queueing", "processing":
		return "pending"
	default:
		return "unrecognized"
	}
}
