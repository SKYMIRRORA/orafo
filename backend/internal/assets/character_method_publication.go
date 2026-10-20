package assets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
)

// Recompute the deterministic archive from the authoritative plan and actual
// originals, then compare the staged file. A caller-supplied ZIP hash alone is
// not proof that its contents belong to this manifest.
func (s *Service) VerifyCharacterMethodArchive(ctx context.Context, p data.Principal, asset domain.Row, plan domain.CharacterMethodViewPlanV1, manifest domain.CharacterMethodPackageManifestV1) error {
	if e := s.Store.CharacterMethodPackageAuthoringAccess(ctx, p, plan.Source.Scope); e != nil {
		return e
	}
	sum := domain.String(asset, "sha256")
	size := int64(domain.Number(asset, "size"))
	if !domain.ValidSHA256(sum) || size <= 0 || size > MaxUpload || domain.String(asset, "mime_type") != "application/zip" {
		return domain.E("character_method_package_unverified", "固定包的实际ZIP证明无效")
	}
	file, e := s.Path(domain.String(asset, "storage_key"))
	if e != nil {
		return e
	}
	actual, n, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return e
	}
	if actual != sum || n != size {
		return domain.E("character_method_package_changed", "暂存ZIP原字节已变化")
	}
	hash := sha256.New()
	counter := &characterPackageBoundedWriter{w: hash, max: MaxUpload}
	_, e = writeCharacterMethodPackage(ctx, counter, plan, manifest, func(ctx context.Context, pin domain.CharacterMethodImagePinV1) (io.ReadSeekCloser, error) {
		if e := s.Store.VerifyCharacterMethodImagePin(ctx, p, plan.Source.Scope, pin); e != nil {
			return nil, e
		}
		path, e := s.Resolve(ctx, p, pin.AssetID)
		if e != nil {
			return nil, e
		}
		return os.Open(path)
	}, MaxUpload)
	if e != nil {
		return e
	}
	if hex.EncodeToString(hash.Sum(nil)) != sum || counter.n != size {
		return domain.E("character_method_package_changed", "实际ZIP内容不对应原图片、设置和逐图检查清单")
	}
	return s.Store.CharacterMethodPackageAuthoringAccess(ctx, p, plan.Source.Scope)
}
