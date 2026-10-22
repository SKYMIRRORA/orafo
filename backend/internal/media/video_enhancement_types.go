package media

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
)

const VideoSmoothing = "video-smoothing"
const VideoUpscaler = "video-upscaler"

type VideoEnhancementPrepare struct {
	OperationID   string `json:"operationId"`
	BranchID      string `json:"branchId"`
	SourceAssetID string `json:"sourceAssetId"`
	Kind          string `json:"kind"`
	TargetFPS     int    `json:"targetFps,omitempty"`
	Scale         int    `json:"scale,omitempty"`
}

func (v VideoEnhancementPrepare) Validate() error {
	for _, id := range []string{v.OperationID, v.BranchID, v.SourceAssetID} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("invalid_argument", "视频处理身份必须为规范UUID")
		}
	}
	switch v.Kind {
	case VideoSmoothing:
		if (v.TargetFPS != 30 && v.TargetFPS != 60) || v.Scale != 0 {
			return domain.E("invalid_argument", "补帧只支持30或60帧，不能同时指定放大倍率")
		}
	case VideoUpscaler:
		if (v.Scale != 2 && v.Scale != 4) || v.TargetFPS != 0 {
			return domain.E("invalid_argument", "超分只支持2或4倍，不能同时修改帧率")
		}
	default:
		return domain.E("invalid_argument", "视频处理类型无效")
	}
	return nil
}

type VideoEnhancementFacts struct {
	Width          int   `json:"width"`
	Height         int   `json:"height"`
	Frames         int   `json:"frames"`
	FPSNumerator   int   `json:"fpsNumerator"`
	FPSDenominator int   `json:"fpsDenominator"`
	DurationMS     int64 `json:"durationMs"`
	AudioStreams   int   `json:"audioStreams"`
}

type VideoEnhancementOutput struct {
	AssetID string                `json:"assetId"`
	TakeID  string                `json:"takeId"`
	SHA256  string                `json:"sha256"`
	Size    int64                 `json:"size"`
	Facts   VideoEnhancementFacts `json:"facts"`
	URL     string                `json:"url"`
}

// This is a local media operation receipt, not a paid Runtime model Run.
// No local program, model or storage path is included in the public contract.
type VideoEnhancementOperation struct {
	ID            string                        `json:"id"`
	ProjectID     string                        `json:"projectId"`
	BranchID      string                        `json:"branchId"`
	ActorID       string                        `json:"actorId"`
	WorkspaceID   string                        `json:"workspaceId"`
	Kind          string                        `json:"kind"`
	State         string                        `json:"state"`
	Digest        string                        `json:"digest"`
	Source        domain.ReferenceVideoSourceV1 `json:"source"`
	SourceFacts   VideoEnhancementFacts         `json:"sourceFacts"`
	Engine        string                        `json:"engine"`
	ProfileDigest string                        `json:"profileDigest"`
	TargetFPS     int                           `json:"targetFps,omitempty"`
	Scale         int                           `json:"scale,omitempty"`
	CreatedAt     string                        `json:"createdAt"`
	UpdatedAt     string                        `json:"updatedAt"`
	Output        *VideoEnhancementOutput       `json:"output,omitempty"`
	Error         string                        `json:"error,omitempty"`
}

type VideoEnhancementCapability struct {
	ID        string `json:"id"`
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
	Engine    string `json:"engine"`
}

type VideoEnhancementStore interface {
	ReferenceVideoSourceStore
	CheckVideoEnhancementWrite(context.Context, data.Principal, string) error
}

// Engine/model locations are operator configuration only, never request input.
type VideoEnhancementConfig struct {
	FFmpeg        string
	FFprobe       string
	Limiter       string
	RIFEBinary    string
	RIFEModels    string
	UpscaleBinary string
	UpscaleModels string
	UpscaleModel  string
}
