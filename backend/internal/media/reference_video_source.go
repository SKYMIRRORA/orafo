package media

import (
	"context"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"time"
)

// The normal Store/Asset service implement these narrow read interfaces. They
// are server dependencies; no resolver or local path is accepted from JSON.
type ReferenceVideoSourceStore interface {
	SnapshotBranch(context.Context, data.Principal, string, string) (domain.Snapshot, error)
	CheckProject(context.Context, data.Principal, string) error
}
type ReferenceVideoAssetResolver interface {
	Resolve(context.Context, data.Principal, string) (string, error)
}

func referenceSourceCurrent(ctx context.Context, s ReferenceVideoSourceStore, p data.Principal, pin domain.ReferenceVideoSourceV1) error {
	if e := pin.Validate(); e != nil {
		return e
	}
	if s == nil || p.UserID != pin.ActorID || p.WorkspaceID != pin.WorkspaceID {
		return domain.E("forbidden", "固定来源不属于当前身份")
	}
	snap, e := s.SnapshotBranch(ctx, p, pin.ProjectID, pin.BranchID)
	if e != nil {
		return e
	}
	if snap.Project.ID != pin.ProjectID || snap.Project.WorkspaceID != pin.WorkspaceID || snap.Project.BranchID != pin.BranchID {
		return referenceError("source_changed", "项目方案与固定来源不一致")
	}
	find := func(rows []domain.Row, id string) domain.Row {
		for _, r := range rows {
			if domain.String(r, "id") == id {
				return r
			}
		}
		return nil
	}
	entity := find(snap.Entities, pin.EntityID)
	take := find(snap.Takes, pin.TakeID)
	asset := find(snap.Assets, pin.AssetID)
	if entity == nil || take == nil || asset == nil || int64(domain.Number(entity, "revision")) != pin.EntityRevision || int64(domain.Number(take, "revision")) != pin.TakeRevision || domain.String(take, "entityId") != pin.EntityID || domain.String(take, "assetId") != pin.AssetID || domain.String(asset, "sha256") != pin.SHA256 || int64(domain.Number(asset, "size")) != pin.Size || domain.String(asset, "mimeType") != pin.MIMEType {
		return referenceError("source_changed", "固定对象、Take或视频原件已改变或不可读取")
	}
	return s.CheckProject(ctx, p, pin.ProjectID)
}
func referenceReadAsset(ctx context.Context, s ReferenceVideoSourceStore, a ReferenceVideoAssetResolver, p data.Principal, source domain.ReferenceVideoSourceV1, budget domain.ReferenceVideoBudgetV1) ([]byte, error) {
	if e := source.Validate(); e != nil {
		return nil, e
	}
	if e := budget.Validate(); e != nil {
		return nil, e
	}
	if a == nil {
		return nil, domain.E("capability_unavailable", "原件读取服务不可用")
	}
	if e := referenceSourceCurrent(ctx, s, p, source); e != nil {
		return nil, e
	}
	if source.Size > budget.MaxInputBytes {
		return nil, referenceError("budget_exceeded", "固定源超过本次输入预算")
	}
	path, e := a.Resolve(ctx, p, source.AssetID)
	if e != nil {
		return nil, e
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	out := make([]byte, 0, source.Size)
	buf := make([]byte, 64<<10)
	for {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		n, er := f.Read(buf)
		if n > 0 {
			if int64(len(out)+n) > source.Size {
				return nil, referenceError("source_changed", "原件读取时大小改变")
			}
			out = append(out, buf[:n]...)
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return nil, er
		}
	}
	if int64(len(out)) != source.Size || referenceSHA(out) != source.SHA256 {
		return nil, referenceError("source_changed", "实际素材字节与固定原件不一致")
	}
	return out, nil
}
func AnalyzeReferenceVideoAsset(ctx context.Context, s ReferenceVideoSourceStore, a ReferenceVideoAssetResolver, p data.Principal, in domain.ReferenceVideoAnalysisRequestV1) (ReferenceVideoAnalysisV1, error) {
	if e := in.Validate(); e != nil {
		return ReferenceVideoAnalysisV1{}, e
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(in.Budget.WallSeconds)*time.Second)
	defer cancel()
	raw, e := referenceReadAsset(ctx, s, a, p, in.Source, in.Budget)
	if e != nil {
		return ReferenceVideoAnalysisV1{}, e
	}
	out, e := AnalyzeReferenceVideo(ctx, raw, in)
	if e != nil {
		return ReferenceVideoAnalysisV1{}, e
	}
	if e = referenceSourceCurrent(ctx, s, p, in.Source); e != nil {
		return ReferenceVideoAnalysisV1{}, e
	}
	return out, nil
}
func ReextractReferenceVideoAsset(ctx context.Context, s ReferenceVideoSourceStore, a ReferenceVideoAssetResolver, p data.Principal, prior ReferenceVideoAnalysisV1, in domain.ReferenceVideoBoundariesV1) (ReferenceVideoSelectionV1, error) {
	if e := in.Validate(); e != nil {
		return ReferenceVideoSelectionV1{}, e
	}
	if e := prior.Request.Validate(); e != nil {
		return ReferenceVideoSelectionV1{}, e
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(prior.Request.Budget.WallSeconds)*time.Second)
	defer cancel()
	raw, e := referenceReadAsset(ctx, s, a, p, prior.Request.Source, prior.Request.Budget)
	if e != nil {
		return ReferenceVideoSelectionV1{}, e
	}
	out, e := ReextractReferenceVideoBoundaries(ctx, raw, prior, in)
	if e != nil {
		return ReferenceVideoSelectionV1{}, e
	}
	if e = referenceSourceCurrent(ctx, s, p, prior.Request.Source); e != nil {
		return ReferenceVideoSelectionV1{}, e
	}
	return out, nil
}
