package assets

import (
	"context"
	"io"
	"os"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Service) LoadResearchMethodText(ctx context.Context, p data.Principal, ref domain.ResearchMethodAssetSourceV1) ([]byte, error) {
	if s == nil || s.Store == nil {
		return nil, domain.E("research_source_unverified", "文本原件读取服务尚不可用")
	}
	if !domain.ValidID(ref.AssetID) || !domain.ValidSHA256(ref.SHA256) || ref.Size < 1 || ref.Size > domain.ScriptFileMaxBytes {
		return nil, domain.E("research_source_invalid", "文本原件身份无效")
	}
	path, e := s.Resolve(ctx, p, ref.AssetID)
	if e != nil {
		return nil, e
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	body, e := io.ReadAll(io.LimitReader(f, domain.ScriptFileMaxBytes+1))
	if e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	if int64(len(body)) != ref.Size || domain.ScriptHash(string(body)) != ref.SHA256 {
		return nil, domain.E("research_source_changed", "文本原件字节与固定校验不符")
	}
	if _, e = s.Store.Asset(ctx, p, ref.AssetID); e != nil {
		return nil, e
	}
	return body, nil
}
