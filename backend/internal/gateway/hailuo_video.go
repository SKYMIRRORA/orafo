package gateway

import (
	"context"
	"net/url"
	"strings"
)

// Hailuo uses MiniMax's documented v1 task + file receipt protocol. H3 uses
// v2; they deliberately have different protocol/receipt identities.
func (g *Gateway) createHailuoVideo(ctx context.Context, r Request) (ProviderJob, error) {
	model, err := g.selectedVideoModel(r)
	if err != nil {
		return ProviderJob{}, err
	}
	body := map[string]any{"model": model, "prompt": mediaPrompt(r), "duration": r.Video.DurationSeconds, "resolution": r.Video.Resolution, "prompt_optimizer": false}
	if r.Reference != nil {
		body["first_frame_image"] = referenceDataURI(r.Reference)
	}
	var response struct {
		TaskID string `json:"task_id"`
		Base   struct {
			Code int `json:"status_code"`
		} `json:"base_resp"`
	}
	if err := g.providerJSON(ctx, g.Video, "POST", apiRoot(g.Video.Endpoint)+"/v1/video_generation", body, r.OperationID, &response); err != nil {
		return ProviderJob{}, err
	}
	if response.Base.Code != 0 {
		return ProviderJob{}, &Error{"PROVIDER_VIDEO_REJECTED", "Hailuo rejected this request.", "confirmed_failed", false}
	}
	if response.TaskID == "" {
		return ProviderJob{}, &Error{"PROVIDER_RESPONSE_INVALID", "Hailuo did not return an original task receipt.", "unknown_outcome", false}
	}
	return ProviderJob{Kind: "minimax-hailuo-video-v1", ID: response.TaskID}, nil
}

func (g *Gateway) queryHailuoVideo(ctx context.Context, r Request, job ProviderJob) (videoState, error) {
	var response struct {
		TaskID string `json:"task_id"`
		Status string `json:"status"`
		FileID string `json:"file_id"`
		Base   struct {
			Code int `json:"status_code"`
		} `json:"base_resp"`
	}
	root := apiRoot(g.Video.Endpoint)
	if err := g.providerJSON(ctx, g.Video, "GET", root+"/v1/query/video_generation?task_id="+url.QueryEscape(job.ID), nil, r.OperationID, &response); err != nil {
		return videoState{}, err
	}
	if response.Base.Code != 0 || response.TaskID != job.ID {
		return videoState{}, &Error{"PROVIDER_RESPONSE_INVALID", "Hailuo task receipt could not be verified.", "accepted_pending", false}
	}
	switch strings.ToLower(response.Status) {
	case "preparing", "queueing", "processing":
		return videoState{ID: job.ID, Status: "pending"}, nil
	case "fail":
		return videoState{ID: job.ID, Status: "failed"}, nil
	case "success":
		if response.FileID == "" {
			return videoState{}, &Error{"PROVIDER_RESPONSE_INVALID", "Hailuo task completed without a file receipt.", "accepted_pending", false}
		}
		var file struct {
			File struct {
				ID  string `json:"file_id"`
				URL string `json:"download_url"`
			} `json:"file"`
			Base struct {
				Code int `json:"status_code"`
			} `json:"base_resp"`
		}
		if err := g.providerJSON(ctx, g.Video, "GET", root+"/v1/files/retrieve?file_id="+url.QueryEscape(response.FileID), nil, r.OperationID, &file); err != nil {
			return videoState{}, err
		}
		if file.Base.Code != 0 || file.File.ID != response.FileID || file.File.URL == "" {
			return videoState{}, &Error{"PROVIDER_RESPONSE_INVALID", "Hailuo file receipt could not be verified.", "accepted_pending", false}
		}
		// The v1 receipt does not report billable output seconds; never substitute
		// the requested duration for usage evidence.
		return videoState{ID: job.ID, Status: "succeeded", URL: file.File.URL}, nil
	default:
		return videoState{ID: job.ID, Status: "unrecognized"}, nil
	}
}
