package assets

import (
	"context"
	"image"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
)

func (s *Service) VerifyCharacterMethodImage(ctx context.Context, p data.Principal, pin domain.CharacterMethodImagePinV1) error {
	if e := pin.Validate(); e != nil {
		return e
	}
	path, e := s.Resolve(ctx, p, pin.AssetID)
	if e != nil {
		return e
	}
	sum, size, e := objectstore.HashFileContext(ctx, path)
	if e != nil {
		return e
	}
	if sum != pin.SHA256 || size != pin.Size {
		return domain.E("character_method_source_changed", "角色参考原文件与固定字节摘要不一致")
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	config, format, e := image.DecodeConfig(f)
	if e != nil || "image/"+format != pin.MIMEType || config.Width != pin.Width || config.Height != pin.Height {
		return domain.E("character_method_source_changed", "角色参考实际格式或尺寸与原记录不一致")
	}
	if _, e = f.Seek(0, 0); e != nil {
		return e
	}
	decoded, _, e := image.Decode(f)
	if e != nil || decoded.Bounds().Dx() != pin.Width || decoded.Bounds().Dy() != pin.Height {
		return domain.E("character_method_source_changed", "角色参考原图片无法完整解码")
	}
	return ctx.Err()
}
