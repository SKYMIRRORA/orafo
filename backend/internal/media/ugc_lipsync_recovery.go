package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"

	"github.com/google/uuid"
)

// RegisterOperation imports its Asset and Take atomically before the local
// receipt is written. A crash in that gap is recovered by the deterministic
// original command identity and exact provenance, never by executing AI again.
func (s *UgcLipsyncService) reconcile(ctx context.Context, p data.Principal, op UgcLipsyncOperation) (UgcLipsyncOperation, bool, error) {
	snap, e := s.Store.SnapshotBranch(ctx, p, op.ProjectID, op.BranchID)
	if e != nil {
		return op, false, e
	}
	command := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+p.WorkspaceID+":"+op.ProjectID+":"+op.ID)).String()
	assetID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":asset")).String()
	takeID := uuid.NewSHA1(uuid.NameSpaceURL, []byte(command+":take")).String()
	var asset, take domain.Row
	for _, row := range snap.Assets {
		if domain.String(row, "id") == assetID {
			asset = row
		}
	}
	for _, row := range snap.Takes {
		if domain.String(row, "id") == takeID {
			take = row
		}
	}
	if asset == nil && take == nil {
		return op, false, nil
	}
	if asset == nil || take == nil || domain.String(take, "assetId") != assetID || domain.String(take, "entityId") != op.Video.EntityID {
		return op, false, domain.E("conflict", "原视频结果身份不完整，保留原任务继续核对")
	}
	provenance := domain.DecodeRow(take["provenance"])
	if domain.String(provenance, "operationId") != op.ID || domain.String(provenance, "operationDigest") != op.Digest || domain.String(provenance, "tool") != "ugc-lipsync" || domain.String(provenance, "profileDigest") != op.ProfileDigest || domain.String(provenance, "engine") != op.Engine || provenance["automaticallyAdopted"] != false {
		return op, false, domain.E("conflict", "原视频结果来源与固定任务不符")
	}
	for key, want := range map[string]UgcLipsyncSource{"ugcLipsyncVideo": op.Video, "ugcLipsyncAudio": op.Audio} {
		var source UgcLipsyncSource
		raw, _ := json.Marshal(provenance[key])
		if json.Unmarshal(raw, &source) != nil || source != want {
			return op, false, domain.E("conflict", "原口型结果不属于原固定画面和声音")
		}
	}
	var facts VideoEnhancementFacts
	raw, _ := json.Marshal(provenance["facts"])
	if json.Unmarshal(raw, &facts) != nil {
		return op, false, domain.E("conflict", "原视频结果缺少实际媒体事实")
	}
	target := op.VideoFacts
	if facts.Width != target.Width || facts.Height != target.Height || facts.Frames != target.Frames || facts.FPSNumerator*target.FPSDenominator != target.FPSNumerator*facts.FPSDenominator || facts.DurationMS != target.DurationMS || facts.AudioStreams != 1 || domain.String(asset, "mimeType") != "video/mp4" || int(domain.Number(asset, "width")) != facts.Width || int(domain.Number(asset, "height")) != facts.Height {
		return op, false, domain.E("conflict", "原口型结果规格与固定目标不同")
	}
	file, e := s.Assets.Resolve(ctx, p, assetID)
	if e != nil {
		return op, false, e
	}
	st, e := os.Stat(file)
	if e != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > 100<<20 || st.Size() != int64(domain.Number(asset, "size")) {
		return op, false, domain.E("conflict", "原视频结果文件大小不能核对")
	}
	sha, e := videoEnhancementFileHash(ctx, file)
	if e != nil {
		return op, false, e
	}
	if sha != domain.String(asset, "sha256") {
		return op, false, domain.E("conflict", "原视频结果文件摘要不能核对")
	}
	op.Output = &VideoEnhancementOutput{AssetID: assetID, TakeID: takeID, SHA256: sha, Size: st.Size(), Facts: facts, URL: "/api/v1/assets/" + assetID + "/file"}
	op.State = "succeeded"
	op.Error = ""
	return op, true, nil
}
