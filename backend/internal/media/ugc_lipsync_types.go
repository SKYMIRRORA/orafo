package media

import (
	"orafo/internal/domain"
	"strings"
)

// Both originals are project/branch-bound real assets. Audio is deliberately
// not encoded as a ReferenceVideoSourceV1, whose contract only permits video.
type UgcLipsyncSource struct {
	ActorID        string `json:"actorId"`
	WorkspaceID    string `json:"workspaceId"`
	ProjectID      string `json:"projectId"`
	BranchID       string `json:"branchId"`
	EntityID       string `json:"entityId"`
	EntityRevision int64  `json:"entityRevision"`
	TakeID         string `json:"takeId"`
	TakeRevision   int64  `json:"takeRevision"`
	AssetID        string `json:"assetId"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	MIMEType       string `json:"mimeType"`
}

func (v UgcLipsyncSource) Validate() error {
	for _, id := range []string{v.ActorID, v.WorkspaceID, v.ProjectID, v.BranchID, v.EntityID, v.TakeID, v.AssetID} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("invalid_argument", "固定画面或声音来源身份无效")
		}
	}
	if v.EntityRevision < 1 || v.TakeRevision < 1 || v.EntityRevision > 9007199254740991 || v.TakeRevision > 9007199254740991 || v.Size < 1 || v.Size > 100<<20 || len(v.SHA256) != 64 || strings.Trim(v.SHA256, "0123456789abcdef") != "" {
		return domain.E("invalid_argument", "固定来源版本、SHA或大小无效")
	}
	switch v.MIMEType {
	case "video/mp4", "video/webm", "video/quicktime", "audio/wav", "audio/x-wav", "audio/mpeg", "audio/mp4", "audio/aac", "audio/ogg":
		return nil
	}
	return domain.E("unsupported_format", "当前口型工具只接工程内的真实视频与音频原件")
}

type UgcLipsyncPrepare struct {
	OperationID  string `json:"operationId"`
	BranchID     string `json:"branchId"`
	VideoAssetID string `json:"videoAssetId"`
	AudioAssetID string `json:"audioAssetId"`
}

func (v UgcLipsyncPrepare) Validate() error {
	for _, id := range []string{v.OperationID, v.BranchID, v.VideoAssetID, v.AudioAssetID} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("invalid_argument", "口型同步身份必须为规范UUID")
		}
	}
	if v.VideoAssetID == v.AudioAssetID {
		return domain.E("invalid_argument", "画面与声音必须分别选择真实原件")
	}
	return nil
}

type UgcLipsyncAudioFacts struct {
	DurationMS int64 `json:"durationMs"`
	SampleRate int   `json:"sampleRate"`
	Channels   int   `json:"channels"`
}
type UgcLipsyncOperation struct {
	ID            string                  `json:"id"`
	ProjectID     string                  `json:"projectId"`
	BranchID      string                  `json:"branchId"`
	ActorID       string                  `json:"actorId"`
	WorkspaceID   string                  `json:"workspaceId"`
	State         string                  `json:"state"`
	Digest        string                  `json:"digest"`
	Video         UgcLipsyncSource        `json:"video"`
	Audio         UgcLipsyncSource        `json:"audio"`
	VideoFacts    VideoEnhancementFacts   `json:"videoFacts"`
	AudioFacts    UgcLipsyncAudioFacts    `json:"audioFacts"`
	Engine        string                  `json:"engine"`
	ProfileDigest string                  `json:"profileDigest"`
	CreatedAt     string                  `json:"createdAt"`
	UpdatedAt     string                  `json:"updatedAt"`
	Output        *VideoEnhancementOutput `json:"output,omitempty"`
	Error         string                  `json:"error,omitempty"`
}
type UgcLipsyncConfig struct{ FFmpeg, FFprobe, Limiter, Python, Script, Models string }
type UgcLipsyncCapability struct {
	Available bool             `json:"available"`
	Reason    string           `json:"reason"`
	Engine    string           `json:"engine"`
	Limits    map[string]int64 `json:"limits"`
	Execution string           `json:"execution"`
}
